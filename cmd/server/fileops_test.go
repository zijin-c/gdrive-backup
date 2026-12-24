package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

type driveTest struct {
	t   *testing.T
	s   *Server
	dir string
	mux *http.ServeMux
}

func newDriveTest(t *testing.T) *driveTest {
	dir, _ := needRclone(t)
	d := &driveTest{t: t, s: testServer(t), dir: dir, mux: http.NewServeMux()}
	d.mux.HandleFunc("POST /delete", d.s.handleDriveDelete)
	d.mux.HandleFunc("POST /move", d.s.handleDriveMove)
	d.mux.HandleFunc("POST /copy", d.s.handleDriveCopy)
	d.mux.HandleFunc("POST /rename", d.s.handleDriveRename)
	d.mux.HandleFunc("POST /upload", d.s.handleDriveUpload)
	d.mux.HandleFunc("POST /init", d.s.handleDriveUploadInit)
	d.mux.HandleFunc("POST /chunk/{id}", d.s.handleDriveUploadChunk)
	d.mux.HandleFunc("POST /finish/{id}", d.s.handleDriveUploadFinish)
	d.mux.HandleFunc("POST /batch/{id}", d.s.handleDriveBatch)
	d.mux.HandleFunc("GET /batch/{id}", d.s.handleDriveBatchStatus)
	d.mux.HandleFunc("POST /restore/{id}", d.s.handleRestoreTrash)
	d.mux.HandleFunc("DELETE /trash/{id}", d.s.handleDeleteTrash)
	d.mux.HandleFunc("GET /preview", d.s.handleDrivePreview)
	d.mux.HandleFunc("POST /zip", d.s.handleDriveZip)
	d.mux.HandleFunc("GET /zip/{id}", d.s.handleDriveZipDownload)
	return d
}

func (d *driveTest) do(method, url, body string) (int, map[string]any) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	d.mux.ServeHTTP(w, r)
	out := map[string]any{}
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (d *driveTest) want(code int, method, url, body string) map[string]any {
	d.t.Helper()
	got, out := d.do(method, url, body)
	if got != code {
		d.t.Fatalf("%s %s: %d %v", url, body, got, out)
	}
	return out
}

func (d *driveTest) put(files ...string) {
	for i := 0; i < len(files); i += 2 {
		p := filepath.Join(d.dir, filepath.FromSlash(files[i]))
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, []byte(files[i+1]), 0o600)
	}
}

// has compares all files outside the bin with "path=content".
func (d *driveTest) has(want ...string) {
	d.t.Helper()
	got := []string{}
	filepath.Walk(d.dir, func(p string, fi os.FileInfo, err error) error {
		rel, _ := filepath.Rel(d.dir, p)
		if rel = filepath.ToSlash(rel); err == nil && !fi.IsDir() && !strings.HasPrefix(rel, trashFolder) {
			b, _ := os.ReadFile(p)
			got = append(got, rel+"="+string(b))
		}
		return nil
	})
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		d.t.Fatalf("\ngot  %q\nwant %q", got, want)
	}
}

func (d *driveTest) trash(n int) *TrashItem {
	d.t.Helper()
	if len(d.s.st.S.Trash) != n {
		d.t.Fatalf("%d items in the bin, not %d", len(d.s.st.S.Trash), n)
	}
	if n == 0 {
		return nil
	}
	return d.s.st.S.Trash[n-1]
}

