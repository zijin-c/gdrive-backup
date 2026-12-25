package main

// The web interface. Its files carry a hash of their content in the address, so browsers and
// Cloudflare may keep them until an update brings other ones.

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"os"
	"strings"
)

type asset struct {
	name, contentType, hash string
	plain, gz               []byte
}

func loadAsset(files fs.FS, name, contentType string) (*asset, error) {
	b, err := fs.ReadFile(files, name)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	a := &asset{name: name, contentType: contentType, hash: hex.EncodeToString(sum[:6]), plain: b}
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	zw.Write(b)
	zw.Close()
	a.gz = buf.Bytes()
	return a, nil
}

func (a *asset) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", a.contentType)
	h.Set("Vary", "Accept-Encoding")
	h.Set("X-Content-Type-Options", "nosniff")
	// While panels are being updated, a page from one may ask another that still has the old file.
	// That answer must not be remembered under the new address.
	if r.URL.Query().Get("v") == a.hash {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-store")
	}
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		w.Write(a.gz)
		return
	}
	w.Write(a.plain)
}

func webUI() http.Handler {
	files, _ := fs.Sub(webFS, "web")
	dev := os.Getenv("GB_WEB_DIR") // serve the interface from disk, no rebuild needed
	if dev != "" {
		files = os.DirFS(dev)
	}
	load := func() (page []byte, assets map[string]*asset, err error) {
		if page, err = fs.ReadFile(files, "index.html"); err != nil {
			return
		}
		assets = map[string]*asset{}
		for name, ct := range map[string]string{"app.css": "text/css; charset=utf-8", "app.js": "text/javascript; charset=utf-8", "dl.js": "text/javascript; charset=utf-8"} {
			a, err := loadAsset(files, name, ct)
			if err != nil {
				return nil, nil, err
			}
			assets["/"+name] = a
			page = bytes.ReplaceAll(page, []byte(`"`+name+`"`), []byte(`"`+name+`?v=`+a.hash+`"`))
		}
		return
	}
	page, assets, err := load()
	other := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, assets, err := page, assets, err
		if dev != "" {
			page, assets, err = load()
		}
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if a := assets[r.URL.Path]; a != nil {
			a.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(page)
			return
		}
		other.ServeHTTP(w, r)
	})
}
