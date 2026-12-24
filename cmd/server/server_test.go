package main

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gbackup/internal/proto"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &Server{st: st, wakers: map[string]chan struct{}{}, rpcs: map[string][]*proto.Task{}, fails: map[string][]time.Time{}}
}

func testJob(id, agent, name, folder string) *Job {
	j := &Job{AgentID: agent}
	j.ID, j.Name, j.Folder, j.KeepLast = id, name, folder, 7
	return j
}

func TestHelloAndRunningRuns(t *testing.T) {
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d) }
	cases := []struct {
		name, known, sent string
		started, lastSeen time.Time
		want              string
	}{
		{"periodic hello", "p1", "p1", ago(time.Hour), ago(2 * time.Second), "running"},
		{"restarted", "p1", "p2", ago(time.Hour), ago(2 * time.Second), "failed"},
		{"old agent, still reporting", "", "", ago(time.Hour), ago(2 * time.Second), "running"},
		{"old agent, silent", "", "", ago(time.Hour), ago(10 * time.Minute), "failed"},
		{"task never arrived", "p1", "p1", ago(10 * time.Minute), time.Time{}, "failed"},
		{"just dispatched", "p1", "p1", ago(time.Second), time.Time{}, "running"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := testServer(t)
			s.st.S.Agents = []*Agent{{ID: "a", Token: "tok", Instance: c.known}}
			run := &Run{ID: "r", AgentID: "a", Status: "running", Started: c.started, lastSeen: c.lastSeen}
			s.st.S.Runs = []*Run{run}
			r := httptest.NewRequest("POST", "/api/agent/hello", strings.NewReader(`{"instance":"`+c.sent+`"}`))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Authorization", "Bearer tok")
			w := httptest.NewRecorder()
			s.agentAuth(s.handleAgentHello)(w, r)
			if w.Code != 200 || run.Status != c.want {
				t.Errorf("code %d, status %q, want %q", w.Code, run.Status, c.want)
			}
		})
	}
}

func TestDispatchedPrunePrefixes(t *testing.T) {
	t.Setenv("GB_DEV_REMOTE", "/unused")
	s := testServer(t)
	s.st.S.Jobs = []*Job{
		testJob("1", "a", "api", "x"), // formerly "web"
		testJob("2", "b", "db", "x"),
		testJob("3", "c", "same", "y"), testJob("4", "d", "same", "y"),
	}
	s.st.S.Runs = []*Run{{ID: "old", Type: "backup", JobID: "1", AgentID: "a", Status: "success", Snapshot: "web-20261220-033000.tar.zst"}}
	dispatch := func(agent, job string) *proto.JobSpec {
		s.st.S.Runs = append(s.st.S.Runs, &Run{ID: "run" + job, Type: "backup", JobID: job, AgentID: agent, Status: "queued"})
		tasks := s.collectTasks(agent)
		if len(tasks) != 1 {
			t.Fatalf("got %d tasks", len(tasks))
		}
		return tasks[0].Job
	}
	if got := dispatch("a", "1"); !slices.Equal(got.PrunePrefixes, []string{"api", "web"}) || got.KeepLast != 7 {
		t.Errorf("renamed job: %+v", got)
	}
	if got := dispatch("c", "3"); got.KeepLast != 0 {
		t.Errorf("same name in same folder must not prune: %+v", got)
	}
	if s.st.Job("3").KeepLast != 7 {
		t.Error("stored job was modified")
	}
}

func TestClientIP(t *testing.T) {
	cases := []struct{ remote, xff, want string }{
		{"203.0.113.9:1", "", "203.0.113.9"},
		{"203.0.113.9:1", "1.2.3.4", "203.0.113.9"}, // direct connection: header ignored
		{"172.18.0.3:1", "198.51.100.7", "198.51.100.7"},
		{"172.18.0.1:1", "1.2.3.4, 198.51.100.7", "198.51.100.7"}, // spoofed entry before the proxy's
		{"127.0.0.1:1", "1.2.3.4, 198.51.100.7, 10.0.0.2", "198.51.100.7"},
		{"172.18.0.1:1", "garbage", "172.18.0.1"},
		{"[::ffff:203.0.113.9]:1", "", "203.0.113.9"},
		{"[2001:db8::1]:1", "1.2.3.4", "2001:db8::1"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := clientIP(r); got != c.want {
			t.Errorf("%s / %q: got %s, want %s", c.remote, c.xff, got, c.want)
		}
	}
}

func TestStorageByServer(t *testing.T) {
	if _, err := exec.LookPath(env("GB_RCLONE", "rclone")); err != nil {
		t.Skip("rclone not installed")
	}
	drive := t.TempDir()
	t.Setenv("GB_DEV_REMOTE", filepath.ToSlash(drive))
	s := testServer(t)
	s.st.S.Agents = []*Agent{{ID: "a1", Name: "s1"}, {ID: "a2", Name: "s2"}}
	s.st.S.Jobs = []*Job{testJob("1", "a1", "web", "VPS/s1/web"), testJob("2", "a2", "db", "VPS/s2/db"), testJob("3", "a2", "flat", "VPS/flat")}
	for f, n := range map[string]int{
		"VPS/s1/web/web-1.tar": 1, "VPS/s2/db/db-1.tar": 2, "VPS/flat/flat-1.tar": 4,
		"s1/legacy/x.tar": 8, "VPS/gone/oldjob/x.tar": 16, "photos/a.png": 32, "loose.txt": 64,
	} {
		p := filepath.Join(drive, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	info := s.computeStorage(context.Background())
	if info.Error != "" {
		t.Fatal(info.Error)
	}
	servers, groups := map[string]int64{}, map[string]string{}
	for _, g := range info.Agents {
		servers[g.Name], groups[g.Key] = g.Bytes, g.Name
	}
	for name, want := range map[string]int64{"s1": 9, "s2": 6, "gone": 16, "photos": 32} {
		if servers[name] != want {
			t.Errorf("server %s: %d, want %d", name, servers[name], want)
		}
	}
	if len(servers) != 4 {
		t.Errorf("servers: %v", servers)
	}
	jobs := map[string]string{}
	for _, j := range info.Jobs {
		jobs[j.Key] = groups[j.Group]
	}
	for key, want := range map[string]string{"VPS/s1/web": "s1", "VPS/s2/db": "s2", "VPS/flat": "s2", "s1/legacy": "s1", "VPS/gone/oldjob": "gone"} {
		if jobs[key] != want {
			t.Errorf("job %s in group %q, want %q (%v)", key, jobs[key], want, jobs)
		}
	}
	if info.dirs["VPS"] != 23 || info.dirs["VPS/s1"] != 1 {
		t.Errorf("folder sizes: %v", info.dirs)
	}
}

func TestCleanDrivePath(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "/": "", "a/b/": "a/b", "v1..v2/x": "v1..v2/x", "../../etc": "etc", "a/../../b": "b", `a\..\..\b`: "b", "..": "",
	} {
		if got, err := cleanDrivePath(in); err != nil || got != want {
			t.Errorf("%q: got %q, %v, want %q", in, got, err, want)
		}
	}
}
