package main

// Downloads that can be resumed and split over several connections (HTTP Range).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"gbackup/internal/proto"
)

type driveStat struct {
	ID      string
	Size    int64
	ModTime time.Time
	IsDir   bool
	at      time.Time
}

func (d driveStat) etag() string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", d.ID, d.Size, d.ModTime.UnixNano())))
	return `"` + hex.EncodeToString(sum[:12]) + `"`
}

// A split download asks for the same file many times within seconds.
const statTTL = 15 * time.Second

var (
	statMu    sync.Mutex
	statCache = map[string]driveStat{}
)

func statDriveFile(ctx context.Context, dc *proto.DriveConf, rel string) (driveStat, error) {
	file := proto.JoinRemote(dc.Remote, rel)
	statMu.Lock()
	d, ok := statCache[file]
	statMu.Unlock()
	if ok && time.Since(d.at) < statTTL {
		return d, nil
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	out, err := rcloneRun(ctx, dc, "lsjson", file, "--stat", "--no-mimetype")
	if err != nil {
		return d, err
	}
	d = driveStat{Size: -1}
	if err := json.Unmarshal(out, &d); err != nil {
		return d, err
	}
	if d.IsDir || d.Size < 0 && d.ModTime.IsZero() {
		return d, errors.New("文件不存在")
	}
	d.at = start
	statMu.Lock()
	for k, v := range statCache {
		if time.Since(v.at) >= statTTL {
			delete(statCache, k)
		}
	}
	statCache[file] = d
	statMu.Unlock()
	return d, nil
}

func forgetDriveStats() {
	statMu.Lock()
	clear(statCache)
	statMu.Unlock()
}

// Every range runs its own rclone, so download managers don't get as many as they ask for.
const (
	maxRangesPerClient = 8
	maxRanges          = 24
	rangeWait          = 20 * time.Second
)

type rangeSlots struct {
	mu    sync.Mutex
	total int
	by    map[string]int
}

var ranges = rangeSlots{by: map[string]int{}}

func (l *rangeSlots) take(client string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.total >= maxRanges || l.by[client] >= maxRangesPerClient {
		return false
	}
	l.total++
	l.by[client]++
	return true
}

func (l *rangeSlots) release(client string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.total--
	if l.by[client]--; l.by[client] <= 0 {
		delete(l.by, client)
	}
}

func (l *rangeSlots) wait(ctx context.Context, client string) bool {
	for deadline := time.Now().Add(rangeWait); ; {
		if l.take(client) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(200 * time.Millisecond):
		}
	}
}

var singleRange = regexp.MustCompile(`^bytes=(\d*)-(\d*)$`)

// driveReader reads a Drive file from wherever http.ServeContent seeks to.
type driveReader struct {
	ctx       context.Context
	dc        *proto.DriveConf
	file      string
	size, pos int64
	end       int64 // nothing at or after this offset will be asked for

	cmd  *exec.Cmd
	out  io.ReadCloser
	stop context.CancelFunc
	errb strings.Builder
	err  error
}

func (d *driveReader) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		off += d.pos
	case io.SeekEnd:
		off += d.size
	}
	if off < 0 {
		return 0, errors.New("negative offset")
	}
	if off != d.pos {
		d.Close()
	}
	d.pos = off
	return off, nil
}

func (d *driveReader) Read(p []byte) (int, error) {
	if d.pos >= d.end {
		return 0, io.EOF
	}
	if d.cmd == nil {
		ctx, stop := context.WithCancel(d.ctx)
		args := []string{"cat", d.file, "--buffer-size", "4M"}
		if d.pos > 0 {
			args = append(args, "--offset", strconv.FormatInt(d.pos, 10))
		}
		if d.end < d.size {
			args = append(args, "--count", strconv.FormatInt(d.end-d.pos, 10))
		}
		cmd := rcloneCmd(ctx, d.dc, args...)
		cmd.Stderr = &d.errb
		out, err := cmd.StdoutPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err != nil {
			stop()
			d.err = err
			return 0, err
		}
		d.cmd, d.out, d.stop = cmd, out, stop
	}
	n, err := d.out.Read(p[:min(int64(len(p)), d.end-d.pos)])
	d.pos += int64(n)
	if err != nil && d.pos < d.end {
		werr := d.cmd.Wait()
		d.stop()
		d.cmd = nil
		if d.err = werr; d.err == nil {
			d.err = io.ErrUnexpectedEOF // the file got shorter
		}
		return n, d.err
	}
	return n, nil
}

func (d *driveReader) Close() error {
	if d.cmd != nil {
		d.stop()
		d.out.Close()
		d.cmd.Wait()
		d.cmd = nil
	}
	return nil
}

// serveDriveFile answers a download, whole or in ranges. The caller has set Content-Type and
// Content-Disposition.
func (s *Server) serveDriveFile(w http.ResponseWriter, r *http.Request, dc *proto.DriveConf, rel string) {
	fail := func(code int, msg string) {
		for _, h := range []string{"Content-Disposition", "Cache-Control", "Etag", "Set-Cookie", cdnCacheHeader} {
			w.Header().Del(h)
		}
		w.Header().Set("Cache-Control", "no-store")
		writeErr(w, code, msg)
	}
	st, err := statDriveFile(r.Context(), dc, rel)
	if err != nil {
		fail(502, truncTailUTF8(err.Error(), 400))
		return
	}
	if st.Size < 0 { // Google Docs have no size until they are exported
		if r.Method != "HEAD" {
			s.streamFile(w, r, dc, rel)
		}
		return
	}
	w.Header().Set("Etag", st.etag())
	w.Header().Set("Cache-Control", "private, no-transform")
	body := &driveReader{ctx: r.Context(), dc: dc, file: proto.JoinRemote(dc.Remote, rel), size: st.Size, end: st.Size}
	defer body.Close()
	if rng := r.Header.Get("Range"); rng != "" && r.Method == "GET" {
		m := singleRange.FindStringSubmatch(rng)
		if m == nil { // several ranges at once: allowed to answer with the whole file
			r.Header.Del("Range")
		} else if cond := r.Header.Get("If-Range"); cond == "" || cond == st.etag() {
			if last, err := strconv.ParseInt(m[2], 10, 64); err == nil && m[1] != "" && last < st.Size-1 {
				body.end = last + 1
			}
			client := clientIP(r)
			if !ranges.wait(r.Context(), client) {
				w.Header().Set("Retry-After", "5")
				fail(503, "同时下载的连接太多，请稍后再试")
				return
			}
			defer ranges.release(client)
		} else if cond != "" && !strings.HasPrefix(cond, `"`) {
			r.Header.Del("Range") // dates are too coarse to prove that it is still the same file
		}
	}
	http.ServeContent(w, r, "", st.ModTime, body)
	// The length is already announced: cut the connection, so that nobody takes the part for the whole.
	if body.err != nil {
		panic(http.ErrAbortHandler)
	}
}

// firstRequest tells the start of a download from its later pieces, for counting. Split downloads
// ask for a single byte first, to learn the size.
func firstRequest(r *http.Request) bool {
	rng := r.Header.Get("Range")
	return r.Method == "GET" && (rng == "" || strings.HasPrefix(rng, "bytes=0-") && rng != "bytes=0-0")
}
