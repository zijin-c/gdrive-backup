package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"gbackup/internal/proto"
)

func needRclone(t *testing.T) (dir string, dc *proto.DriveConf) {
	t.Helper()
	if _, err := exec.LookPath(env("GB_RCLONE", "rclone")); err != nil {
		t.Skip("rclone not installed")
	}
	dir = t.TempDir()
	t.Setenv("GB_DEV_REMOTE", filepath.ToSlash(dir))
	t.Cleanup(rcd.stop)
	rcd.mu.Lock()
	rcd.pause = time.Time{}
	rcd.mu.Unlock()
	return dir, &proto.DriveConf{Remote: filepath.ToSlash(dir)}
}

func TestResidentRclone(t *testing.T) {
	dir, dc := needRclone(t)
	ctx := context.Background()
	write := func(name, text string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, []byte(text), 0o600)
	}
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name)))
		return err == nil
	}
	at := func(p string) string { return proto.JoinRemote(dc.Remote, p) }
	resident := func(args ...string) []byte {
		t.Helper()
		out, err, ok := tryRc(ctx, dc, args)
		if err != nil || !ok {
			t.Fatalf("%v: %v %v", args, err, ok)
		}
		return out
	}
	write("甲 #1/a b%.txt", "123")
	write("甲 #1/子/c.txt", "4")
	write("x.tar", "55")

	// The same listings as from an rclone of its own.
	for _, args := range [][]string{
		{"lsjson", dc.Remote}, {"lsjson", "--files-only", at("甲 #1")}, {"lsjson", "-R", "--no-mimetype", dc.Remote},
		{"lsjson", at("甲 #1/a b%.txt"), "--stat", "--no-mimetype"},
	} {
		var a, b any
		json.Unmarshal(resident(args...), &a)
		out, err := rcloneCmd(ctx, dc, args...).Output()
		if err != nil {
			t.Fatal(err)
		}
		json.Unmarshal(out, &b)
		clean := func(v any) string { // "Path" is only the same for listings of the root
			list, ok := v.([]any)
			if !ok {
				list = []any{v}
			}
			byName := map[string]any{}
			for _, e := range list {
				m := e.(map[string]any)
				byName[m["Path"].(string)[strings.LastIndex(m["Path"].(string), "#1/")+1:]] = m
				if args[len(args)-1] != dc.Remote {
					delete(m, "Path")
				}
				if m["IsDir"] == true {
					delete(m, "ModTime") // Windows updates these late
				}
			}
			var names []any
			for _, m := range byName {
				j, _ := json.Marshal(m)
				names = append(names, string(j))
			}
			sort.Slice(names, func(i, j int) bool { return names[i].(string) < names[j].(string) })
			j, _ := json.Marshal(names)
			return string(j)
		}
		ja, jb := clean(a), clean(b)
		if ja != jb || len(ja) < 20 {
			t.Errorf("%v:\n%s\n%s", args, ja, jb)
		}
	}
	resident("about", "--json", dc.Remote)
	resident("mkdir", at("新 目录"))
	resident("moveto", at("x.tar"), at("新 目录/y.tar"))
	resident("copyto", at("新 目录/y.tar"), at("z.tar"))
	resident("deletefile", at("z.tar"))
	resident("purge", at("甲 #1"))
	if !exists("新 目录/y.tar") || exists("x.tar") || exists("z.tar") || exists("甲 #1") {
		t.Error("files are not where they should be")
	}

	// Errors are those of rclone itself, and commands it doesn't know run on their own.
	if _, err := rcloneRun(ctx, dc, "lsjson", at("fehlt")); err == nil || !strings.Contains(err.Error(), "directory not found") {
		t.Errorf("missing folder: %v", err)
	}
	if _, err, ok := tryRc(ctx, dc, []string{"moveto", at("q.sha256"), at("r.sha256")}); err == nil || !ok {
		t.Errorf("missing checksum: %v %v", err, ok)
	}
	if _, _, ok := tryRc(ctx, dc, []string{"move", at("a"), at("b")}); ok {
		t.Error("move was taken")
	}
	if _, _, ok := tryRc(ctx, dc, []string{"purge", "/somewhere/else"}); ok {
		t.Error("a path outside the drive was taken")
	}

	// It needs the password, and comes back after a crash.
	resp, err := http.Post(rcd.base+"/operations/list", "application/json", strings.NewReader(`{"fs":"/","remote":""}`))
	if err != nil || resp.StatusCode != 401 {
		t.Errorf("without password: %v %v", resp, err)
	}
	old := rcd.cmd
	old.Process.Kill()
	<-rcd.exited
	if out, err := rcloneRun(ctx, dc, "lsjson", dc.Remote); err != nil || !strings.Contains(string(out), "新 目录") {
		t.Errorf("after a crash: %s %v", out, err)
	}
	if rcd.cmd == nil || rcd.cmd == old {
		t.Error("not restarted")
	}
	// Other credentials get another process.
	old = rcd.cmd
	if _, err := rcloneRun(ctx, &proto.DriveConf{Remote: dc.Remote, Env: map[string]string{"A": "b"}}, "lsjson", dc.Remote); err != nil || rcd.cmd == old {
		t.Errorf("new credentials: %v", err)
	}
	// Without it everything still works.
	rcd.stop()
	if out, err := rcloneRun(ctx, dc, "lsjson", dc.Remote); err != nil || !strings.Contains(string(out), "新 目录") || rcd.cmd != nil {
		t.Errorf("on its own: %s %v", out, err)
	}
}

