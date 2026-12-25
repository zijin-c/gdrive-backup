package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var (
	c1 = strings.Repeat("1", 40)
	c2 = strings.Repeat("2", 40)
	c3 = strings.Repeat("3", 40)
)

func setBuild(t *testing.T, commit, stamp string) {
	oc, os := buildCommit, buildStamp
	buildCommit, buildStamp = commit, stamp
	t.Cleanup(func() { buildCommit, buildStamp = oc, os })
}

// releases serves one build the way GitHub does.
func releases(t *testing.T, rel release, bin []byte, sum string) {
	if sum == "" {
		h := sha256.Sum256(bin)
		sum = hex.EncodeToString(h[:])
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest/download/build.json":
			json.NewEncoder(w).Encode(rel)
		case "/download/build-" + rel.Commit + "/SHA256SUMS":
			fmt.Fprintf(w, "%s  gbackup-server-linux-%s\n", sum, runtime.GOARCH)
		case "/download/build-" + rel.Commit + "/gbackup-server-linux-" + runtime.GOARCH:
			w.Write(bin)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("GB_UPDATE_URL", srv.URL)
}

func fakeExec(t *testing.T) *[]string {
	var started []string
	oe, ob := execBinary, buildOf
	execBinary = func(f string) error { started = append(started, filepath.Base(f)); return errors.New("fake") }
	buildOf = func(f string) (string, error) { return filepath.Base(f)[len("gbackup-server-"):], nil }
	t.Cleanup(func() { execBinary, buildOf = oe, ob })
	return &started
}

func TestFetchBuildVerifies(t *testing.T) {
	fakeExec(t)
	setBuild(t, c1, "100")
	dir := t.TempDir()
	rel := release{Commit: c2, Stamp: 200}
	releases(t, rel, []byte("program"), strings.Repeat("0", 64))
	if err := fetchBuild(context.Background(), dir, rel); err == nil {
		t.Fatal("accepted a wrong checksum")
	}
	if readInstalled(dir).Commit != "" {
		t.Fatal("installed a rejected build")
	}
	releases(t, rel, []byte("program"), "")
	if err := fetchBuild(context.Background(), dir, rel); err != nil {
		t.Fatal(err)
	}
	if err := fetchBuild(context.Background(), dir, release{Commit: "../../x", Stamp: 300}); err == nil {
		t.Fatal("accepted a bad commit")
	}
	if in := readInstalled(dir); in.Commit != c2 || in.Stamp != 200 {
		t.Fatalf("%+v", in)
	}
}

func TestStartInstalled(t *testing.T) {
	started := fakeExec(t)
	setBuild(t, c1, "100")
	dir := t.TempDir()
	os.MkdirAll(binDir(dir), 0o700)
	writeInstalled(dir, installed{Commit: c3, Stamp: 300, Prev: &installed{Commit: c2, Stamp: 200}})
	for range maxStarts + 1 {
		startInstalled(dir)
	}
	want := []string{"gbackup-server-" + c3, "gbackup-server-" + c3, "gbackup-server-" + c3, "gbackup-server-" + c2}
	if strings.Join(*started, " ") != strings.Join(want, " ") {
		t.Fatalf("started %v", *started)
	}
	if in := readInstalled(dir); in.Bad != c3 || in.Commit != c2 {
		t.Fatalf("%+v", in)
	}
	// the build itself proves healthy
	setBuild(t, c2, "200")
	*started = nil
	startInstalled(dir)
	markHealthy(dir)
	if len(*started) != 0 || readInstalled(dir).Attempts != 0 {
		t.Fatal("restarted itself or kept counting")
	}
	// a newer image wins
	setBuild(t, c3, "300")
	startInstalled(dir)
	if len(*started) != 0 || readInstalled(dir).Commit != "" {
		t.Fatal("image is newer but the old build is still there")
	}
}

func TestStandbyFollows(t *testing.T) {
	started := fakeExec(t)
	setBuild(t, c1, "100")
	s := testServer(t)
	s.dataDir = t.TempDir()
	releases(t, release{Commit: c2, Stamp: 200}, []byte("program"), "")
	leader := &nodePing{Commit: c2, Stamp: 200}
	s.follow(leader)
	s.follow(leader)
	if s.upd.phase != "" {
		t.Fatal("followed at once")
	}
	s.follow(nil) // the active panel went away: start over
	s.follow(leader)
	s.upd.followSince = time.Now().Add(-2 * followDelay)
	s.follow(&nodePing{Commit: c1, Stamp: 100})
	s.follow(leader)
	if s.upd.phase != "" {
		t.Fatal("did not start over")
	}
	s.upd.followSince = time.Now().Add(-2 * followDelay)
	s.follow(leader)
	for i := 0; i < 100 && s.upd.note() == "正在更新"; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if len(*started) != 1 || (*started)[0] != "gbackup-server-"+c2 {
		t.Fatalf("started %v, note %q", *started, s.upd.note())
	}
	if readInstalled(s.dataDir).Commit != "" || !s.upd.uploadStart() {
		t.Fatal("a failed update left traces")
	}
}

// The real thing: a panel updates itself and keeps its address, pid and data.
func TestUpdateRestartsIntoNewBuild(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs exec")
	}
	dir := t.TempDir()
	build := func(commit, stamp string) string {
		f := filepath.Join(dir, "panel-"+stamp)
		out, err := exec.Command("go", "build", "-ldflags", "-X main.buildCommit="+commit+" -X main.buildStamp="+stamp, "-o", f, ".").CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, out)
		}
		return f
	}
	old := build(c1, "100")
	bin, err := os.ReadFile(build(c2, "200"))
	if err != nil {
		t.Fatal(err)
	}
	releases(t, release{Commit: c2, Stamp: 200, Version: "9"}, bin, "")
	const addr = "127.0.0.1:28997"
	cmd := exec.Command(old)
	cmd.Env = append(os.Environ(), "GB_ADDR="+addr, "GB_DATA="+filepath.Join(dir, "data"), "GB_ADMIN_PASSWORD=test-password", "GB_DEV_REMOTE="+dir)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	var cookie *http.Cookie
	call := func(method, path, body string) (int, string) {
		r, _ := http.NewRequest(method, "http://"+addr+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			return 0, err.Error()
		}
		defer resp.Body.Close()
		for _, c := range resp.Cookies() {
			cookie = c
		}
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	wait := func(what string, ok func() bool) {
		t.Helper()
		for i := 0; i < 150; i++ {
			if ok() {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("timeout: " + what)
	}
	wait("login", func() bool { c, _ := call("POST", "/api/login", `{"password":"test-password"}`); return c == 200 })
	var share struct{ ID string }
	if code, body := call("POST", "/api/shares", `{"path":"f.txt","size":5}`); code != 200 || json.Unmarshal([]byte(body), &share) != nil {
		t.Fatalf("%d %s", code, body)
	}
	if code, body := call("POST", "/api/update", "{}"); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	wait("new build", func() bool { // the session is still valid
		c, b := call("GET", "/api/update?check=0", "")
		var u struct{ Commit string } // of the running build; "latest" names the new one from the start
		return c == 200 && json.Unmarshal([]byte(b), &u) == nil && u.Commit == c2
	})
	if out, _ := os.Readlink(fmt.Sprintf("/proc/%d/exe", cmd.Process.Pid)); !strings.HasSuffix(out, c2) {
		t.Fatalf("pid runs %s", out)
	}
}
