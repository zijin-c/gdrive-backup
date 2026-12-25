package main

import (
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// Without a word a panel that can't write its data would work until the next update, and then forget
// everything since.
func TestFailedSave(t *testing.T) {
	d := newDriveTest(t)
	d.mux.HandleFunc("POST /api/shares", d.s.handleCreateShare)
	d.mux.HandleFunc("GET /api/overview", d.s.handleOverview)
	d.put("f.txt", "hello")
	call := func(method, url, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, url, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		d.mux.ServeHTTP(w, r)
		return w
	}
	st := d.s.st
	block := st.path + ".tmp"
	if err := os.Mkdir(block, 0o700); err != nil {
		t.Fatal(err)
	}
	if w := call("POST", "/api/shares", `{"path":"f.txt"}`); w.Code != 500 || len(st.S.Shares) != 0 {
		t.Errorf("a share that is not stored: %d %s", w.Code, w.Body)
	}
	if w := call("GET", "/api/overview", ""); strings.Contains(w.Body.String(), `"save_error":""`) {
		t.Error("the overview says nothing")
	}

	oldExec, oldBuild := execBinary, buildOf
	defer func() { execBinary, buildOf = oldExec, oldBuild }()
	buildOf = func(string) (string, error) { return c2, nil }
	started := false
	execBinary = func(string) error { started = true; return errors.New("test") }
	releases(t, release{Commit: c2, Stamp: 200}, []byte("panel"), "")
	d.s.upd.begin()
	d.s.applyUpdate(release{Commit: c2, Stamp: 200})
	if started || !strings.Contains(d.s.upd.err, "无法保存到磁盘") || d.s.upd.closing {
		t.Errorf("restarted without having saved: %v %q", started, d.s.upd.err)
	}

	if err := os.Remove(block); err != nil {
		t.Fatal(err)
	}
	d.s.schedTick() // tries again by itself
	if w := call("GET", "/api/overview", ""); !strings.Contains(w.Body.String(), `"save_error":""`) {
		t.Error("the warning stays")
	}
	if w := call("POST", "/api/shares", `{"path":"f.txt"}`); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	again, err := OpenStore(st.dir)
	if err != nil || len(again.S.Shares) != 1 {
		t.Errorf("the share is gone after a restart: %v", err)
	}
}
