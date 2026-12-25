package main

// Self-update.
//
// The panel usually runs in a container and has no access to Docker, so it can't replace its image.
// Instead it downloads the build GitHub made for a commit into the data directory, verifies it and
// re-executes itself from there. On every start the program in the image looks for a newer build in
// that directory. A build that does not survive its first minute three times in a row is given up,
// so a broken release can't take the panel down for good.
//
// Only the active panel is updated by hand. Standby panels follow once it has been running the new
// build for a while, and agents replace themselves when the panel carries a different agent.

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"gbackup/internal/proto"
)

// Set with -ldflags for release builds. Without them (local builds) self-update is off.
var (
	buildCommit string
	buildStamp  string // commit time, unix seconds; decides which build is newer
)

const (
	maxStarts   = 3
	healthyTime = time.Minute
	followDelay = time.Minute // how long the active panel must run a build before standbys follow
	followRetry = 10 * time.Minute
)

var commitRe = regexp.MustCompile(`^[0-9a-f]{40}$`)

func myStamp() int64 {
	n, _ := strconv.ParseInt(buildStamp, 10, 64)
	return n
}

func releaseURL() string {
	return strings.TrimRight(env("GB_UPDATE_URL", "https://github.com/zijin-c/gdrive-backup/releases"), "/")
}

// replaced in tests
var execBinary = func(file string) error {
	return syscall.Exec(file, append([]string{file}, os.Args[1:]...), os.Environ())
}

type release struct {
	Commit  string `json:"commit"`
	Stamp   int64  `json:"stamp"`
	Version string `json:"version"`
	Title   string `json:"title"`
}

// ---------- builds in the data directory ----------

type installed struct {
	Commit   string     `json:"commit"`
	Stamp    int64      `json:"stamp"`
	Attempts int        `json:"attempts"`       // starts since it last proved healthy
	Prev     *installed `json:"prev,omitempty"` // what to go back to
	Bad      string     `json:"bad,omitempty"`  // commit that failed to start
}

func binDir(dataDir string) string { return filepath.Join(dataDir, "bin") }

func binFile(dataDir, commit string) string {
	return filepath.Join(binDir(dataDir), "gbackup-server-"+commit)
}

func readInstalled(dataDir string) (in installed) {
	b, err := os.ReadFile(filepath.Join(binDir(dataDir), "current.json"))
	if err == nil {
		err = json.Unmarshal(b, &in)
	}
	if err != nil || (in.Commit != "" && !commitRe.MatchString(in.Commit)) {
		return installed{}
	}
	return in
}

func writeInstalled(dataDir string, in installed) error {
	b, _ := json.Marshal(in)
	f := filepath.Join(binDir(dataDir), "current.json")
	if err := os.WriteFile(f+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(f+".tmp", f)
}

// startInstalled switches to a newer build from the data directory. It returns when this process is
// the one that should run.
func startInstalled(dataDir string) {
	if myStamp() == 0 {
		return
	}
	in := readInstalled(dataDir)
	for in.Commit != "" && in.Commit != buildCommit {
		if in.Stamp <= myStamp() { // the image was updated since
			os.RemoveAll(binDir(dataDir))
			return
		}
		if in.Attempts >= maxStarts {
			bad := in.Commit
			log.Printf("更新后的版本 %.7s 连续 %d 次没有正常启动，退回旧版本", bad, maxStarts)
			if in.Prev != nil {
				in = *in.Prev
				in.Attempts = 0
			} else {
				in = installed{}
			}
			in.Bad = bad
			if err := writeInstalled(dataDir, in); err != nil {
				log.Printf("update: %v", err)
				return
			}
			continue
		}
		in.Attempts++
		if err := writeInstalled(dataDir, in); err != nil { // can't count attempts: don't risk a crash loop
			log.Printf("update: %v", err)
			return
		}
		if err := execBinary(binFile(dataDir, in.Commit)); err != nil {
			log.Printf("无法启动更新后的版本 %.7s: %v", in.Commit, err)
		}
		return
	}
}

// markHealthy ends the trial of the running build and removes builds nobody needs any more.
func markHealthy(dataDir string) {
	in := readInstalled(dataDir)
	if in.Commit == "" || in.Commit != buildCommit {
		return
	}
	in.Attempts = 0
	if err := writeInstalled(dataDir, in); err != nil {
		log.Printf("update: %v", err)
		return
	}
	files, _ := filepath.Glob(binFile(dataDir, "*"))
	for _, f := range files {
		if f != binFile(dataDir, in.Commit) && (in.Prev == nil || f != binFile(dataDir, in.Prev.Commit)) {
			os.Remove(f)
		}
	}
}

// ---------- updating ----------

type updater struct {
	mu      sync.Mutex
	phase   string // "" | download | restart
	err     string
	latest  *release
	checked time.Time

	uploads int  // files being sent to Drive through this process
	closing bool // about to restart: accept no more of them

	followCommit string
	followSince  time.Time
	followTried  time.Time
}

// uploadStart registers an upload. A restart would cut it off, so the two exclude each other.
func (u *updater) uploadStart() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.closing {
		return false
	}
	u.uploads++
	return true
}

