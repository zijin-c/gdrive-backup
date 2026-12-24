package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gbackup/internal/proto"
)

// The test binary doubles as a fake rclone, see TestTransfersThatBreakOff.
func TestMain(m *testing.M) {
	if dir := os.Getenv("GB_FAKE_RCLONE"); dir != "" && len(os.Args) > 1 {
		switch os.Args[1] {
		case "lsjson":
			if strings.HasSuffix(os.Args[2], "missing") {
				os.Stderr.WriteString("drive went away")
				os.Exit(1)
			}
			os.Stdout.WriteString(`{"Name":"backup.tar","Size":200000,"ModTime":"2026-01-01T00:00:00Z","IsDir":false}`)
		case "cat":
			if !strings.HasSuffix(os.Args[2], "missing") {
				os.Stdout.Write(make([]byte, 100_000))
			}
			os.Stderr.WriteString("drive went away")
			os.Exit(1)
		case "purge":
			if strings.HasSuffix(os.Args[2], "gone") {
				os.Stderr.WriteString("directory not found")
			} else {
				os.Stderr.WriteString("permission denied")
			}
			os.Exit(3)
		case "rcat":
			b, _ := io.ReadAll(os.Stdin)
			os.WriteFile(filepath.Join(dir, "stored"), b, 0o600)
		}
		os.Exit(0)
	}
	code := m.Run()
	rcd.stop()
	os.Exit(code)
}

type testNode struct {
	*Server
	url  string
	down atomic.Bool
	h    atomic.Value // http.Handler
}

func (n *testNode) boot(t *testing.T, dir, role, secret string, peers ...string) {
	t.Helper()
	st, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	n.Server = &Server{st: st, dataDir: dir, wakers: map[string]chan struct{}{}, rpcs: map[string][]*proto.Task{},
		rpcWait: map[string]chan *proto.RPCResult{}, fails: map[string][]time.Time{}}
	t.Setenv("GB_NODE_URL", n.url)
	t.Setenv("GB_PEERS", strings.Join(peers, ","))
	t.Setenv("GB_CLUSTER_SECRET", secret)
	t.Setenv("GB_CLUSTER_ROLE", role)
	if n.cluster, err = newCluster(n.Server); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	n.routes(mux)
	n.h.Store(n.clusterMW(mux))
}