func jpegOf(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{0, 0, 255, 255}
			if x < w/2 { // left half red
				c = color.RGBA{255, 0, 0, 255}
			}
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	jpeg.Encode(&b, img, nil)
	return b.Bytes()
}

// withExif puts a small picture and an orientation into a JPEG, like a camera does.
func withExif(photo, small []byte, turn uint16) []byte {
	var t bytes.Buffer
	le := binary.LittleEndian
	t.WriteString("II*\x00")
	binary.Write(&t, le, uint32(8))
	binary.Write(&t, le, uint16(1))
	binary.Write(&t, le, []uint16{0x0112, 3, 1, 0, turn, 0})
	binary.Write(&t, le, uint32(26))
	binary.Write(&t, le, uint16(2))
	binary.Write(&t, le, []uint16{0x0201, 4, 1, 0, 56, 0})
	binary.Write(&t, le, []uint16{0x0202, 4, 1, 0, uint16(len(small)), 0})
	binary.Write(&t, le, uint32(0))
	t.Write(small)
	seg := append([]byte("Exif\x00\x00"), t.Bytes()...)
	out := []byte{0xff, 0xd8, 0xff, 0xe1, byte((len(seg) + 2) >> 8), byte(len(seg) + 2)}
	return append(append(out, seg...), photo[2:]...)
}

func TestThumbnails(t *testing.T) {
	dir, _ := needRclone(t)
	s := testServer(t)
	s.dataDir = t.TempDir()
	put := func(name string, b []byte) { os.WriteFile(filepath.Join(dir, name), b, 0o600) }
	get := func(name, v string) (*httptest.ResponseRecorder, image.Image) {
		w := httptest.NewRecorder()
		s.handleDriveThumb(w, httptest.NewRequest("GET", "/?v="+v+"&path="+url.QueryEscape(name), nil))
		img, _, _ := image.Decode(bytes.NewReader(w.Body.Bytes()))
		return w, img
	}
	isRed := func(img image.Image, x, y int) bool {
		r, _, b, _ := img.At(x, y).RGBA()
		return r > 0xc000 && b < 0x4000
	}

	put("大 图.jpg", jpegOf(2000, 1000))
	w, img := get("大 图.jpg", "1")
	if img == nil || img.Bounds().Dx() != 240 || img.Bounds().Dy() != 120 || w.Body.Len() > 20_000 || !isRed(img, 20, 60) || isRed(img, 220, 60) {
		t.Fatalf("shrunk: %d %v", w.Code, img)
	}
	// Turned to the right: what was on the left is now on top.
	put("turned.jpg", withExif(jpegOf(2000, 1000), nil, 6))
	if _, img = get("turned.jpg", "1"); img == nil || img.Bounds().Dx() != 120 || !isRed(img, 60, 20) || isRed(img, 60, 220) {
		t.Fatalf("turned: %v", img)
	}
	// The camera's picture is enough: the rest of this file is broken. Black bars are cut off.
	broken := withExif(jpegOf(2000, 1000), jpegOf(160, 120), 1)
	put("camera.jpg", broken[:len(broken)-3000])
	if _, img = get("camera.jpg", "1"); img == nil || img.Bounds().Dx() != 160 || img.Bounds().Dy() > 82 {
		t.Fatalf("camera: %v", img)
	}

	see := image.NewNRGBA(image.Rect(0, 0, 500, 500))
	see.Set(1, 1, color.NRGBA{255, 0, 0, 128})
	var pb bytes.Buffer
	png.Encode(&pb, see)
	put("durch.png", pb.Bytes())
	if w, img = get("durch.png", "1"); img == nil || w.Header().Get("Content-Type") != "image/png" {
		t.Errorf("transparent: %v", w.Header())
	}
	put("zeichnung.svg", []byte("<svg xmlns='http://www.w3.org/2000/svg'/>"))
	if w, _ = get("zeichnung.svg", "1"); w.Code != 200 || w.Header().Get("Content-Type") != "image/svg+xml" || w.Header().Get("Content-Security-Policy") == "" {
		t.Errorf("svg: %d %v", w.Code, w.Header())
	}
	// A tiny file that claims to be enormous
	bomb := append([]byte{}, pb.Bytes()...)
	binary.BigEndian.PutUint32(bomb[16:], 60000)
	binary.BigEndian.PutUint32(bomb[20:], 60000)
	if _, err := shrink(bomb, 1); err == nil {
		t.Error("bomb was decoded")
	}
	put("kaputt.jpg", bytes.Repeat([]byte("x"), thumbAsIs+1))
	if w, _ = get("kaputt.jpg", "1"); w.Code != 415 {
		t.Errorf("broken: %d", w.Code)
	}

	// Kept on disk, but not beyond a change of the file.
	os.Remove(filepath.Join(dir, "大 图.jpg"))
	if w, img = get("大 图.jpg", "1"); w.Code != 200 || img == nil {
		t.Errorf("cached: %d", w.Code)
	}
	if w, _ = get("大 图.jpg", "2"); w.Code != 502 || w.Header().Get("Cache-Control") != "" {
		t.Errorf("gone: %d %v", w.Code, w.Header())
	}
	pruneThumbs(s.thumbDir(), 3*4096)
	if left, _ := os.ReadDir(s.thumbDir()); len(left) > 3 || len(left) == 0 {
		t.Errorf("%d files left", len(left))
	}
	for i := range broken[:3000] { // no input may crash it
		exifThumb(broken[:i])
	}
}

