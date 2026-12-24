package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRangeDownloads(t *testing.T) {
	if _, err := exec.LookPath(env("GB_RCLONE", "rclone")); err != nil {
		t.Skip("rclone not installed")
	}
	drive := t.TempDir()
	t.Setenv("GB_DEV_REMOTE", filepath.ToSlash(drive))
	data := make([]byte, 300_000)
	rand.New(rand.NewSource(1)).Read(data)
	os.WriteFile(filepath.Join(drive, "f.bin"), data, 0o600)
	os.WriteFile(filepath.Join(drive, "empty"), nil, 0o600)
	os.Mkdir(filepath.Join(drive, "dir"), 0o700)
	forgetDriveStats()
	s := testServer(t)
	srv := httptest.NewServer(http.HandlerFunc(s.handleDriveDownload))
	defer srv.Close()
	do := func(method, name string, h ...string) (*http.Response, []byte) {
		r, _ := http.NewRequest(method, srv.URL+"/?path="+name, nil)
		for i := 0; i < len(h); i += 2 {
			r.Header.Set(h[i], h[i+1])
		}
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("%s %v: %v", name, h, err)
		}
		return resp, b
	}
	head, _ := do("HEAD", "f.bin")
	tag := head.Header.Get("Etag")
	if head.ContentLength != 300_000 || head.Header.Get("Accept-Ranges") != "bytes" || tag == "" {
		t.Fatalf("head: %v", head.Header)
	}
	for _, c := range []struct {
		rng, cond string
		code      int
		want      []byte
	}{
		{"", "", 200, data},
		{"bytes=0-", "", 206, data},
		{"bytes=0-99", "", 206, data[:100]},
		{"bytes=1000-200999", tag, 206, data[1000:201000]},
		{"bytes=299990-", "", 206, data[299990:]},
		{"bytes=-10", "", 206, data[299990:]},
		{"bytes=299990-999999", "", 206, data[299990:]},
		{"bytes=10-20", `"other"`, 200, data},
		{"bytes=0-1,5-6", "", 200, data},
		{"bytes=300000-", "", 416, nil},
	} {
		h := []string{}
		if c.rng != "" {
			h = append(h, "Range", c.rng)
		}
		if c.cond != "" {
			h = append(h, "If-Range", c.cond)
		}
		resp, b := do("GET", "f.bin", h...)
		if resp.StatusCode != c.code || c.want != nil && !bytes.Equal(b, c.want) {
			t.Errorf("%s if %s: %d, %d bytes", c.rng, c.cond, resp.StatusCode, len(b))
		}
	}
	if resp, b := do("GET", "empty"); resp.StatusCode != 200 || len(b) != 0 {
		t.Errorf("empty file: %d %q", resp.StatusCode, b)
	}
	for _, bad := range []string{"dir", "nope"} {
		if resp, _ := do("GET", bad); resp.StatusCode != 502 || resp.Header.Get("Content-Disposition") != "" {
			t.Errorf("%s: %d %v", bad, resp.StatusCode, resp.Header)
		}
	}
	if len(ranges.by) != 0 || ranges.total != 0 {
		t.Errorf("slots not released: %+v", ranges.by)
	}
}

func TestRangeSlots(t *testing.T) {
	l := rangeSlots{by: map[string]int{}}
	for i := range maxRangesPerClient {
		if !l.take("a") {
			t.Fatalf("refused at %d", i)
		}
	}
	if l.take("a") || !l.take("b") {
		t.Error("the limit must hold per client")
	}
	l.release("a")
	if !l.take("a") {
		t.Error("a released slot is not reused")
	}
}

func TestChunkedUpload(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GB_FAKE_RCLONE", dir)
	t.Setenv("GB_RCLONE", os.Args[0])
	t.Setenv("GB_DEV_REMOTE", "x:")
	s := testServer(t)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /init", s.handleDriveUploadInit)
	mux.HandleFunc("POST /{id}/chunk", s.handleDriveUploadChunk)
	mux.HandleFunc("POST /{id}/finish", s.handleDriveUploadFinish)
	mux.HandleFunc("DELETE /{id}", s.handleDriveUploadAbort)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	start := func() string {
		code, b := post(t, srv.URL+"/init", "", `{"name":"f"}`)
		var v struct{ ID string }
		if json.Unmarshal([]byte(b), &v); code != 200 || v.ID == "" {
			t.Fatalf("init: %d %s", code, b)
		}
		return srv.URL + "/" + v.ID
	}
	stored := filepath.Join(dir, "stored")

	u := start()
	steps := []struct {
		off  int
		body string
	}{{6, "ghi"}, {3, "def"}, {6, "ghi"}, {0, "abc"}, {0, "abc"}, {9, "j"}}
	for i, c := range steps {
		if code, b := post(t, fmt.Sprintf("%s/chunk?offset=%d", u, c.off), "", c.body); code != 200 {
			t.Fatalf("chunk %d: %d %s", i, code, b)
		}
		if i == 1 {
			if code, _ := post(t, u+"/finish?size=10", "", ""); code != 409 {
				t.Errorf("finished with a gap: %d", code)
			}
			// this chunk breaks off halfway and must leave no trace
			r, _ := http.NewRequest("POST", u+"/chunk?offset=0", io.MultiReader(strings.NewReader("a"), brokenReader{}))
			r.ContentLength = 3
			http.DefaultClient.Do(r)
		}
	}
	for range 2 { // the second time as if the first answer got lost
		if code, b := post(t, u+"/finish?size=10", "", ""); code != 200 {
			t.Errorf("finish: %d %s", code, b)
		}
	}
	if b, _ := os.ReadFile(stored); string(b) != "abcdefghij" {
		t.Errorf("stored %q", b)
	}

	os.Remove(stored)
	u = start()
	post(t, u+"/chunk?offset=0", "", "partial")
	r, _ := http.NewRequest("DELETE", u, nil)
	http.DefaultClient.Do(r)
	time.Sleep(500 * time.Millisecond)
	if _, err := os.Stat(stored); err == nil {
		t.Error("a cancelled upload was stored")
	}
	if code, _ := post(t, u+"/chunk?offset=7", "", "x"); code != 404 {
		t.Errorf("chunk after cancel: %d", code)
	}
	if n := s.upd.uploads; n != 0 {
		t.Errorf("%d uploads still counted", n)
	}
}