func (u *updater) uploadDone() {
	u.mu.Lock()
	u.uploads--
	u.mu.Unlock()
}

const errRestarting = "面板正在更新，请稍后重试"

func httpGet(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("下载 %s 返回 %s", url[strings.LastIndex(url, "/")+1:], resp.Status)
	}
	return resp.Body, nil
}

func (u *updater) check(ctx context.Context) (*release, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	body, err := httpGet(ctx, releaseURL()+"/latest/download/build.json")
	if err != nil {
		return nil, fmt.Errorf("检查更新失败：%v", err)
	}
	defer body.Close()
	var rel release
	if err := json.NewDecoder(io.LimitReader(body, 1<<16)).Decode(&rel); err != nil || !commitRe.MatchString(rel.Commit) || rel.Stamp <= 0 {
		return nil, errors.New("检查更新失败：GitHub 返回的版本信息无效")
	}
	u.mu.Lock()
	u.latest, u.checked = &rel, time.Now()
	u.mu.Unlock()
	return &rel, nil
}

// fetch downloads and verifies a build and makes it the one to start next.
func fetchBuild(ctx context.Context, dataDir string, rel release) error {
	if !commitRe.MatchString(rel.Commit) {
		return errors.New("版本号无效")
	}
	base := releaseURL() + "/download/build-" + rel.Commit + "/"
	name := "gbackup-server-linux-" + runtime.GOARCH
	sums, err := httpGet(ctx, base+"SHA256SUMS")
	if err != nil {
		return err
	}
	defer sums.Close()
	want := ""
	for sc := bufio.NewScanner(io.LimitReader(sums, 1<<16)); sc.Scan(); {
		if f := strings.Fields(sc.Text()); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			want = f[0]
		}
	}
	if want == "" {
		return errors.New("这个版本没有适合本机架构的程序")
	}
	if err := os.MkdirAll(binDir(dataDir), 0o700); err != nil {
		return err
	}
	file := binFile(dataDir, rel.Commit)
	tmp := file + ".tmp"
	defer os.Remove(tmp)
	body, err := httpGet(ctx, base+name)
	if err != nil {
		return err
	}
	defer body.Close()
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), body)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("下载失败：%v", err)
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return errors.New("下载的文件校验失败")
	}
	if err := os.Rename(tmp, file); err != nil {
		return err
	}
	if got, err := buildOf(file); err != nil || got != rel.Commit {
		os.Remove(file)
		return fmt.Errorf("新版本无法在这台机器上运行（%v）", err)
	}
	next := installed{Commit: rel.Commit, Stamp: rel.Stamp}
	if cur := readInstalled(dataDir); cur.Commit != "" && cur.Commit == buildCommit {
		cur.Prev, cur.Bad = nil, ""
		next.Prev = &cur
	}
	return writeInstalled(dataDir, next)
}

// buildOf asks a downloaded panel which commit it was built from. Replaced in tests.
var buildOf = func(file string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, file, "build").Output()
	return strings.TrimSpace(string(out)), err
}

// begin reserves the updater, so that only one update runs at a time.
func (u *updater) begin() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.phase != "" {
		return false
	}
	u.phase, u.err = "download", ""
	return true
}

// applyUpdate installs rel and restarts into it. Call it after begin; it only returns on failure.
func (s *Server) applyUpdate(rel release) {
	u := &s.upd
	log.Printf("update: 开始更新到 %.7s", rel.Commit)
	before := readInstalled(s.dataDir)
	err := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		if err := fetchBuild(ctx, s.dataDir, rel); err != nil {
			return err
		}
		u.mu.Lock()
		u.phase, u.closing = "restart", true
		u.mu.Unlock()
		for deadline := time.Now().Add(5 * time.Minute); ; time.Sleep(time.Second) {
			u.mu.Lock()
			n := u.uploads
			u.mu.Unlock()
			if n == 0 {
				break
			}
			if time.Now().After(deadline) {
				return errors.New("有文件一直在上传，请等上传完成后再更新")
			}
		}
		s.st.mu.Lock() // nothing may be half written when the process is replaced
		defer s.st.mu.Unlock()
		if err := s.st.Save(); err != nil { // the new process starts from the file
			return fmt.Errorf("数据无法保存到磁盘，现在重启会丢失最近的改动：%v", err)
		}
		rcd.stop() // it would survive the switch
		startInstalled(s.dataDir)
		return errors.New("无法启动新版本，详情见面板日志")
	}()
	log.Printf("update: %v", err)
	if before.Commit != "" || before.Bad != "" { // don't start the failed one next time
		writeInstalled(s.dataDir, before)
	} else {
		os.RemoveAll(binDir(s.dataDir))
	}
	u.mu.Lock()
	u.phase, u.err, u.closing = "", err.Error(), false
	u.mu.Unlock()
}

