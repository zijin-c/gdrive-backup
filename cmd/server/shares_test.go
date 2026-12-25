package main

import (
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The share page unlocks its button when the cookie arrives, so a failed download must not send one.
func TestShareDownloadCookie(t *testing.T) {
	d := newDriveTest(t)
	d.mux.HandleFunc("GET /s/{id}/download", d.s.handleShareDownload)
	d.put("f.txt", "hello")
	d.s.st.S.Shares = []*Share{{ID: "s1", Path: "f.txt", Name: "f.txt"}, {ID: "s2", Path: "gone", Name: "gone"}}
	get := func(url string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		d.mux.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
		return w
	}
	if w := get("/s/s1/download?t=abcdef12"); w.Code != 200 || w.Body.String() != "hello" ||
		!strings.HasPrefix(w.Header().Get("Set-Cookie"), "gb_dl_abcdef12=1; Path=/s/s1;") {
		t.Errorf("%d %q %v", w.Code, w.Body, w.Header())
	}
	if w := get("/s/s2/download?t=abcdef12"); w.Code == 200 || w.Header().Get("Set-Cookie") != "" {
		t.Errorf("missing file: %d %v", w.Code, w.Header())
	}
	for _, u := range []string{"/s/s1/download", "/s/s1/download?t=a%3Bb%3Dccccccc"} {
		if w := get(u); w.Code != 200 || w.Header().Get("Set-Cookie") != "" {
			t.Errorf("%s: %d %v", u, w.Code, w.Header())
		}
	}
}

// What Cloudflare may keep: only files that anyone with the link can have, and not for long.
func TestShareCache(t *testing.T) {
	d := newDriveTest(t)
	d.mux.HandleFunc("GET /s/{id}/download", d.s.handleShareDownload)
	d.mux.HandleFunc("GET /s/{id}/start", d.s.handleShareStart)
	d.mux.HandleFunc("GET /s/{id}/file", d.s.handleShareFile)
	d.put("f.txt", "hello")
	soon := time.Now().Add(10 * time.Minute)
	open := &Share{ID: "open", Path: "f.txt", Name: "f.txt"}
	d.s.st.S.Shares = []*Share{open,
		{ID: "code", Path: "f.txt", Name: "f.txt", Code: "1234"},
		{ID: "soon", Path: "f.txt", Name: "f.txt", ExpiresAt: soon},
		{ID: "over", Path: "f.txt", Name: "f.txt", ExpiresAt: time.Now().Add(-time.Hour)},
		{ID: "gone", Path: "gone", Name: "gone"}}
	get := func(url, rng string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", url, nil)
		if rng != "" {
			r.Header.Set("Range", rng)
		}
		d.mux.ServeHTTP(w, r)
		return w
	}
	w := get("/s/open/start?t=abcdef12", "")
	file := w.Header().Get("Location")
	if w.Code != 302 || !strings.HasPrefix(file, "/s/open/file?v=") || w.Header().Get("Set-Cookie") == "" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	w = get(file, "")
	if w.Code != 200 || w.Body.String() != "hello" || w.Header().Get(cdnCacheHeader) != "public, max-age=3600" || w.Header().Get("Set-Cookie") != "" ||
		!strings.HasPrefix(w.Header().Get("Cache-Control"), "private") {
		t.Errorf("%d %v", w.Code, w.Header())
	}
	if open.Downloads != 1 {
		t.Errorf("%d downloads counted", open.Downloads)
	}
	version := strings.TrimPrefix(file, "/s/open")
	if age, _ := strconv.Atoi(strings.TrimPrefix(get("/s/soon"+version, "").Header().Get(cdnCacheHeader), "public, max-age=")); age < 500 || age > 600 {
		t.Errorf("kept for %d seconds after the share has ended", age)
	}
	for url, code := range map[string]int{"/s/open/file?v=old": 200, "/s/code" + version: 404, "/s/code/start": 404, "/s/over" + version: 410,
		"/s/over/start": 410, "/s/gone/file": 502, "/s/gone/start": 502, "/s/none/file": 404, "/s/code/download?code=1234": 200} {
		if w := get(url, ""); w.Code != code || w.Header().Get(cdnCacheHeader) != "" || code != 200 && w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %v", url, w.Code, w.Header())
		}
	}
	if big := int64(cdnMaxSize + 1); shareCacheable(open, big) || shareCacheable(open, 0) {
		t.Error("a file that is too large or of unknown size counts as cacheable")
	}

	// a split download asks for one byte and then for the pieces
	code := d.s.st.S.Shares[1]
	code.Downloads = 0
	for _, rng := range []string{"bytes=0-0", "bytes=0-2", "bytes=3-4"} {
		if w := get("/s/code/download?code=1234", rng); w.Code != 206 {
			t.Errorf("%s: %d", rng, w.Code)
		}
	}
	if code.Downloads != 1 {
		t.Errorf("a split download counts %d times", code.Downloads)
	}
}
