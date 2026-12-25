package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func packBatch(items []batchItem, data string) []byte {
	head, _ := json.Marshal(items)
	var b bytes.Buffer
	binary.Write(&b, binary.BigEndian, uint32(len(head)))
	b.Write(head)
	b.WriteString(data)
	return b.Bytes()
}

func TestUnpackBatch(t *testing.T) {
	for _, bad := range []string{"", "../x", "/x", "a/../../x", "a//b", `a\b`} {
		dir := t.TempDir()
		if _, err := unpackBatch(bytes.NewReader(packBatch([]batchItem{{Path: bad, Size: 1}}, "x")), dir); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := unpackBatch(bytes.NewReader(packBatch([]batchItem{{Path: "f", Size: 5}}, "abc")), t.TempDir()); err == nil {
		t.Error("a truncated batch was accepted")
	}
}

func TestBatchUpload(t *testing.T) {
	if _, err := exec.LookPath(env("GB_RCLONE", "rclone")); err != nil {
		t.Skip("rclone not installed")
	}
	drive := t.TempDir()
	t.Setenv("GB_DEV_REMOTE", filepath.ToSlash(drive))
	os.MkdirAll(filepath.Join(drive, "to", "blocked"), 0o700) // a folder where a file should go
	os.WriteFile(filepath.Join(drive, "to", "blocked", "x"), nil, 0o600)
	os.WriteFile(filepath.Join(drive, "to", "old.txt"), []byte("old"), 0o600)
	s := testServer(t)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /{id}", s.handleDriveBatch)
	mux.HandleFunc("GET /{id}", s.handleDriveBatchStatus)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	send := func(id string, body []byte) (code int, out string) {
		code, out = post(t, srv.URL+"/"+id+"?path=to", "", string(body))
		for deadline := time.Now().Add(40 * time.Second); code == 202 && time.Now().Before(deadline); {
			resp, err := http.Get(srv.URL + "/" + id)
			if err != nil {
				t.Fatal(err)
			}
			var b bytes.Buffer
			b.ReadFrom(resp.Body)
			resp.Body.Close()
			code, out = resp.StatusCode, b.String()
		}
		return code, out
	}
	good := packBatch([]batchItem{{Path: "空 目录/内层", Dir: true}, {Path: "a/一.txt", Size: 3}, {Path: "old.txt", Size: 3}, {Path: "empty"}}, "onenew")
	for range 2 { // the second time as if the answer got lost
		if code, out := send("aaaaaaaaaaaaaaaa", good); code != 200 || !strings.Contains(out, `"failed":{}`) {
			t.Fatalf("%d %s", code, out)
		}
	}
	for name, want := range map[string]string{"a/一.txt": "one", "old.txt": "new", "empty": ""} {
		if b, err := os.ReadFile(filepath.Join(drive, "to", name)); err != nil || string(b) != want {
			t.Errorf("%s: %q %v", name, b, err)
		}
	}
	if st, err := os.Stat(filepath.Join(drive, "to", "空 目录", "内层")); err != nil || !st.IsDir() {
		t.Error("empty folder missing")
	}
	code, out := send("bbbbbbbbbbbbbbbb", packBatch([]batchItem{{Path: "blocked", Size: 1}, {Path: "fine", Size: 1}}, "12"))
	if code != 200 || !strings.Contains(out, `"blocked":`) || strings.Contains(out, `"fine"`) {
		t.Errorf("one bad file: %d %s", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(drive, "to", "fine")); string(b) != "2" {
		t.Error("the good file of a mixed batch is missing")
	}
	if code, _ := send("cccccccccccccccc", good[:len(good)-2]); code != 408 {
		t.Errorf("truncated: %d", code)
	}
	if n := s.upd.uploads; n != 0 {
		t.Errorf("%d uploads still counted", n)
	}
}

// A batch that has to wait for others is answered at once, can be cancelled, and leaves nothing behind.
func TestBatchQueue(t *testing.T) {
	drive := t.TempDir()
	t.Setenv("GB_FAKE_RCLONE", drive)
	t.Setenv("GB_RCLONE", os.Args[0])
	t.Setenv("GB_DEV_REMOTE", "x:")
	s := testServer(t)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /{id}", s.handleDriveBatch)
	mux.HandleFunc("GET /{id}", s.handleDriveBatchStatus)
	mux.HandleFunc("DELETE /{id}", s.handleDriveBatchStatus)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	call := func(method, id string) (int, string) {
		req, _ := http.NewRequest(method, srv.URL+"/"+id, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var b bytes.Buffer
		b.ReadFrom(resp.Body)
		return resp.StatusCode, b.String()
	}
	body := string(packBatch([]batchItem{{Path: "f", Size: 1}}, "x"))
	held := 0
	defer func() {
		for ; held > 0; held-- {
			<-batchSlot
		}
	}()
	for ; held < batchRuns; held++ {
		batchSlot <- struct{}{}
	}
	const waits, dropped = "queuedbatchwaits", "queuedbatchcancel"
	for _, id := range []string{waits, dropped} {
		start := time.Now()
		if code, out := post(t, srv.URL+"/"+id+"?nowait=1", "", body); code != 202 {
			t.Fatalf("%s: %d %s", id, code, out)
		}
		if d := time.Since(start); d > batchAnswer/2 {
			t.Errorf("nowait took %s", d)
		}
	}
	call("DELETE", dropped)
	if code, out := call("GET", dropped); code != 400 || !strings.Contains(out, "中断") {
		t.Errorf("cancelled: %d %s", code, out)
	}
	if code, _ := call("GET", waits+"?nowait=1"); code != 202 {
		t.Errorf("ran without a free slot: %d", code)
	}
	<-batchSlot
	held--
	code, out := call("GET", waits)
	for deadline := time.Now().Add(20 * time.Second); code == 202 && time.Now().Before(deadline); {
		code, out = call("GET", waits)
	}
	if code != 200 {
		t.Errorf("after a slot was free: %d %s", code, out)
	}
	if n := s.upd.uploads; n != 0 {
		t.Errorf("%d uploads still counted", n)
	}
}
