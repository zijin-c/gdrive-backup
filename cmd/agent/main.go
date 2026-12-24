// gbackup-agent: runs on each server, long-polls the panel for work and pushes backups to Google Drive.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gbackup/internal/proto"
)

const defaultConfig = "/etc/gbackup/agent.json"

type Config struct {
	Server string `json:"server"`
	Token  string `json:"token"`

	Servers []string `json:"servers,omitempty"` // every panel of the cluster, learned from the panel
}

type Agent struct {
	cfg  Config
	http *http.Client
	work chan proto.Task

	instance string // random per process, see proto.Hello
	cfgPath  string
	srv      *servers
	tasks    taskLog

	build       string // sha256 of this program
	managed     bool
	busy        atomic.Int64 // accepted tasks and requests that are not completely done
	wantSum     string       // only used by loop, like the next two
	wantVersion string
	nextUpdate  time.Time
}

func usage() {
	fmt.Fprintf(os.Stderr, `GBackup Agent %s

用法:
  gbackup-agent run       [--config %s]   前台运行（systemd 使用）
  gbackup-agent install   --server URL --token TOKEN   写入配置并注册 systemd 服务
  gbackup-agent uninstall                 停止并移除服务
  gbackup-agent version
`, proto.Version, defaultConfig)
}

func main() {
	log.SetFlags(log.LstdFlags)
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	switch os.Args[1] {
	case "run":
		fs := flag.NewFlagSet("run", flag.ExitOnError)
		cfgPath := fs.String("config", defaultConfig, "config file")
		server := fs.String("server", "", "override server url")
		token := fs.String("token", "", "override token")
		fs.Parse(os.Args[2:])
		var cfg Config
		if b, err := os.ReadFile(*cfgPath); err == nil {
			json.Unmarshal(b, &cfg)
		}
		if *server != "" {
			cfg.Server, cfg.Servers = *server, nil
			*cfgPath = "" // overridden on the command line: leave the file alone
		}
		if *token != "" {
			cfg.Token = *token
		}
		if cfg.Server == "" || cfg.Token == "" {
			log.Fatalf("缺少 server/token，请先运行 gbackup-agent install")
		}
		cfg.Server = strings.TrimRight(cfg.Server, "/")
		a := &Agent{cfg: cfg, http: &http.Client{Timeout: 60 * time.Second}, work: make(chan proto.Task, 16), instance: rand.Text(), cfgPath: *cfgPath, srv: newServers(cfg)}
		a.build, a.managed = managed()
		a.loop()
	case "install":
		fs := flag.NewFlagSet("install", flag.ExitOnError)
		server := fs.String("server", "", "panel url")
		token := fs.String("token", "", "agent token")
		fs.Parse(os.Args[2:])
		if err := install(*server, *token); err != nil {
			log.Fatal(err)
		}
	case "uninstall":
		if err := uninstall(); err != nil {
			log.Fatal(err)
		}
	case "version", "-v", "--version":
		fmt.Println(proto.Version)
	default:
		usage()
		os.Exit(1)
	}
}

// ---------- HTTP ----------

type httpError struct {
	code int
	msg  string
}

func (e *httpError) Error() string { return e.msg }

// panelDown tells a panel that can't be used right now from one that rejected the request.
func panelDown(err error) bool {
	var he *httpError
	return err != nil && (!errors.As(err, &he) || he.code >= 500)
}

// do talks to the current panel and moves on to another one if it is down. Callers retry.
func (a *Agent) do(ctx context.Context, method, path string, body any, out any) error {
	u := a.srv.current()
	err := a.request(ctx, u, method, path, body, out)
	if panelDown(err) {
		a.srv.failed(u)
	}
	return err
}