func TestTakenNames(t *testing.T) {
	d := newDriveTest(t)
	d.put("a/x.txt", "new", "a/x.txt.sha256", "s-new", "b/x.txt", "old", "b/x.txt.sha256", "s-old")
	move := `{"from":"a/x.txt","to_dir":"b"`
	if out := d.want(409, "POST", "/move", move+`}`); out["conflict"] != true {
		t.Fatal(out)
	}
	d.trash(0)
	d.want(200, "POST", "/copy", move+`,"on_conflict":"keep"}`)
	d.want(200, "POST", "/copy", `{"from":"a/x.txt","to_dir":"a"}`)
	d.want(200, "POST", "/copy", `{"from":"a/x.txt","to_dir":"a"}`)
	d.want(200, "POST", "/move", move+`,"on_conflict":"replace"}`)
	copies := []string{"a/x (副本).txt=new", "a/x (副本) (2).txt=new", "b/x (2).txt=new", "a/x (副本).txt.sha256=s-new", "a/x (副本) (2).txt.sha256=s-new", "b/x (2).txt.sha256=s-new"}
	d.has(append(copies, "b/x.txt=new", "b/x.txt.sha256=s-new")...)

	// The replaced file comes back, and swaps places with the present one.
	it := d.trash(1)
	if !it.Replaced || it.OrigPath != "b/x.txt" || it.Size != 3 {
		t.Fatalf("%+v", it)
	}
	d.want(409, "POST", "/restore/"+it.ID, "")
	d.want(200, "POST", "/restore/"+it.ID, `{"on_conflict":"replace"}`)
	d.has(append(copies, "b/x.txt=old", "b/x.txt.sha256=s-old")...)
	it = d.trash(1)
	d.want(200, "DELETE", "/trash/"+it.ID, "")
	d.trash(0)
	if left, _ := os.ReadDir(filepath.Join(d.dir, trashFolder)); len(left) != 0 {
		t.Error("the bin is not empty")
	}

	// Moving fails: the file that had to make room returns.
	d.put("c/same", "keep me")
	if code, _ := d.do("POST", "/move", `{"from":"fehlt/same","to_dir":"c","on_conflict":"replace"}`); code != 400 {
		t.Error(code)
	}
	d.trash(0)
	if b, _ := os.ReadFile(filepath.Join(d.dir, "c", "same")); string(b) != "keep me" {
		t.Errorf("%q", b)
	}
	// A file can't replace the folder it is in.
	d.put("e/e", "1")
	d.want(400, "POST", "/move", `{"from":"e/e","to_dir":"","on_conflict":"replace"}`)
	d.want(200, "POST", "/move", `{"from":"e/e","to_dir":"","on_conflict":"keep"}`)
}

func TestMergeFolders(t *testing.T) {
	d := newDriveTest(t)
	d.put("照片/1", "new", "照片/sub/2", "two", "to/照片/1", "old", "to/照片/3", "three")
	if out := d.want(409, "POST", "/move", `{"from":"照片","to_dir":"to","dir":true}`); out["merge"] != true {
		t.Fatal(out)
	}
	d.want(200, "POST", "/copy", `{"from":"照片","to_dir":"to","dir":true,"on_conflict":"keep"}`)
	d.want(200, "POST", "/move", `{"from":"照片","to_dir":"to","dir":true,"on_conflict":"replace"}`)
	copied := []string{"to/照片 (2)/1=new", "to/照片 (2)/sub/2=two"}
	d.has(append(copied, "to/照片/1=new", "to/照片/3=three", "to/照片/sub/2=two")...)
	it := d.trash(1)
	if !it.Dir || !it.Replaced || it.OrigPath != "to/照片" || it.Size != 3 {
		t.Fatalf("%+v", it)
	}
	d.want(200, "POST", "/restore/"+it.ID, `{"on_conflict":"replace"}`)
	d.has(append(copied, "to/照片/1=old", "to/照片/3=three", "to/照片/sub/2=two")...)
	d.trash(1)
}

func TestRename(t *testing.T) {
	d := newDriveTest(t)
	d.s.st.S.Agents = []*Agent{{ID: "a1", Name: "web"}}
	job := testJob("j1", "a1", "site", "web/site")
	d.s.st.S.Jobs = []*Job{job}
	d.put("甲/a.txt", "1", "甲/a.txt.sha256", "s", "甲/b.txt", "2", "web/site/x.tar.zst", "3")
	d.want(200, "POST", "/rename", `{"path":"甲/a.txt","name":"c %#.txt"}`)
	d.want(409, "POST", "/rename", `{"path":"甲/b.txt","name":"c %#.txt"}`)
	d.want(200, "POST", "/rename", `{"path":"甲","name":"乙","dir":true}`)
	for _, name := range []string{"", "..", "x/y", `x\\y`, trashFolder} {
		d.want(400, "POST", "/rename", `{"path":"乙","dir":true,"name":"`+name+`"}`)
	}
	d.want(400, "POST", "/rename", `{"path":".trash/x","name":"y"}`)
	d.want(400, "POST", "/rename", `{"path":"web/site","name":"y","dir":true}`)
	d.want(400, "POST", "/rename", `{"path":"web","name":"y","dir":true}`)
	d.has("乙/c %#.txt=1", "乙/c %#.txt.sha256=s", "乙/b.txt=2", "web/site/x.tar.zst=3")
	if _, err := os.Stat(filepath.Join(d.dir, "甲")); err == nil {
		t.Error("the old folder is still there")
	}
}

