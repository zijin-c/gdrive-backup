package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gbackup/internal/proto"
)

const (
	uploadChunkSize = 16 * 1024 * 1024 // small enough to repeat on a bad line, and below Cloudflare's 100 MB limit
	uploadMaxChunk  = 64 * 1024 * 1024
	uploadBacklog   = 4  // chunks received but not yet passed on before the browser has to wait
	uploadMaxParts  = 16 // chunks kept while an earlier one is missing
	uploadIdle      = 15 * time.Minute
	uploadPart      = "gbackup-part-*"
)

type uploadChunk struct {
	file string
	size int64
}

// uploadSession is one large file. Its chunks may arrive in any order and more than once; each is
// kept in a temporary file until it is complete, then they are fed to rclone in order.
type uploadSession struct {
	id      string
	relPath string
	pw      *io.PipeWriter
	cancel  context.CancelFunc
	exited  chan struct{} // rclone has ended, exitErr is set

	mu       sync.Mutex
	cond     *sync.Cond
	parts    map[int64]uploadChunk
	received int64 // everything before this offset has arrived
	written  int64 // and this much of it went to rclone
	finished bool  // the browser has sent everything
	closed   bool
	exitErr  error
	lastAct  time.Time
}

var (
	uploadsMu sync.Mutex
	uploads   = map[string]*uploadSession{}
)

func findUpload(id string) *uploadSession {
	uploadsMu.Lock()
	defer uploadsMu.Unlock()
	return uploads[id]
}

// removeUploadParts clears what an earlier process left behind.
func removeUploadParts() {
	old, _ := filepath.Glob(filepath.Join(os.TempDir(), uploadPart))
	for _, f := range old {
		os.Remove(f)
	}
	old, _ = filepath.Glob(filepath.Join(os.TempDir(), batchPart))
	for _, d := range old {
		os.RemoveAll(d)
	}
}

func (u *uploadSession) touch() {
	u.mu.Lock()
	u.lastAct = time.Now()
	u.mu.Unlock()
}

func (u *uploadSession) abort() {
	// Break the pipe first: unlike an end of input, that keeps rclone from storing a partial file.
	u.cancel()
	u.pw.CloseWithError(errors.New("upload aborted"))
	u.mu.Lock()
	defer u.mu.Unlock()
	u.closed = true
	for off, c := range u.parts {
		os.Remove(c.file)
		delete(u.parts, off)
	}
	u.cond.Broadcast()
}

// watch drops the session once the browser has gone quiet, or some time after it is done.
func (u *uploadSession) watch() {
	for {
		time.Sleep(time.Minute)
		u.mu.Lock()
		idle := time.Since(u.lastAct) > uploadIdle
		u.mu.Unlock()
		if idle {
			break
		}
	}
	uploadsMu.Lock()
	delete(uploads, u.id)
	uploadsMu.Unlock()
	u.abort()
}

// feed passes complete chunks on to rclone, in order.
func (u *uploadSession) feed() {
	for {
		u.mu.Lock()
		for !u.closed && u.written == u.received && !u.finished {
			u.cond.Wait()
		}
		if u.closed {
			u.mu.Unlock()
			return
		}
		if u.written == u.received {
			u.mu.Unlock()
			u.pw.Close()
			return
		}
		c := u.parts[u.written]
		u.mu.Unlock()

		f, err := os.Open(c.file)
		if err == nil {
			var n int64
			n, err = io.Copy(u.pw, f)
			f.Close()
			if err == nil && n != c.size {
				err = io.ErrUnexpectedEOF
			}
		}
		if err != nil {
			u.abort()
			return
		}
		u.mu.Lock()
		delete(u.parts, u.written)
		u.written += c.size
		u.lastAct = time.Now()
		u.cond.Broadcast()
		u.mu.Unlock()
		os.Remove(c.file)
	}
}

// failure explains why a closed session takes no more data.
func (u *uploadSession) failure() string {
	select {
	case <-u.exited:
	case <-time.After(5 * time.Second):
		return "上传已中断"
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.exitErr != nil {
		return "上传失败：" + u.exitErr.Error()
	}
	return "上传已中断"
}

func (s *Server) handleDriveUploadInit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	dir, err := cleanDrivePath(req.Path)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		writeErr(w, 400, "非法文件名")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}

	if !s.upd.uploadStart() {
		writeErr(w, 503, errRestarting)
		return
	}
	at, done, err := s.uploadTarget(r.Context(), dc, path.Join(dir, name))
	if err != nil {
		s.upd.uploadDone()
		writeErr(w, 400, "上传失败："+err.Error())
		return
	}
	// Slow lines may need many hours; watch ends uploads that have stopped moving.
	ctx, cancel := context.WithTimeout(context.Background(), 48*time.Hour)
	pr, pw := io.Pipe()
	cmd := rcloneCmd(ctx, dc, "rcat", proto.JoinRemote(dc.Remote, at), "--retries", "3", "--drive-chunk-size", "32M")
	cmd.Stdin = &uploadBody{pr, cmd}
	var errb strings.Builder
	cmd.Stderr = &errb
	if err := cmd.Start(); err != nil {
		s.upd.uploadDone()
		cancel()
		writeErr(w, 400, "启动上传失败："+err.Error())
		return
	}
	u := &uploadSession{
		id: newID(8), relPath: path.Join(dir, name), pw: pw, cancel: cancel,
		exited: make(chan struct{}), parts: map[int64]uploadChunk{}, lastAct: time.Now(),
	}
	u.cond = sync.NewCond(&u.mu)
	go func() {
		err := cmd.Wait()
		pr.Close()
		if err != nil {
			var lines []string
			for _, ln := range strings.Split(errb.String(), "\n") {
				if ln = strings.TrimSpace(ln); ln != "" && !strings.Contains(ln, "NOTICE: Config file") {
					lines = append(lines, ln)
				}
			}
			if len(lines) > 0 {
				err = errors.New(truncTailUTF8(strings.Join(lines, "\n"), 400))
			}
		}
		err = done(err)
		s.upd.uploadDone()
		u.mu.Lock()
		u.exitErr = err
		u.mu.Unlock()
		close(u.exited)
		if err != nil {
			u.abort()
		}
		cancel()
	}()
	uploadsMu.Lock()
	uploads[u.id] = u
	uploadsMu.Unlock()
	go u.feed()
	go u.watch()

	writeJSON(w, 200, map[string]any{"id": u.id, "chunk_size": uploadChunkSize})
}