func (a *Agent) request(ctx context.Context, server, method, path string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, server+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return &httpError{resp.StatusCode, resp.Status + ": " + strings.TrimSpace(string(b))}
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func (a *Agent) hello() error {
	h := proto.Hello{OS: runtime.GOOS, Arch: runtime.GOARCH, Version: proto.Version, Instance: a.instance, Build: a.build}
	h.Hostname, _ = os.Hostname()
	if out, err := exec.Command("rclone", "version").Output(); err == nil {
		f := strings.Fields(string(out))
		if len(f) > 1 {
			h.Rclone = f[1]
		}
	}
	for _, t := range []string{"tar", "zstd", "pigz", "gzip", "openssl", "mysqldump", "pg_dump", "docker"} {
		if _, err := exec.LookPath(t); err == nil {
			h.Tools = append(h.Tools, t)
		}
	}
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "PRETTY_NAME=") {
				h.OS = strings.Trim(strings.TrimPrefix(l, "PRETTY_NAME="), `"`)
			}
		}
	}
	if out, err := exec.Command("uname", "-r").Output(); err == nil {
		h.Kernel = strings.TrimSpace(string(out))
	}
	h.DiskFree, h.DiskSize = diskUsage("/")
	a.tasks.fill(&h)
	var reply proto.HelloReply
	if err := a.do(context.Background(), "POST", "/api/agent/hello", h, &reply); err != nil {
		return err
	}
	a.learnServers(reply.Servers)
	a.wantSum, a.wantVersion = reply.AgentSum, reply.ServerVersion
	return nil
}

func (a *Agent) loop() {
	log.Printf("GBackup Agent %s → %s", proto.Version, a.cfg.Server)
	go a.worker()
	go a.probeLoop()
	backoff := time.Second
	helloed := "" // panel that knows about us
	lastHello := time.Time{}
	retry := func() { // with several panels the next attempt goes to another one, so don't wait long
		limit := time.Minute
		if len(a.srv.all()) > 1 {
			limit = 5 * time.Second
		}
		time.Sleep(min(backoff, limit))
		backoff = min(backoff*2, limit)
	}
	for {
		if u := a.srv.current(); helloed != u || time.Since(lastHello) > 10*time.Minute {
			if err := a.hello(); err != nil {
				log.Printf("连接面板失败: %v（%s 后重试）", err, backoff)
				retry()
				continue
			}
			if helloed != u {
				log.Printf("已连接面板 %s", u)
			}
			helloed, lastHello = u, time.Now()
		}
		a.selfUpdate()
		var pr proto.PollResponse
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		err := a.do(ctx, "GET", "/api/agent/poll", nil, &pr)
		cancel()
		if err != nil {
			var he *httpError
			if errors.As(err, &he) && he.code == 401 {
				log.Printf("令牌无效（服务器可能已在面板中删除），60 秒后重试")
				time.Sleep(time.Minute)
				continue
			}
			log.Printf("poll: %v", err)
			helloed = "" // the panel may have changed its role or lost track of us
			retry()
			continue
		}
		backoff = time.Second
		for _, t := range pr.Tasks {
			switch t.Type {
			case "fs":
				a.background(a.handleFS, t)
			case "inspect":
				a.background(a.handleInspect, t)
			default:
				if !a.tasks.known(t.RunID) {
					a.tasks.start(t.RunID)
					a.busy.Add(1)
					a.work <- t
				}
			}
		}
	}
}

func (a *Agent) worker() {
	for t := range a.work {
		a.runTask(t)
		a.busy.Add(-1)
	}
}

func (a *Agent) background(f func(proto.Task), t proto.Task) {
	a.busy.Add(1)
	go func() {
		defer a.busy.Add(-1)
		f(t)
	}()
}

// ---------- logging back to the panel ----------

type RunLog struct {
	a     *Agent
	runID string
	mu    sync.Mutex
	buf   []string
	bytes int64
	phase string
	done  chan struct{}
}

func (a *Agent) newRunLog(runID string) *RunLog {
	l := &RunLog{a: a, runID: runID, done: make(chan struct{})}
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				l.flush()
			case <-l.done:
				return
			}
		}
	}()
	return l
}