func TestUploadsKeepReplacedFiles(t *testing.T) {
	d := newDriveTest(t)
	d.put("a.txt", "old", "dir/b.txt", "old b", "dir/in/c.txt", "old c", "big", "old big")
	d.want(200, "POST", "/upload?path=&name=a.txt", "new")
	d.has("a.txt=new", "dir/b.txt=old b", "dir/in/c.txt=old c", "big=old big")
	if it := d.trash(1); it.OrigPath != "a.txt" || !it.Replaced {
		t.Fatalf("%+v", it)
	}
	d.want(400, "POST", "/upload?path=&name=dir", "not over a folder")

	id := d.want(200, "POST", "/init", `{"path":"","name":"big"}`)["id"].(string)
	d.want(200, "POST", "/chunk/"+id+"?offset=0", "new big")
	d.has("a.txt=new", "dir/b.txt=old b", "dir/in/c.txt=old c", "big=old big")
	d.want(200, "POST", "/finish/"+id+"?size=7", "")
	d.has("a.txt=new", "dir/b.txt=old b", "dir/in/c.txt=old c", "big=new big")
	d.trash(2)

	// a batch into the root, which also contains the bin
	body := packBatch([]batchItem{{Path: "a.txt", Size: 5}, {Path: "dir/b.txt", Size: 5}, {Path: "dir/in/c.txt", Size: 5}, {Path: "n.txt", Size: 1}}, "newer"+"new b"+"new c"+"n")
	code, _ := d.do("POST", "/batch/dddddddddddddddd?path=", string(body))
	for end := time.Now().Add(30 * time.Second); code == 202 && time.Now().Before(end); {
		code, _ = d.do("GET", "/batch/dddddddddddddddd", "")
	}
	if code != 200 {
		t.Fatal(code)
	}
	d.has("a.txt=newer", "dir/b.txt=new b", "dir/in/c.txt=new c", "n.txt=n", "big=new big")
	d.trash(4)
	byPath := map[string]*TrashItem{}
	for _, it := range d.s.st.S.Trash[2:] {
		byPath[it.OrigPath] = it
	}
	file, dir := byPath["a.txt"], byPath["dir"]
	if file == nil || dir == nil || file.Dir || !dir.Dir || dir.Size != 10 {
		t.Fatalf("%+v %+v", file, dir)
	}
	// They share a folder in the bin: deleting one must not take the other along.
	d.want(200, "DELETE", "/trash/"+file.ID, "")
	d.want(200, "POST", "/restore/"+dir.ID, `{"on_conflict":"replace"}`)
	d.has("a.txt=newer", "dir/b.txt=old b", "dir/in/c.txt=old c", "n.txt=n", "big=new big")
}

func TestPreviewAndZip(t *testing.T) {
	d := newDriveTest(t)
	d.put("说明.html", "<script>1</script>", "film.mp4", "0123456789", "x.exe", "1", "m/a.txt", "aa", "m/tief/b", strings.Repeat("b", zipSmall+10), "n/a.txt", "other", "m/leer", "")
	os.MkdirAll(filepath.Join(d.dir, "m", "ordner"), 0o700)
	get := func(p, rng string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/preview?path="+url.QueryEscape(p), nil)
		if rng != "" {
			r.Header.Set("Range", rng)
		}
		w := httptest.NewRecorder()
		d.mux.ServeHTTP(w, r)
		return w
	}
	if w := get("说明.html", ""); w.Code != 200 || w.Header().Get("Content-Type") != "text/plain" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("%d %v", w.Code, w.Header())
	}
	if w := get("film.mp4", "bytes=2-4"); w.Code != 206 || w.Body.String() != "234" || w.Header().Get("Content-Type") != "video/mp4" {
		t.Errorf("%d %q %v", w.Code, w.Body, w.Header())
	}
	if w := get("x.exe", ""); w.Code != 400 {
		t.Errorf("exe: %d", w.Code)
	}

	out := d.want(200, "POST", "/zip", `{"items":[{"path":"m","dir":true},{"path":"n/a.txt"},{"path":"m/a.txt"}]}`)
	if out["files"] != 5.0 {
		t.Error(out)
	}
	w := httptest.NewRecorder()
	d.mux.ServeHTTP(w, httptest.NewRequest("GET", "/zip/"+out["id"].(string), nil))
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r) // also checks the checksum
		if err != nil {
			t.Errorf("%s: %v", f.Name, err)
		}
		got[f.Name] = len(b)
	}
	for name, n := range map[string]int{"m/a.txt": 2, "m/tief/b": zipSmall + 10, "m/leer": 0, "m/ordner/": 0, "a.txt": 5, "a (2).txt": 2} {
		if size, ok := got[name]; !ok || size != n {
			t.Errorf("%s: %v in %v", name, size, got)
		}
	}
	if out = d.want(200, "POST", "/zip", `{"items":[{"path":"m","dir":true}]}`); out["name"] != "m.zip" {
		t.Error(out)
	}
	os.Remove(filepath.Join(d.dir, "m", "a.txt"))
	func() {
		defer func() {
			if recover() == nil {
				t.Error("an incomplete archive looks complete")
			}
		}()
		d.mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/zip/"+out["id"].(string), nil))
	}()
	d.want(404, "GET", "/zip/none", "")
}
