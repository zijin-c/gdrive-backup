package main

// Small pictures for the file browser. Showing the originals means that opening a folder of photos
// downloads all of them, each through an rclone of its own.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"

	"gbackup/internal/proto"
)

const (
	thumbSide     = 240
	thumbHead     = 128 << 10 // cameras put a small picture into the first 64 KB
	thumbMaxFile  = 30 << 20
	thumbAsIs     = 1 << 20 // formats we can't shrink are shown as they are up to this size
	thumbCacheMax = 200 << 20
)

var (
	thumbFetch  = make(chan struct{}, 3)
	thumbDecode sync.Mutex // decoded photos take up to 100 MB
	thumbSaved  int
	errNoThumb  = errors.New("no thumbnail for this file")
)

func (s *Server) thumbDir() string { return filepath.Join(s.dataDir, "cache", "thumbs") }

// handleDriveThumb: "v" is the file's modification time, so a changed file has another address and
// answers can be cached for good.
func (s *Server) handleDriveThumb(w http.ResponseWriter, r *http.Request) {
	p, err := cleanDrivePath(r.URL.Query().Get("path"))
	if err != nil || p == "" {
		writeErr(w, 400, "非法路径")
		return
	}
	ct := imageContentType(path.Base(p))
	if ct == "" {
		writeErr(w, 400, "不支持预览此文件类型")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	send := func(b []byte) {
		if len(b) == 0 { // remembered: there is none
			w.Header().Set("Cache-Control", "private, max-age=86400")
			writeErr(w, 415, errNoThumb.Error())
			return
		}
		if t := http.DetectContentType(b); strings.HasPrefix(t, "image/") {
			ct = t
		}
		setImageHeaders(w, ct)
		w.Header().Set("Cache-Control", "private, max-age=2592000, immutable")
		w.Write(b)
	}
	sum := sha256.Sum256([]byte(dc.Remote + "\n" + p + "\n" + r.URL.Query().Get("v")))
	file := filepath.Join(s.thumbDir(), hex.EncodeToString(sum[:16]))
	if b, err := os.ReadFile(file); err == nil {
		send(b)
		return
	}
	select {
	case thumbFetch <- struct{}{}:
		defer func() { <-thumbFetch }()
	case <-r.Context().Done():
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	b, err := makeThumb(ctx, dc, p, ct)
	if err != nil && !errors.Is(err, errNoThumb) {
		writeErr(w, 502, truncTailUTF8(err.Error(), 400)) // may work next time
		return
	}
	s.saveThumb(file, b)
	send(b)
}

func (s *Server) saveThumb(file string, b []byte) {
	dir := filepath.Dir(file)
	os.MkdirAll(dir, 0o700)
	f, err := os.CreateTemp(dir, "tmp-*")
	if err != nil {
		return
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), file)
	}
	if err != nil {
		os.Remove(f.Name())
		return
	}
	thumbDecode.Lock()
	thumbSaved++
	prune := thumbSaved%200 == 1
	thumbDecode.Unlock()
	if prune {
		go pruneThumbs(dir, thumbCacheMax)
	}
}

// pruneThumbs removes the oldest files until the rest fits.
func pruneThumbs(dir string, limit int64) {
	list, _ := os.ReadDir(dir)
	var files []os.FileInfo
	for _, e := range list {
		if fi, err := e.Info(); err == nil {
			files = append(files, fi)
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime().After(files[j].ModTime()) })
	var total int64
	for _, fi := range files {
		total += max(fi.Size(), 4096)
		if total > limit {
			os.Remove(filepath.Join(dir, fi.Name()))
		}
	}
}

// catReader is the output of an rclone process of its own.
type catReader struct {
	io.ReadCloser
	cmd  *exec.Cmd
	stop context.CancelFunc
	errb bytes.Buffer
}

func (c *catReader) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	if err == io.EOF && c.cmd != nil {
		werr := c.cmd.Wait()
		c.cmd = nil
		if werr != nil {
			if msg := strings.TrimSpace(c.errb.String()); msg != "" {
				werr = errors.New(msg)
			}
			return n, werr
		}
	}
	return n, err
}

func (c *catReader) Close() error {
	c.stop()
	if c.cmd != nil {
		c.ReadCloser.Close()
		c.cmd.Wait()
		c.cmd = nil
	}
	return nil
}