func newNode(t *testing.T) *testNode {
	n := &testNode{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.down.Load() {
			panic(http.ErrAbortHandler)
		}
		n.h.Load().(http.Handler).ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	n.url = srv.URL
	return n
}

const testSecret = "0123456789abcdef"

func newPair(t *testing.T) (a, b *testNode) {
	a, b = newNode(t), newNode(t)
	a.boot(t, t.TempDir(), "primary", testSecret, b.url)
	b.boot(t, t.TempDir(), "standby", testSecret, a.url)
	a.st.S.Settings.PasswordHash = hashPassword("panel-password")
	a.st.S.Agents = []*Agent{{ID: "a1", Name: "s1", Token: "tok1", LastSeen: time.Now()}, {ID: "a2", Name: "s2", Token: "tok2", LastSeen: time.Now()}}
	a.st.S.Runs = []*Run{{ID: "r1", Type: "backup", AgentID: "a1", Status: "running", Started: time.Now(), Created: time.Now()}}
	a.st.AppendLog("r1", []string{"hello log"})
	a.st.Save()
	b.cluster.round()
	return a, b
}

func post(t *testing.T, url, token, body string) (int, string) {
	t.Helper()
	r, _ := http.NewRequest("POST", url, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func (n *testNode) leaderLostFor(d time.Duration) {
	n.cluster.mu.Lock()
	n.cluster.leaderSeen = time.Now().Add(-d)
	n.cluster.mu.Unlock()
}

func wantActive(t *testing.T, step string, a, b *testNode, wa, wb bool) {
	t.Helper()
	if a.active() != wa || b.active() != wb {
		t.Fatalf("%s: active a=%v b=%v, want %v %v (b waits: %q)", step, a.active(), b.active(), wa, wb, b.cluster.waiting)
	}
}

func TestClusterFailover(t *testing.T) {
	a, b := newPair(t)
	wantActive(t, "start", a, b, true, false)
	if b.st.Agent("a2") == nil || b.st.ReadLog("r1") != "hello log\n" {
		t.Fatal("state or log not replicated")
	}

	// a standby forwards: the login lands on the active panel
	if code, body := post(t, b.url+"/api/login", "", `{"password":"panel-password"}`); code != 200 {
		t.Fatalf("login through standby: %d %s", code, body)
	}
	if len(a.st.S.Sessions) != 1 {
		t.Fatal("no session on the active panel")
	}
	b.cluster.round()
	if len(b.st.S.Sessions) != 1 {
		t.Fatal("change not replicated")
	}

	a.down.Store(true)
	b.cluster.round()
	wantActive(t, "too early", a, b, true, false)
	b.leaderLostFor(time.Hour)
	b.cluster.round()
	wantActive(t, "no agent confirms", a, b, true, false)
	if code, _ := post(t, b.url+"/api/login", "", `{}`); code != 503 {
		t.Fatalf("got %d without an active panel", code)
	}

	post(t, b.url+"/api/agent/node", "tok1", `{"sees_active":true}`)
	b.cluster.round()
	wantActive(t, "an agent still reaches the primary", a, b, true, false)
	post(t, b.url+"/api/agent/node", "tok1", `{"sees_active":false}`)
	b.cluster.round()
	wantActive(t, "agents confirm", a, b, true, true)

	// the run ended while nobody listened; the agent reports it when it says hello
	if code, body := post(t, b.url+"/api/agent/hello", "tok1", `{"instance":"x","done":{"r1":{"status":"success","size":5}}}`); code != 200 || !strings.Contains(body, a.url) {
		t.Fatalf("hello: %d %s", code, body)
	}
	if r := b.st.Run("r1"); r.Status != "success" || r.Size != 5 {
		t.Fatalf("run: %+v", r)
	}

	// the old primary returns, even after a restart, and gives way
	dir := a.dataDir
	a.boot(t, dir, "primary", testSecret, b.url)
	a.down.Store(false)
	a.cluster.round()
	wantActive(t, "old primary back", a, b, false, true)
	if a.st.Run("r1").Status != "success" {
		t.Fatal("old primary did not sync")
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "state-before-sync-*.json")); len(m) != 1 {
		t.Fatalf("backup of old state: %v", m)
	}
	b.cluster.round()
	wantActive(t, "stable", a, b, false, true)
}

func TestClusterHandover(t *testing.T) {
	a, b := newPair(t)
	a.st.mu.Lock()
	a.st.S.Settings.PublicURL = "https://last-second-change"
	a.st.Save()
	a.st.mu.Unlock()
	polled := make(chan string, 1)
	go func() {
		r, _ := http.NewRequest("GET", a.url+"/api/agent/poll", nil)
		r.Header.Set("Authorization", "Bearer tok2")
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			polled <- err.Error()
			return
		}
		body, _ := io.ReadAll(resp.Body)
		polled <- string(body)
	}()
	for waiting := false; !waiting; time.Sleep(5 * time.Millisecond) {
		a.wmu.Lock()
		waiting = a.wakers["a2"] != nil
		a.wmu.Unlock()
	}
	if err := a.cluster.handOver(b.url); err != nil {
		t.Fatal(err)
	}
	select {
	case body := <-polled:
		if !strings.Contains(body, `"tasks":[]`) {
			t.Fatalf("poll during handover: %s", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("agent still waiting on the old panel")
	}
	wantActive(t, "handover", a, b, false, true)
	if b.st.S.Settings.PublicURL != "https://last-second-change" {
		t.Fatal("last change lost")
	}
	a.cluster.round()
	b.cluster.round()
	wantActive(t, "stable", a, b, false, true)
	b.boot(t, b.dataDir, "standby", testSecret, a.url)
	b.cluster.round()
	wantActive(t, "role survives a restart", a, b, false, true)

	a.down.Store(true)
	if err := b.cluster.handOver(a.url); err == nil {
		t.Fatal("handover to a dead panel succeeded")
	}
	wantActive(t, "failed handover", a, b, false, true)
}

func TestClusterManualTakeover(t *testing.T) {
	a, b := newPair(t)
	if code, _ := post(t, b.url+"/api/cluster/promote", "", `{"password":"panel-password"}`); code != 409 {
		t.Fatalf("takeover while the primary is fine: %d", code)
	}
	a.down.Store(true)
	if code, _ := post(t, b.url+"/api/cluster/promote", "", `{"password":"wrong"}`); code != 401 {
		t.Fatalf("wrong password: %d", code)
	}
	if code, body := post(t, b.url+"/api/cluster/promote", "", `{"password":"panel-password"}`); code != 200 {
		t.Fatalf("takeover: %d %s", code, body)
	}
	wantActive(t, "manual takeover", a, b, true, true)
}

func TestClusterAuth(t *testing.T) {
	a, _ := newPair(t)
	evil := newNode(t)
	evil.boot(t, t.TempDir(), "standby", "another-secret-000", a.url)
	evil.cluster.round()
	if evil.cluster.synced || len(evil.st.S.Agents) > 0 || !strings.Contains(evil.cluster.nodes[a.url].err, "密钥不一致") {
		t.Fatalf("wrong secret: %+v", evil.cluster.nodes[a.url])
	}
	resp, err := http.Get(a.url + "/api/cluster/state")
	if err != nil || resp.StatusCode != 403 {
		t.Fatalf("unsigned request: %v %v", resp, err)
	}
	// clients can't pretend to be a standby to fake their address
	r, _ := http.NewRequest("GET", a.url+"/api/me", nil)
	r.Header.Set(clusterClientHeader, "1.2.3.4")
	if resp, err = http.DefaultClient.Do(r); err != nil || resp.StatusCode != 403 {
		t.Fatalf("forged client address: %v %v", resp, err)
	}
}

func TestTransfersThatBreakOff(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GB_FAKE_RCLONE", dir)
	t.Setenv("GB_RCLONE", os.Args[0])
	t.Setenv("GB_DEV_REMOTE", "x:")
	s := testServer(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			s.handleDriveDownload(w, r)
			return
		}
		s.handleDriveUpload(w, r)
	}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/?path=backup.tar")
	if err == nil {
		_, err = io.ReadAll(resp.Body)
	}
	if err == nil {
		t.Error("a truncated download looked complete")
	}
	resp, err = http.Get(srv.URL + "/?path=missing")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(resp.Body); resp.StatusCode != 502 || !strings.Contains(string(b), "went away") {
		t.Errorf("missing file: %d %s", resp.StatusCode, b)
	}

	// client goes away in the middle of an upload
	r, _ := http.NewRequest("POST", srv.URL+"/?name=f", io.MultiReader(bytes.NewReader(make([]byte, 50_000)), brokenReader{}))
	r.ContentLength = 100_000
	http.DefaultClient.Do(r)
	time.Sleep(500 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(dir, "stored")); err == nil {
		t.Error("a partial upload was stored")
	}
	resp, err = http.Post(srv.URL+"/?name=f", "", strings.NewReader("complete"))
	if b, _ := os.ReadFile(filepath.Join(dir, "stored")); err != nil || resp.StatusCode != 200 || string(b) != "complete" {
		t.Errorf("complete upload: %v %v %q", resp, err, b)
	}
}

func TestTrashKeepsWhatCouldNotBeDeleted(t *testing.T) {
	t.Setenv("GB_FAKE_RCLONE", t.TempDir())
	t.Setenv("GB_RCLONE", os.Args[0])
	t.Setenv("GB_DEV_REMOTE", "x:")
	s := testServer(t)
	s.st.S.Trash = []*TrashItem{{ID: "stuck"}, {ID: "gone"}}
	del := func(id string) int {
		r := httptest.NewRequest("DELETE", "/", nil)
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		s.handleDeleteTrash(w, r)
		return w.Code
	}
	if code := del("stuck"); code != 400 || len(s.st.S.Trash) != 2 {
		t.Errorf("failed delete: %d, %d items", code, len(s.st.S.Trash))
	}
	if code := del("gone"); code != 200 || len(s.st.S.Trash) != 1 {
		t.Errorf("already gone: %d, %d items", code, len(s.st.S.Trash))
	}
	w := httptest.NewRecorder()
	if s.handleEmptyTrash(w, httptest.NewRequest("POST", "/", nil)); w.Code != 400 || len(s.st.S.Trash) != 1 {
		t.Errorf("failed empty: %d, %d items", w.Code, len(s.st.S.Trash))
	}
}

func TestPasswordChangeSignsOutOthers(t *testing.T) {
	s := testServer(t)
	s.st.S.Settings.PasswordHash = hashPassword("old-password")
	exp := time.Now().Add(time.Hour)
	s.st.S.Sessions = map[string]*Session{"mine": {Expires: exp}, "other": {Expires: exp}}
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"old":"old-password","new":"new-password"}`))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: "gb_session", Value: "mine"})
	w := httptest.NewRecorder()
	s.handleChangePassword(w, r)
	if w.Code != 200 || len(s.st.S.Sessions) != 1 || s.st.S.Sessions["mine"] == nil {
		t.Errorf("%d %v", w.Code, s.st.S.Sessions)
	}
}

func TestInterruptedBackupSendsAlert(t *testing.T) {
	got := make(chan string, 1)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- string(b)
	}))
	defer hook.Close()
	s := testServer(t)
	s.st.S.Settings.Webhook = hook.URL
	s.st.S.Agents = []*Agent{{ID: "a1", Name: "s1", Instance: "p1", LastSeen: time.Now()}}
	s.st.S.Jobs = []*Job{testJob("j1", "a1", "nightly", "f")}
	s.st.S.Runs = []*Run{{ID: "r1", JobID: "j1", Type: "backup", AgentID: "a1", Status: "running", Started: time.Now().Add(-time.Hour)}}
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"instance":"p2"}`))
	r.Header.Set("Content-Type", "application/json")
	s.handleAgentHello(httptest.NewRecorder(), r, "a1")
	select {
	case msg := <-got:
		if !strings.Contains(msg, "nightly") || !strings.Contains(msg, "失败") {
			t.Error(msg)
		}
	case <-time.After(3 * time.Second):
		t.Error("no alert")
	}
	if s.st.Job("j1").LastStatus != "failed" {
		t.Error("job still looks fine")
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestClusterMembership(t *testing.T) {
	a, b := newPair(t)
	c := newNode(t)
	c.boot(t, t.TempDir(), "standby", testSecret, a.url, b.url)
	call := func(h http.HandlerFunc, u string) (int, string) {
		r := httptest.NewRequest("POST", "/", strings.NewReader(`{"url":"`+u+`"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h(w, r)
		return w.Code, w.Body.String()
	}
	for _, bad := range []string{"backup.example.com", "https://x.example.com/path", "https://u:p@x", "https://x;reboot", "http://:80", a.url} {
		if code, _ := call(a.handleAddNode, bad); code != 400 {
			t.Errorf("%q accepted: %d", bad, code)
		}
	}
	if code, _ := call(b.handleAddNode, c.url); code != 409 {
		t.Errorf("standby changed the list: %d", code)
	}
	a.cluster.round()
	a.cluster.nodes[b.url].Version = "1.1.0"
	if code, body := call(a.handleAddNode, c.url); code != 409 || !strings.Contains(body, b.url) {
		t.Errorf("added next to an outdated panel: %d %s", code, body)
	}
	a.cluster.round()
	for range 2 { // asking again only returns the command
		code, body := call(a.handleAddNode, c.url+"/")
		if code != 200 || !strings.Contains(body, testSecret) || !strings.Contains(body, b.url) || len(a.st.S.Nodes) != 3 {
			t.Fatalf("add: %d %s %v", code, body, a.st.S.Nodes)
		}
	}
	b.cluster.round()
	c.cluster.round()
	if !c.cluster.synced || len(b.cluster.urls()) != 3 || len(c.cluster.urls()) != 3 {
		t.Fatalf("lists: b=%v c=%v", b.cluster.urls(), c.cluster.urls())
	}
	b.boot(t, b.dataDir, "standby", testSecret, a.url) // GB_PEERS still only names a
	if len(b.cluster.urls()) != 3 {
		t.Fatal("list lost on restart")
	}

	// both a and b die: c takes over
	a.down.Store(true)
	b.down.Store(true)
	c.leaderLostFor(time.Hour)
	post(t, c.url+"/api/agent/node", "tok1", `{"sees_active":false}`)
	c.cluster.round()
	if !c.active() {
		t.Fatalf("c did not take over: %q", c.cluster.waiting)
	}
	a.down.Store(false)
	b.down.Store(false)
	a.cluster.round()
	b.cluster.round()
	c.cluster.round()
	if a.active() || b.active() || !c.active() || b.cluster.leader != c.url {
		t.Fatal("others should follow c")
	}

	// a removed panel never takes over, not even by hand
	if code, _ := call(c.handleRemoveNode, c.url); code != 400 {
		t.Errorf("removed the active panel: %d", code)
	}
	if code, body := call(c.handleRemoveNode, b.url); code != 200 || len(c.cluster.urls()) != 2 {
		t.Fatalf("remove: %d %s", code, body)
	}
	a.cluster.round()
	b.cluster.round()
	if len(a.cluster.urls()) != 2 || b.cluster.member {
		t.Fatalf("after removal: a=%v b member=%v", a.cluster.urls(), b.cluster.member)
	}
	c.down.Store(true)
	b.leaderLostFor(time.Hour)
	post(t, b.url+"/api/agent/node", "tok1", `{"sees_active":false}`)
	b.cluster.round()
	a.down.Store(true)
	if code, _ := post(t, b.url+"/api/cluster/promote", "", `{"password":"panel-password"}`); code != 409 || b.active() {
		t.Fatalf("removed panel took over (%d)", code)
	}
}