func TestWebUI(t *testing.T) {
	h := webUI()
	get := func(path, enc string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Accept-Encoding", enc)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	page := get("/", "").Body.String()
	_, rest, ok := strings.Cut(page, `src="app.js?v=`)
	if !ok || !strings.Contains(page, `href="app.css?v=`) {
		t.Fatal(page)
	}
	v, _, _ := strings.Cut(rest, `"`)
	w := get("/app.js?v="+v, "gzip")
	if !strings.Contains(w.Header().Get("Cache-Control"), "immutable") || w.Header().Get("Content-Encoding") != "gzip" || w.Body.Len() > 100_000 {
		t.Errorf("%v, %d bytes", w.Header(), w.Body.Len())
	}
	if w = get("/app.js?v=another", ""); w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Encoding") != "" || w.Body.Len() < 200_000 {
		t.Errorf("another version: %v", w.Header())
	}
}

func TestKnownFolder(t *testing.T) {
	dir, _ := needRclone(t)
	os.MkdirAll(filepath.Join(dir, "甲", "乙"), 0o700)
	os.WriteFile(filepath.Join(dir, "甲", "乙", "f.txt"), []byte("123"), 0o600)
	os.WriteFile(filepath.Join(dir, "甲", "g.txt"), []byte("1"), 0o600)
	s := testServer(t)
	dropStorage()
	defer dropStorage()
	list := func(q string) string {
		w := httptest.NewRecorder()
		s.handleDriveList(w, httptest.NewRequest("GET", "/?path="+url.QueryEscape("甲")+q, nil))
		return w.Body.String()
	}
	if got := list("&quick=1"); !strings.Contains(got, "unknown") {
		t.Errorf("before a scan: %s", got)
	}
	s.storage(time.Now())
	times := regexp.MustCompile(`"mtime":"[^"]*"`)
	if quick, full := times.ReplaceAllString(list("&quick=1"), ""), times.ReplaceAllString(list(""), ""); quick != full || !strings.Contains(full, "g.txt") || strings.Contains(full, "f.txt") {
		t.Errorf("\n%s\n%s", quick, full)
	}
	forgetEntry("甲/乙")
	if got := list("&quick=1"); strings.Contains(got, "乙") || !strings.Contains(got, "g.txt") {
		t.Errorf("after a deletion: %s", got)
	}
	// A change makes the next caller wait for a new scan; everyone else shares it.
	before := s.storage(usableSince(time.Minute))
	invalidateStorage()
	after := s.storage(usableSince(time.Minute))
	if after == before || s.storage(usableSince(time.Minute)) != after {
		t.Error("scan not renewed or not shared")
	}
}
