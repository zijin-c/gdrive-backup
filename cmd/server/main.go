package main

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	"gbackup/internal/proto"
)

//go:embed web
var webFS embed.FS

//go:embed dist
var distFS embed.FS

//go:embed install.sh
var installScript string

type Server struct {
	st      *Store
	dataDir string
	cluster *cluster // nil when this is the only panel
	upd     updater

	wmu     sync.Mutex
	wakers  map[string]chan struct{} // agentID -> wake long-poll
	rpcs    map[string][]*proto.Task // agentID -> pending rpc tasks
	rpcWait map[string]chan *proto.RPCResult

	failMu sync.Mutex
	fails  map[string][]time.Time
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		println(proto.Version)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "build" { // asked by an older panel before it switches to this one
		fmt.Println(buildCommit)
		return
	}
	dataDir := env("GB_DATA", "./data")
	startInstalled(dataDir)
	time.AfterFunc(healthyTime, func() { markHealthy(dataDir) })
	st, err := OpenStore(dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	s := &Server{
		st: st, dataDir: dataDir,
		wakers:  map[string]chan struct{}{},
		rpcs:    map[string][]*proto.Task{},
		rpcWait: map[string]chan *proto.RPCResult{},
		fails:   map[string][]time.Time{},
	}
	if s.cluster, err = newCluster(s); err != nil {
		log.Fatalf("集群配置有误: %v", err)
	}
	s.ensurePassword()
	if s.cluster != nil {
		s.cluster.round() // find out who is in charge before serving anyone
		go s.cluster.run()
	}

	removeUploadParts()
	go s.scheduler()

	mux := http.NewServeMux()
	s.routes(mux)

	addr := env("GB_ADDR", ":8080")
	log.Printf("GBackup %s listening on %s (data: %s)", proto.Version, addr, dataDir)
	srv := &http.Server{Addr: addr, Handler: logMW(s.clusterMW(mux)), ReadHeaderTimeout: 15 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

func (s *Server) ensurePassword() {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	if s.st.S.Settings.PasswordHash != "" {
		return
	}
	pw := os.Getenv("GB_ADMIN_PASSWORD")
	if pw == "" {
		pw = newID(6)
		log.Printf("==========================================================")
		log.Printf("  未设置 GB_ADMIN_PASSWORD，已生成初始管理员密码：%s", pw)
		log.Printf("  登录后可在「设置 → 安全」中修改")
		log.Printf("==========================================================")
	}
	s.st.S.Settings.PasswordHash = hashPassword(pw)
	s.st.Save()
}

func hashPassword(pw string) string {
	salt := []byte(newID(16))
	key, _ := pbkdf2.Key(sha256.New, pw, salt, 210000, 32)
	return "pbkdf2$" + string(salt) + "$" + base64.StdEncoding.EncodeToString(key)
}

func checkPassword(hash, pw string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 3 {
		return false
	}
	key, _ := pbkdf2.Key(sha256.New, pw, []byte(parts[1]), 210000, 32)
	want, _ := base64.StdEncoding.DecodeString(parts[2])
	return subtle.ConstantTimeCompare(key, want) == 1
}

func (s *Server) routes(mux *http.ServeMux) {
	// static UI (cache-busted per server start so Cloudflare/browser never serve stale JS/CSS)
	sub, _ := fs.Sub(webFS, "web")
	if dir := os.Getenv("GB_WEB_DIR"); dir != "" { // dev: serve UI from disk, no rebuild needed
		sub = os.DirFS(dir)
	}
	assetVer := newID(4)
	static := http.FileServerFS(sub)
	mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			if b, err := fs.ReadFile(sub, "index.html"); err == nil {
				html := strings.ReplaceAll(string(b), `href="app.css"`, `href="app.css?v=`+assetVer+`"`)
				html = strings.ReplaceAll(html, `src="app.js"`, `src="app.js?v=`+assetVer+`"`)
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Write([]byte(html))
				return
			}
		}
		static.ServeHTTP(w, r)
	}))

	// agent bootstrap
	mux.HandleFunc("GET /install.sh", s.handleInstallScript)
	mux.HandleFunc("GET /dl/{file}", s.handleDownloadAgent)

	// admin auth
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)
	mux.HandleFunc("GET /api/me", s.auth(s.handleMe))

	// admin API
	mux.HandleFunc("GET /api/overview", s.auth(s.handleOverview))
	mux.HandleFunc("GET /api/agents", s.auth(s.handleAgents))
	mux.HandleFunc("POST /api/agents", s.auth(s.handleCreateAgent))
	mux.HandleFunc("GET /api/agents/{id}", s.auth(s.handleAgent))
	mux.HandleFunc("PATCH /api/agents/{id}", s.auth(s.handleUpdateAgent))
	mux.HandleFunc("DELETE /api/agents/{id}", s.auth(s.handleDeleteAgent))
	mux.HandleFunc("POST /api/agents/{id}/token", s.auth(s.handleRotateToken))
	mux.HandleFunc("GET /api/agents/{id}/fs", s.auth(s.handleAgentFS))
	mux.HandleFunc("GET /api/jobs", s.auth(s.handleJobs))
	mux.HandleFunc("POST /api/jobs", s.auth(s.handleSaveJob))
	mux.HandleFunc("GET /api/jobs/{id}", s.auth(s.handleJob))
	mux.HandleFunc("PUT /api/jobs/{id}", s.auth(s.handleSaveJob))
	mux.HandleFunc("DELETE /api/jobs/{id}", s.auth(s.handleDeleteJob))
	mux.HandleFunc("POST /api/jobs/{id}/run", s.auth(s.handleRunJob))
	mux.HandleFunc("GET /api/jobs/{id}/snapshots", s.auth(s.handleSnapshots))
	mux.HandleFunc("DELETE /api/jobs/{id}/snapshots/{name}", s.auth(s.handleDeleteSnapshot))
	mux.HandleFunc("GET /api/jobs/{id}/snapshots/{name}/download", s.auth(s.handleDownloadSnapshot))
	mux.HandleFunc("POST /api/jobs/{id}/restore", s.auth(s.handleRestore))
	mux.HandleFunc("GET /api/runs", s.auth(s.handleRuns))
	mux.HandleFunc("GET /api/runs/{id}", s.auth(s.handleRun))
	mux.HandleFunc("GET /api/settings", s.auth(s.handleGetSettings))
	mux.HandleFunc("PUT /api/settings", s.auth(s.handlePutSettings))
	mux.HandleFunc("POST /api/settings/test-drive", s.auth(s.handleTestDrive))
	mux.HandleFunc("POST /api/settings/list-drives", s.auth(s.handleListDrives))
	mux.HandleFunc("POST /api/settings/test-notify", s.auth(s.handleTestNotify))
	mux.HandleFunc("POST /api/settings/password", s.auth(s.handleChangePassword))
	mux.HandleFunc("POST /api/settings/test-ai", s.auth(s.handleTestAI))
	mux.HandleFunc("POST /api/settings/ai-models", s.auth(s.handleAIModels))
	mux.HandleFunc("POST /api/ai/chat", s.auth(s.handleAIChat))
	mux.HandleFunc("GET /api/storage", s.auth(s.handleStorage))
	mux.HandleFunc("GET /api/drive/search", s.auth(s.handleDriveSearch))
	mux.HandleFunc("GET /api/drive/list", s.auth(s.handleDriveList))
	mux.HandleFunc("GET /api/drive/download", s.auth(s.handleDriveDownload))
	mux.HandleFunc("GET /api/drive/preview", s.auth(s.handleDrivePreview))
	mux.HandleFunc("POST /api/drive/delete", s.auth(s.handleDriveDelete))
	mux.HandleFunc("POST /api/drive/upload", s.auth(s.handleDriveUpload))
	mux.HandleFunc("POST /api/drive/upload/init", s.auth(s.handleDriveUploadInit))
	mux.HandleFunc("POST /api/drive/upload/{id}/chunk", s.auth(s.handleDriveUploadChunk))
	mux.HandleFunc("POST /api/drive/upload/{id}/finish", s.auth(s.handleDriveUploadFinish))
	mux.HandleFunc("DELETE /api/drive/upload/{id}", s.auth(s.handleDriveUploadAbort))
	mux.HandleFunc("POST /api/drive/batch/{id}", s.auth(s.handleDriveBatch))
	mux.HandleFunc("GET /api/drive/batch/{id}", s.auth(s.handleDriveBatchStatus))
	mux.HandleFunc("DELETE /api/drive/batch/{id}", s.auth(s.handleDriveBatchStatus))
	mux.HandleFunc("POST /api/drive/mkdir", s.auth(s.handleDriveMkdir))
	mux.HandleFunc("POST /api/drive/move", s.auth(s.handleDriveMove))
	mux.HandleFunc("POST /api/drive/copy", s.auth(s.handleDriveCopy))
	mux.HandleFunc("GET /api/trash", s.auth(s.handleListTrash))
	mux.HandleFunc("POST /api/trash/{id}/restore", s.auth(s.handleRestoreTrash))
	mux.HandleFunc("DELETE /api/trash/{id}", s.auth(s.handleDeleteTrash))
	mux.HandleFunc("POST /api/trash/empty", s.auth(s.handleEmptyTrash))
	mux.HandleFunc("GET /api/shares", s.auth(s.handleListShares))
	mux.HandleFunc("POST /api/shares", s.auth(s.handleCreateShare))
	mux.HandleFunc("DELETE /api/shares/{id}", s.auth(s.handleDeleteShare))

	// public file share (no admin login required)
	mux.HandleFunc("GET /s/{id}", s.handleSharePage)
	mux.HandleFunc("GET /s/{id}/download", s.handleShareDownload)
	mux.HandleFunc("GET /api/public/share/{id}", s.handleShareInfo)

	mux.HandleFunc("GET /api/update", s.auth(s.handleUpdateStatus))
	mux.HandleFunc("POST /api/update", s.auth(s.handleUpdate))

	// cluster
	mux.HandleFunc("GET /api/cluster/status", s.auth(s.handleClusterStatus))
	mux.HandleFunc("POST /api/cluster/handover", s.auth(s.handleClusterHandover))
	mux.HandleFunc("POST /api/cluster/nodes", s.auth(s.handleAddNode))
	mux.HandleFunc("POST /api/cluster/nodes/remove", s.auth(s.handleRemoveNode))
	mux.HandleFunc("POST /api/cluster/promote", s.handlePromote)
	mux.HandleFunc("GET /api/cluster/ping", s.peer(s.handleClusterPing))
	mux.HandleFunc("GET /api/cluster/state", s.peer(s.handleClusterState))
	mux.HandleFunc("GET /api/cluster/log/{id}", s.peer(s.handleClusterLog))
	mux.HandleFunc("POST /api/cluster/takeover", s.peer(s.handleClusterTakeover))
	mux.HandleFunc("POST /api/agent/node", s.handleAgentNode)

	// agent API
	mux.HandleFunc("POST /api/agent/hello", s.agentAuth(s.handleAgentHello))
	mux.HandleFunc("GET /api/agent/poll", s.agentAuth(s.handleAgentPoll))
	mux.HandleFunc("POST /api/agent/runs/{id}/log", s.agentAuth(s.handleAgentLog))
	mux.HandleFunc("POST /api/agent/runs/{id}/finish", s.agentAuth(s.handleAgentFinish))
	mux.HandleFunc("POST /api/agent/rpc/{id}", s.agentAuth(s.handleAgentRPC))
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return errors.New("需要 JSON 请求")
	}
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4<<20)).Decode(v)
}