type activeReader struct {
	io.Reader
	u *uploadSession
}

func (a activeReader) Read(p []byte) (int, error) {
	a.u.touch()
	return a.Reader.Read(p)
}

func (s *Server) handleDriveUploadChunk(w http.ResponseWriter, r *http.Request) {
	u := findUpload(r.PathValue("id"))
	if u == nil {
		writeErr(w, 404, "上传会话不存在或已过期")
		return
	}
	off, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err != nil || off < 0 {
		writeErr(w, 400, "缺少分片位置，请刷新页面后重试")
		return
	}
	f, err := os.CreateTemp("", uploadPart)
	if err != nil {
		writeErr(w, 500, "无法写入临时文件："+err.Error())
		return
	}
	n, err := io.Copy(f, http.MaxBytesReader(w, io.NopCloser(activeReader{r.Body, u}), uploadMaxChunk))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil || n == 0 {
		os.Remove(f.Name())
		var perr *os.PathError
		if errors.As(err, &perr) {
			writeErr(w, 500, "无法写入临时文件："+err.Error())
			return
		}
		writeErr(w, 408, "分片没有传完整")
		return
	}

	u.mu.Lock()
	_, dup := u.parts[off]
	switch {
	case u.closed:
		u.mu.Unlock()
		os.Remove(f.Name())
		writeErr(w, 400, u.failure())
		return
	case off < u.received || dup: // sent again because the answer got lost
		os.Remove(f.Name())
	case u.finished || len(u.parts) >= uploadMaxParts:
		u.mu.Unlock()
		os.Remove(f.Name())
		writeErr(w, 409, "分片顺序有误")
		return
	default:
		u.parts[off] = uploadChunk{f.Name(), n}
		for c, ok := u.parts[u.received]; ok; c, ok = u.parts[u.received] {
			u.received += c.size
		}
		u.cond.Broadcast()
	}
	// Don't let the browser run far ahead of Drive. Chunks behind a gap are not held up here: they
	// would occupy the connections that the missing one needs.
	for !u.closed && off < u.received && off >= u.written+uploadBacklog*uploadChunkSize && r.Context().Err() == nil {
		waitCond(u.cond, time.Second)
	}
	closed := u.closed
	u.mu.Unlock()
	if closed {
		writeErr(w, 400, u.failure())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// waitCond is cond.Wait with a limit, for callers that also watch something else.
func waitCond(c *sync.Cond, d time.Duration) {
	t := time.AfterFunc(d, c.Broadcast)
	c.Wait()
	t.Stop()
}

// handleDriveUploadFinish may be asked again if its answer got lost; the session stays for a while.
func (s *Server) handleDriveUploadFinish(w http.ResponseWriter, r *http.Request) {
	u := findUpload(r.PathValue("id"))
	if u == nil {
		writeErr(w, 404, "上传会话不存在或已过期")
		return
	}
	size, err := strconv.ParseInt(r.URL.Query().Get("size"), 10, 64)
	u.mu.Lock()
	if !u.closed && (err != nil || size != u.received) {
		u.mu.Unlock()
		writeErr(w, 409, "文件没有传完整")
		return
	}
	u.finished = true
	u.lastAct = time.Now()
	u.cond.Broadcast()
	u.mu.Unlock()
	select {
	case <-u.exited:
	case <-r.Context().Done():
		return
	case <-time.After(90 * time.Second): // Cloudflare gives up after about 100 seconds
		u.touch()
		writeJSON(w, 202, map[string]bool{"pending": true})
		return
	}
	u.mu.Lock()
	err, aborted := u.exitErr, u.closed
	u.mu.Unlock()
	if err != nil || aborted {
		writeErr(w, 400, u.failure())
		return
	}
	invalidateStorage()
	writeJSON(w, 200, map[string]any{"ok": true, "path": u.relPath})
}

func (s *Server) handleDriveUploadAbort(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	uploadsMu.Lock()
	u := uploads[id]
	delete(uploads, id)
	uploadsMu.Unlock()
	if u != nil {
		u.abort()
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