func openDriveFile(ctx context.Context, dc *proto.DriveConf, rel string) (io.ReadCloser, error) {
	if b, err := rcd.open(ctx, dc, rel); err == nil {
		return b, nil
	}
	ctx, stop := context.WithCancel(ctx)
	c := &catReader{stop: stop, cmd: rcloneCmd(ctx, dc, "cat", proto.JoinRemote(dc.Remote, rel), "--buffer-size", "1M")}
	c.cmd.Stderr = &c.errb
	out, err := c.cmd.StdoutPipe()
	if err == nil {
		err = c.cmd.Start()
	}
	if err != nil {
		stop()
		return nil, err
	}
	c.ReadCloser = out
	return c, nil
}

func makeThumb(ctx context.Context, dc *proto.DriveConf, rel, contentType string) ([]byte, error) {
	f, err := openDriveFile(ctx, dc, rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head, err := io.ReadAll(io.LimitReader(f, thumbHead))
	if err != nil {
		return nil, err
	}
	turn := 1
	if contentType == "image/jpeg" {
		var small []byte
		if small, turn = exifThumb(head); small != nil {
			if b := cameraThumb(head, small, turn); b != nil {
				return b, nil
			}
		}
	}
	rest, err := io.ReadAll(io.LimitReader(f, thumbMaxFile-int64(len(head))+1))
	if err != nil {
		return nil, err
	}
	data := append(head, rest...)
	if len(data) > thumbMaxFile {
		return nil, errNoThumb
	}
	b, err := shrink(data, turn)
	if err != nil && len(data) <= thumbAsIs && len(data) > 0 {
		return data, nil
	}
	return b, err
}

// cameraThumb uses the picture that the camera has stored, without the black bars some add.
func cameraThumb(head, small []byte, turn int) []byte {
	full, _, err := image.DecodeConfig(bytes.NewReader(head))
	if err != nil || full.Width < 1 || full.Height < 1 {
		return nil
	}
	img, err := jpeg.Decode(bytes.NewReader(small))
	if err != nil {
		return nil
	}
	r := img.Bounds()
	if min(r.Dx(), r.Dy()) < 90 {
		return nil
	}
	if (full.Width > full.Height) != (r.Dx() > r.Dy()) && full.Width != full.Height {
		return nil // edited since, the small one is out of date
	}
	if h := r.Dx() * full.Height / full.Width; h < r.Dy()-2 {
		r = image.Rect(r.Min.X, r.Min.Y+(r.Dy()-h)/2+1, r.Max.X, r.Max.Y-(r.Dy()-h)/2-1)
	} else if w := r.Dy() * full.Width / full.Height; w < r.Dx()-2 {
		r = image.Rect(r.Min.X+(r.Dx()-w)/2+1, r.Min.Y, r.Max.X-(r.Dx()-w)/2-1, r.Max.Y)
	}
	if r.Dx() < 40 || r.Dy() < 40 {
		return nil
	}
	b, err := encodeThumb(img, r, turn)
	if err != nil {
		return nil
	}
	return b
}

func shrink(data []byte, turn int) (out []byte, err error) {
	thumbDecode.Lock()
	defer thumbDecode.Unlock()
	defer func() { // a broken file must not take the panel down
		if e := recover(); e != nil {
			log.Printf("thumbnail: %v", e)
			out, err = nil, errNoThumb
		}
	}()
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 {
		return nil, errNoThumb
	}
	// Plain JPEGs take 1.5 to 3 bytes per pixel, everything else more.
	limit := 24_000_000
	if format == "jpeg" && !progressive(data) {
		limit = 60_000_000
	}
	px := int64(cfg.Width) * int64(cfg.Height)
	if px > int64(limit) {
		return nil, errNoThumb
	}
	if px > 4_000_000 {
		defer debug.FreeOSMemory()
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errNoThumb
	}
	return encodeThumb(img, img.Bounds(), turn)
}

// encodeThumb scales the part r of img, turns it upright and encodes it.
func encodeThumb(img image.Image, r image.Rectangle, turn int) ([]byte, error) {
	w, h := r.Dx(), r.Dy()
	if m := max(w, h); m > thumbSide {
		w, h = max(1, w*thumbSide/m), max(1, h*thumbSide/m)
	}
	tw, th := w, h
	if turn >= 5 {
		tw, th = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, tw, th))
	opaque := true
	for y := 0; y < h; y++ {
		y0, y1 := r.Min.Y+y*r.Dy()/h, r.Min.Y+(y+1)*r.Dy()/h
		for x := 0; x < w; x++ {
			x0, x1 := r.Min.X+x*r.Dx()/w, r.Min.X+(x+1)*r.Dx()/w
			// the average of at most 4×4 points of the area behind this pixel
			var cr, cg, cb, ca, n uint32
			for sy, dy := y0, max(1, (y1-y0+3)/4); sy < max(y1, y0+1); sy += dy {
				for sx, dx := x0, max(1, (x1-x0+3)/4); sx < max(x1, x0+1); sx += dx {
					a, b, c, d := img.At(sx, sy).RGBA()
					cr, cg, cb, ca, n = cr+a, cg+b, cb+c, ca+d, n+1
				}
			}
			px := color.RGBA64{uint16(cr / n), uint16(cg / n), uint16(cb / n), uint16(ca / n)}
			opaque = opaque && px.A == 0xffff
			tx, ty := x, y
			switch turn { // EXIF orientation
			case 2:
				tx = w - 1 - x
			case 3:
				tx, ty = w-1-x, h-1-y
			case 4:
				ty = h - 1 - y
			case 5:
				tx, ty = y, x
			case 6:
				tx, ty = h-1-y, x
			case 7:
				tx, ty = h-1-y, w-1-x
			case 8:
				tx, ty = y, w-1-x
			}
			dst.Set(tx, ty, px)
		}
	}
	var out bytes.Buffer
	var err error
	if opaque {
		err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 80})
	} else {
		err = png.Encode(&out, dst)
	}
	return out.Bytes(), err
}