// clientIP returns the address used for login throttling, so it must not be spoofable.
// X-Forwarded-For only counts when the connection comes from a loopback/private address (Caddy,
// cloudflared, the Docker gateway). Proxies append to that header, so it is read from the right:
// everything left of the first public address was supplied by the client.
func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		h = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(h)
	if err != nil {
		return h
	}
	ip := peer.Unmap()
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0 && (ip.IsLoopback() || ip.IsPrivate()); i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		ip = hop.Unmap()
	}
	return ip.String()
}

func (s *Server) publicURL(r *http.Request) string {
	s.st.mu.Lock()
	u := s.st.S.Settings.PublicURL
	s.st.mu.Unlock()
	if u == "" {
		u = os.Getenv("GB_PUBLIC_URL")
	}
	if u != "" {
		return strings.TrimRight(u, "/")
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(c int) { w.code = c; w.ResponseWriter.WriteHeader(c) }
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func logMW(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, code: 200}
		h.ServeHTTP(sw, r)
		if sw.code >= 400 && r.URL.Path != "/api/me" {
			log.Printf("%s %s -> %d", r.Method, r.URL.Path, sw.code)
		}
	})
}

// ---------- admin auth ----------

func (s *Server) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("gb_session")
		if err == nil {
			s.st.mu.Lock()
			sess := s.st.S.Sessions[c.Value]
			ok := sess != nil && time.Now().Before(sess.Expires)
			s.st.mu.Unlock()
			if ok {
				h(w, r)
				return
			}
		}
		writeErr(w, 401, "未登录")
	}
}

