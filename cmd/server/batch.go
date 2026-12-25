package main

// Many small files in one request. Starting rclone for each file means signing in to Google and
// looking up the folder every time, which takes far longer than sending a few kilobytes.

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"gbackup/internal/proto"
)

const (
	batchMaxBytes = 64 * 1024 * 1024
	batchPart     = "gbackup-batch-*"
	batchAnswer   = 2 * time.Second // then the browser asks again, and shows the progress meanwhile
	batchKeep     = 15 * time.Minute
	batchRuns     = 4 // batches stored in Drive at once; the others wait on the panel's disk
)

type batchItem struct {
	Path string `json:"path"` // relative to the target folder
	Size int64  `json:"size"`
	Dir  bool   `json:"dir"`
}

type uploadBatch struct {
	cancel context.CancelFunc
	ready  chan struct{} // failed and err are final

	mu     sync.Mutex
	done   map[string]bool
	failed map[string]string
	err    error
	moved  bool // an older file went to the recycle bin
}

var (
	batchesMu sync.Mutex
	batches   = map[string]*uploadBatch{}
	batchSlot = make(chan struct{}, batchRuns)
	batchID   = regexp.MustCompile(`^[a-z0-9]{16,40}$`)
)

// logLine takes a line of rclone's JSON log.
func (b *uploadBatch) logLine(line []byte) {
	var l struct{ Level, Msg, Object string }
	if json.Unmarshal(line, &l) != nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case l.Level == "error" && l.Object != "":
		b.failed[l.Object] = truncHeadUTF8(l.Msg, 300)
	case l.Level == "error" && l.Msg != "" || l.Level == "critical":
		b.err = errors.New(truncHeadUTF8(l.Msg, 400))
	case strings.HasPrefix(l.Msg, "Moved"):
		b.moved = true
	case l.Object != "" && strings.HasPrefix(l.Msg, "Copied"):
		b.done[l.Object] = true
	}
}

type lineWriter struct {
	buf  []byte
	line func([]byte)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		w.line(w.buf[:i])
		w.buf = w.buf[i+1:]
	}
}

