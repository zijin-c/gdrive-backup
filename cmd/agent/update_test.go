package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gbackup/internal/proto"
)

func TestUpdateDue(t *testing.T) {
	mk := func(f func(*Agent)) *Agent {
		a := &Agent{managed: true, build: "old", wantSum: "new", wantVersion: proto.Version}
		f(a)
		return a
	}
	for name, c := range map[string]struct {
		a    *Agent
		want bool
	}{
		"due":         {mk(func(a *Agent) {}), true},
		"same":        {mk(func(a *Agent) { a.wantSum = "old" }), false},
		"old panel":   {mk(func(a *Agent) { a.wantSum = "" }), false},
		"older panel": {mk(func(a *Agent) { a.wantVersion = "1.2.0" }), false},
		"busy":        {mk(func(a *Agent) { a.busy.Add(1) }), false},
		"unmanaged":   {mk(func(a *Agent) { a.managed = false }), false},
		"just failed": {mk(func(a *Agent) { a.nextUpdate = time.Now().Add(time.Minute) }), false},
	} {
		if got := c.a.updateDue(); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// One panel still has another agent, the next one the wanted program.
func TestUpdateChecksSum(t *testing.T) {
	serve := func(body string) string {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
		t.Cleanup(s.Close)
		return s.URL
	}
	dir := t.TempDir()
	good := "#!/bin/sh\nexit 0\n"
	f := filepath.Join(dir, "x")
	os.WriteFile(f, []byte(good), 0o755)
	sum := fileSum(f)
	client := http.DefaultClient
	if err := download(client, serve("something else"), f, sum); err == nil {
		t.Error("accepted another program")
	}
	if err := download(client, serve(good), f, sum); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat("/bin/sh"); err != nil {
		return
	}
	dst := filepath.Join(dir, "agent")
	os.WriteFile(dst, []byte("old"), 0o755)
	a := &Agent{wantSum: sum, srv: newServers(Config{Server: serve("other"), Servers: []string{serve(good)}})}
	if err := a.update(dst); err != nil || fileSum(dst) != sum {
		t.Errorf("not replaced: %v", err)
	}
}