// checkLogin verifies the admin password, throttled per address. It writes the error response itself.
func (s *Server) checkLogin(w http.ResponseWriter, r *http.Request, password string) bool {
	ip := clientIP(r)
	s.failMu.Lock()
	recent := s.fails[ip][:0]
	for _, t := range s.fails[ip] {
		if time.Since(t) < 15*time.Minute {
			recent = append(recent, t)
		}
	}
	s.fails[ip] = recent
	blocked := len(recent) >= 8
	s.failMu.Unlock()
	if blocked {
		writeErr(w, 429, "尝试次数过多，请 15 分钟后再试")
		return false
	}
	s.st.mu.Lock()
	hash := s.st.S.Settings.PasswordHash
	s.st.mu.Unlock()
	if !checkPassword(hash, password) {
		s.failMu.Lock()
		s.fails[ip] = append(s.fails[ip], time.Now())
		s.failMu.Unlock()
		time.Sleep(600 * time.Millisecond)
		writeErr(w, 401, "密码错误")
		return false
	}
	return true
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if !s.checkLogin(w, r, req.Password) {
		return
	}
	tok := newID(24)
	s.st.mu.Lock()
	s.st.S.Sessions[tok] = &Session{Expires: time.Now().Add(30 * 24 * time.Hour)}
	s.st.Save()
	s.st.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name: "gb_session", Value: tok, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: 30 * 24 * 3600,
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("gb_session"); err == nil {
		s.st.mu.Lock()
		delete(s.st.S.Sessions, c.Value)
		s.st.Save()
		s.st.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: "gb_session", Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"version": proto.Version, "min_agent": proto.MinAgent})
}

// ---------- agent bootstrap ----------

func (s *Server) handleInstallScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	w.Write([]byte(strings.ReplaceAll(installScript, "__SERVER_URL__", s.publicURL(r))))
}

func (s *Server) handleDownloadAgent(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	if strings.Contains(name, "/") || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	f, err := distFS.Open("dist/" + name)
	if err != nil {
		http.Error(w, "agent binary not found: "+name+"（构建服务端时没有打包这个架构）", 404)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename="+name)
	http.ServeContent(w, r, name, time.Time{}, f.(io.ReadSeeker))
}