// unpackBatch reads a 4-byte length, that much JSON ([]batchItem) and then the files back to back.
func unpackBatch(r io.Reader, dir string) (files []string, err error) {
	var n uint32
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	if n > 8<<20 {
		return nil, errors.New("文件列表过长")
	}
	head := make([]byte, n)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, err
	}
	var items []batchItem
	if err := json.Unmarshal(head, &items); err != nil {
		return nil, err
	}
	for _, it := range items {
		if p, err := cleanDrivePath(it.Path); err != nil || p == "" || p != it.Path || it.Size < 0 {
			return nil, errors.New("非法文件名：" + it.Path)
		}
		dst := filepath.Join(dir, filepath.FromSlash(it.Path))
		if it.Dir {
			if err := os.MkdirAll(dst, 0o700); err != nil {
				return nil, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return nil, err
		}
		files = append(files, it.Path)
		f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, err
		}
		_, err = io.CopyN(f, r, it.Size)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

// run copies the unpacked files. A repeated attempt skips what is already there.
func (b *uploadBatch) run(ctx context.Context, dc *proto.DriveConf, src, dir, bin string, files []string) {
	for attempt := 1; ; attempt++ {
		b.mu.Lock()
		b.failed, b.err = map[string]string{}, nil
		b.mu.Unlock()
		cmd := rcloneCmd(ctx, dc, "copy", src, proto.JoinRemote(dc.Remote, dir), "--backup-dir", proto.JoinRemote(dc.Remote, trashFolder, bin),
			"--exclude", "/"+trashFolder+"/**", "--create-empty-src-dirs", "--retries", "1",
			"--transfers", "6", "--checkers", "6", "--no-update-dir-modtime", "--drive-pacer-min-sleep", "20ms",
			"--use-json-log", "--log-level", "INFO", "--stats", "0")
		log := &lineWriter{line: b.logLine}
		cmd.Stderr = log
		err := cmd.Run()
		if err == nil {
			b.mu.Lock()
			b.failed, b.err = map[string]string{}, nil
			b.mu.Unlock()
			return
		}
		if ctx.Err() == nil && attempt < 3 {
			time.Sleep(time.Duration(attempt) * 2 * time.Second)
			continue
		}
		b.mu.Lock()
		switch {
		case ctx.Err() != nil:
			b.err = errors.New("上传已中断")
		case len(b.failed) > 0:
			b.err = nil // the rest arrived
			b.failed = b.missing(files)
		case b.err == nil:
			b.err = err
		}
		b.mu.Unlock()
		return
	}
}

// missing puts rclone's errors on the files they belong to. rclone may name a temporary file or a
// folder instead; then every file it didn't report as copied counts as failed.
func (b *uploadBatch) missing(files []string) map[string]string {
	out, other := map[string]string{}, ""
	sent := map[string]bool{}
	for _, f := range files {
		sent[f] = true
	}
	for name, msg := range b.failed {
		if sent[name] {
			out[name] = msg
		} else {
			other = msg
		}
	}
	for _, f := range files {
		if other != "" && out[f] == "" && !b.done[f] {
			out[f] = other
		}
	}
	return out
}

// handleDriveBatch may be sent again with the same id when its answer got lost.
func (s *Server) handleDriveBatch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	dir, err := cleanDrivePath(r.URL.Query().Get("path"))
	if err != nil || !batchID.MatchString(id) {
		writeErr(w, 400, "非法请求")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	tmp, err := os.MkdirTemp("", batchPart)
	if err != nil {
		writeErr(w, 500, "无法写入临时文件："+err.Error())
		return
	}
	body := http.MaxBytesReader(w, r.Body, batchMaxBytes)
	files, err := unpackBatch(body, tmp)
	if err != nil {
		os.RemoveAll(tmp)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || r.Context().Err() != nil {
			writeErr(w, 408, "数据没有传完整")
			return
		}
		writeErr(w, 400, "接收文件失败："+err.Error())
		return
	}

	batchesMu.Lock()
	b := batches[id]
	if b != nil {
		batchesMu.Unlock()
		os.RemoveAll(tmp)
		b.answer(w, r)
		return
	}
	if !s.upd.uploadStart() {
		batchesMu.Unlock()
		os.RemoveAll(tmp)
		writeErr(w, 503, errRestarting)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	b = &uploadBatch{cancel: cancel, ready: make(chan struct{}), done: map[string]bool{}, failed: map[string]string{}}
	batches[id] = b
	batchesMu.Unlock()
	go func() {
		bin := newID(6)
		select {
		case batchSlot <- struct{}{}:
			b.run(ctx, dc, tmp, dir, bin, files)
			<-batchSlot
		case <-ctx.Done(): // cancelled while it waited
			b.mu.Lock()
			b.err = errors.New("上传已中断")
			b.mu.Unlock()
		}
		if cancel(); b.moved {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			s.adoptReplaced(ctx, dc, bin, dir)
			cancel()
		}
		os.RemoveAll(tmp)
		invalidateStorage()
		s.upd.uploadDone()
		close(b.ready)
		time.AfterFunc(batchKeep, func() {
			batchesMu.Lock()
			delete(batches, id)
			batchesMu.Unlock()
		})
	}()
	b.answer(w, r)
}

func (s *Server) handleDriveBatchStatus(w http.ResponseWriter, r *http.Request) {
	batchesMu.Lock()
	b := batches[r.PathValue("id")]
	batchesMu.Unlock()
	if b == nil {
		writeErr(w, 404, "上传会话不存在或已过期")
		return
	}
	if r.Method == "DELETE" {
		b.cancel()
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	b.answer(w, r)
}

// answer waits a moment for the batch to be stored, unless the browser asks for nowait: it needs its
// few connections for the next batches.
func (b *uploadBatch) answer(w http.ResponseWriter, r *http.Request) {
	pending, wait := false, batchAnswer
	if r.URL.Query().Has("nowait") {
		wait = 50 * time.Millisecond
	}
	select {
	case <-b.ready:
	case <-r.Context().Done():
		return
	case <-time.After(wait):
		pending = true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if pending {
		writeJSON(w, 202, map[string]any{"pending": true, "done": len(b.done)})
		return
	}
	if b.err != nil {
		writeErr(w, 400, "上传失败："+b.err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "failed": b.failed})
}
