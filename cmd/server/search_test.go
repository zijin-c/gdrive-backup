package main

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDriveSearch(t *testing.T) {
	if _, err := exec.LookPath(env("GB_RCLONE", "rclone")); err != nil {
		t.Skip("rclone not installed")
	}
	drive := t.TempDir()
	t.Setenv("GB_DEV_REMOTE", filepath.ToSlash(drive))
	for _, f := range []string{"论文/2024/初稿.docx", "论文/2024/数据 Final.xlsx", "论文/参考.PDF", "论文.txt", "空/", trashFolder + "/论文旧.txt"} {
		p := filepath.Join(drive, filepath.FromSlash(f))
		if strings.HasSuffix(f, "/") {
			os.MkdirAll(p, 0o700)
			continue
		}
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, []byte("12345"), 0o600)
	}
	s := testServer(t)
	invalidateStorage()
	defer invalidateStorage()
	find := func(q, more string) (paths []string, stale bool) {
		t.Helper()
		w := httptest.NewRecorder()
		s.handleDriveSearch(w, httptest.NewRequest("GET", "/?q="+url.QueryEscape(q)+more, nil))
		var r struct {
			Entries []driveEntry
			Total   int
			Stale   bool
		}
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil || w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		if r.Total != len(r.Entries) {
			t.Errorf("total %d, %d entries", r.Total, len(r.Entries))
		}
		for _, e := range r.Entries {
			paths = append(paths, e.Path)
			if e.Path == "论文" && (!e.Dir || e.Size != 15) {
				t.Errorf("folder: %+v", e)
			}
		}
		return paths, r.Stale
	}
	for q, want := range map[string]string{
		"论文":            "论文|论文.txt", // not the files inside, nor the trash
		"论文 docx":       "论文/2024/初稿.docx",
		"FINAL":         "论文/2024/数据 Final.xlsx",
		"pdf":           "论文/参考.PDF",
		"空":             "空",
		"2024 论文 final": "论文/2024/数据 Final.xlsx",
		"没有这个":          "",
		"  ":            "",
	} {
		if got, _ := find(q, ""); strings.Join(got, "|") != want {
			t.Errorf("%q: %q", q, got)
		}
	}

	// A file added elsewhere appears once the listing is renewed.
	os.WriteFile(filepath.Join(drive, "新来的.txt"), nil, 0o600)
	storageMu.Lock()
	old := *storageCache
	old.Updated = time.Now().Add(-time.Hour)
	storageCache = &old
	storageMu.Unlock()
	if got, stale := find("新来的", ""); len(got) != 0 || !stale {
		t.Errorf("old listing: %q %v", got, stale)
	}
	if got, stale := find("新来的", "&fresh=1"); len(got) != 1 || stale {
		t.Errorf("new listing: %q %v", got, stale)
	}
	if info := s.storage(time.Now()); info.Files != 5 {
		t.Errorf("%d files counted", info.Files)
	}
}