func (l *RunLog) Printf(format string, args ...any) {
	line := time.Now().Format("15:04:05") + "  " + fmt.Sprintf(format, args...)
	tag := l.runID
	if len(tag) > 6 {
		tag = tag[:6]
	}
	log.Printf("[%s] %s", tag, fmt.Sprintf(format, args...))
	l.mu.Lock()
	l.buf = append(l.buf, line)
	l.mu.Unlock()
}

func (l *RunLog) Phase(p string) {
	l.mu.Lock()
	l.phase = p
	l.mu.Unlock()
}

func (l *RunLog) SetBytes(n int64) {
	l.mu.Lock()
	l.bytes = n
	l.mu.Unlock()
}

func (l *RunLog) flush() {
	l.mu.Lock()
	lp := proto.LogPush{Lines: l.buf, Bytes: l.bytes, Phase: l.phase}
	l.buf = nil
	l.mu.Unlock()
	if len(lp.Lines) == 0 && lp.Bytes == 0 && lp.Phase == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := l.a.do(ctx, "POST", "/api/agent/runs/"+l.runID+"/log", lp, nil); err != nil {
		l.mu.Lock()
		l.buf = append(lp.Lines, l.buf...) // retry next tick
		l.mu.Unlock()
	}
}

func (l *RunLog) Close() {
	close(l.done)
	l.flush()
}

func (a *Agent) runTask(t proto.Task) {
	lg := a.newRunLog(t.RunID)
	var fin proto.Finish
	var err error
	start := time.Now()
	switch t.Type {
	case "backup":
		fin.Snapshot, fin.Size, err = runBackup(t, lg)
	case "restore":
		err = runRestore(t, lg)
	default:
		err = fmt.Errorf("未知任务类型 %s", t.Type)
	}
	if err != nil {
		fin.Status, fin.Error = "failed", err.Error()
		lg.Printf("✖ 失败：%v", err)
	} else {
		fin.Status = "success"
		lg.Printf("✔ 完成，用时 %s", time.Since(start).Round(time.Second))
	}
	lg.Close()
	a.tasks.finish(t.RunID, fin)
	// Keep trying: the panel would otherwise report a good backup as failed.
	for i := 0; i < 300; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		e := a.do(ctx, "POST", "/api/agent/runs/"+t.RunID+"/finish", fin, nil)
		cancel()
		if !panelDown(e) {
			return
		}
		time.Sleep(min(time.Duration(i+1)*3*time.Second, 30*time.Second))
	}
}

// ---------- file browser RPC ----------

func (a *Agent) handleFS(t proto.Task) {
	res := proto.RPCResult{Path: filepath.Clean(t.Path), Entries: []proto.FSEntry{}}
	if runtime.GOOS != "windows" {
		res.Path = filepath.ToSlash(res.Path)
	}
	ents, err := os.ReadDir(res.Path)
	if err != nil {
		res.Error = err.Error()
	}
	for _, e := range ents {
		fe := proto.FSEntry{Name: e.Name(), Dir: e.IsDir()}
		if info, err := e.Info(); err == nil {
			fe.ModTime = info.ModTime().Unix()
			if !e.IsDir() {
				fe.Size = info.Size()
			}
			if info.Mode()&os.ModeSymlink != 0 {
				if st, err := os.Stat(filepath.Join(res.Path, e.Name())); err == nil && st.IsDir() {
					fe.Dir = true
				}
			}
		}
		res.Entries = append(res.Entries, fe)
	}
	sort.Slice(res.Entries, func(i, j int) bool {
		if res.Entries[i].Dir != res.Entries[j].Dir {
			return res.Entries[i].Dir
		}
		return strings.ToLower(res.Entries[i].Name) < strings.ToLower(res.Entries[j].Name)
	})
	if len(res.Entries) > 2000 {
		res.Entries = res.Entries[:2000]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := a.do(ctx, "POST", "/api/agent/rpc/"+t.ID, res, nil); err != nil {
		log.Printf("rpc reply: %v", err)
	}
}