// jpegSegments calls f for every marker before the picture data, until it returns false.
func jpegSegments(b []byte, f func(marker byte, body []byte) bool) {
	if len(b) < 4 || b[0] != 0xff || b[1] != 0xd8 {
		return
	}
	for i := 2; i+4 <= len(b) && b[i] == 0xff; {
		m := b[i+1]
		if m == 0xff {
			i++
			continue
		}
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		if m == 0xda || n < 2 || i+2+n > len(b) || !f(m, b[i+4:i+2+n]) {
			return
		}
		i += 2 + n
	}
}

func progressive(b []byte) (yes bool) {
	jpegSegments(b, func(m byte, _ []byte) bool {
		yes = yes || m == 0xc2
		return !yes
	})
	return
}

// exifThumb finds the small picture inside a photo, and how the photo has to be turned.
func exifThumb(b []byte) (small []byte, turn int) {
	turn = 1
	jpegSegments(b, func(m byte, seg []byte) bool {
		if m != 0xe1 || !bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			return true
		}
		t := seg[6:]
		if len(t) < 8 {
			return false
		}
		var o binary.ByteOrder = binary.BigEndian
		if t[0] == 'I' {
			o = binary.LittleEndian
		}
		// dir calls f for each entry of a directory and returns the offset of the next one
		dir := func(off uint32, f func(tag uint16, val []byte)) uint32 {
			if off < 8 || uint64(off)+2 > uint64(len(t)) {
				return 0
			}
			n, at := int(o.Uint16(t[off:])), int(off)+2
			for ; n > 0; n, at = n-1, at+12 {
				if at+12 > len(t) {
					return 0
				}
				f(o.Uint16(t[at:]), t[at+8:at+12])
			}
			if at+4 > len(t) {
				return 0
			}
			return o.Uint32(t[at:])
		}
		next := dir(o.Uint32(t[4:]), func(tag uint16, val []byte) {
			if v := int(o.Uint16(val)); tag == 0x0112 && v >= 1 && v <= 8 {
				turn = v
			}
		})
		var off, size uint32
		dir(next, func(tag uint16, val []byte) {
			switch tag {
			case 0x0201:
				off = o.Uint32(val)
			case 0x0202:
				size = o.Uint32(val)
			}
		})
		if off > 0 && size > 0 && uint64(off)+uint64(size) <= uint64(len(t)) {
			small = t[off : off+size]
		}
		return false
	})
	return
}