// follow makes a standby take over the build of the active panel.
func (s *Server) follow(leader *nodePing) {
	u := &s.upd
	u.mu.Lock()
	defer u.mu.Unlock()
	if leader == nil || myStamp() == 0 || leader.Stamp <= myStamp() {
		u.followCommit = ""
		return
	}
	now := time.Now()
	if u.followCommit != leader.Commit {
		u.followCommit, u.followSince, u.followTried = leader.Commit, now, time.Time{}
		return
	}
	if now.Sub(u.followSince) < followDelay || now.Sub(u.followTried) < followRetry || u.phase != "" {
		return
	}
	u.followTried = now
	if readInstalled(s.dataDir).Bad == leader.Commit {
		u.err = "新版本在这台面板上无法正常启动，已退回旧版本"
		return
	}
	u.phase, u.err = "download", ""
	go s.applyUpdate(release{Commit: leader.Commit, Stamp: leader.Stamp})
}

// note is what the other panels show about this one.
func (u *updater) note() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.phase != "" {
		return "正在更新"
	}
	if u.err != "" {
		return "更新失败：" + u.err
	}
	return ""
}

// ---------- agents ----------

var agentSums = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	for _, arch := range []string{"amd64", "arm64"} {
		if b, err := distFS.ReadFile("dist/gbackup-agent-linux-" + arch); err == nil {
			sum := sha256.Sum256(b)
			out[arch] = hex.EncodeToString(sum[:])
		}
	}
	return out
})

// ---------- endpoints ----------

func (s *Server) handleUpdateStatus(w http.ResponseWriter, r *http.Request) {
	u := &s.upd
	u.mu.Lock()
	stale := time.Since(u.checked) > 10*time.Minute
	u.mu.Unlock()
	checkErr := ""
	if myStamp() > 0 && (stale || r.URL.Query().Get("check") == "1") && r.URL.Query().Get("check") != "0" {
		if _, err := u.check(r.Context()); err != nil {
			checkErr = err.Error()
		}
	}
	type agentState struct {
		Name   string `json:"name"`
		Online bool   `json:"online"`
		State  string `json:"state"` // ok | pending | manual
	}
	agents := []agentState{}
	s.st.mu.Lock()
	for _, a := range s.st.S.Agents {
		if a.Version == "" { // never connected
			continue
		}
		st := "pending"
		if a.Build == "" {
			st = "manual"
		} else if want := agentSums()[a.Arch]; want == "" || want == a.Build {
			st = "ok"
		}
		agents = append(agents, agentState{a.Name, isOnline(a), st})
	}
	s.st.mu.Unlock()
	bad := readInstalled(s.dataDir).Bad
	u.mu.Lock()
	defer u.mu.Unlock()
	writeJSON(w, 200, map[string]any{
		"supported": myStamp() > 0, "version": proto.Version, "commit": buildCommit, "stamp": myStamp(),
		"latest": u.latest, "newer": u.latest != nil && u.latest.Stamp > myStamp(), "bad": bad,
		"phase": u.phase, "error": u.err, "check_error": checkErr, "agents": agents,
	})
}

func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	if myStamp() == 0 {
		writeErr(w, 400, "这台面板是在本机编译的，不能自动更新，请重新运行 deploy.sh（不加 --build）")
		return
	}
	u := &s.upd
	rel, err := u.check(r.Context())
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	if rel.Stamp <= myStamp() {
		writeErr(w, 409, "已经是最新版本")
		return
	}
	u.mu.Lock()
	n := u.uploads
	u.mu.Unlock()
	if n > 0 {
		writeErr(w, 409, "有文件正在上传，请等它完成后再更新")
		return
	}
	if !u.begin() {
		writeErr(w, 409, "更新正在进行")
		return
	}
	go s.applyUpdate(*rel)
	writeJSON(w, 200, map[string]bool{"ok": true})
}
