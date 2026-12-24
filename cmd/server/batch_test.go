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
