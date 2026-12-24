package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gbackup/internal/proto"
)

const uploadChunkSize = 50 * 1024 * 1024 // 50 MB: safely below Cloudflare's 100 MB request body limit

type uploadSession struct {
	id      string
	relPath string
	pw      *io.PipeWriter
	cancel  context.CancelFunc
	done    chan error

	mu      sync.Mutex // held while a chunk is being written
	closed  bool
	lastAct atomic.Int64 // unix seconds
}

// Write passes chunk data on to rclone and marks the session as alive.
func (u *uploadSession) Write(p []byte) (int, error) {
	u.lastAct.Store(time.Now().Unix())
	return u.pw.Write(p)
}

var (
	uploadsMu sync.Mutex
	uploads   = map[string]*uploadSession{}
)

func cleanupStaleUploads() {
	now := time.Now()
	uploadsMu.Lock()
	var stale []*uploadSession
	for id, u := range uploads {
		if now.Unix()-u.lastAct.Load() > 15*60 {
			stale = append(stale, u)
			delete(uploads, id)
		}
	}
	uploadsMu.Unlock()
	for _, u := range stale {
		u.abort()
	}
}

func (u *uploadSession) abort() {
	// Not under mu: a stalled chunk holds it, and closing the pipe is what releases that chunk.
	u.pw.CloseWithError(errors.New("upload aborted"))
	u.cancel()
	u.mu.Lock()
	u.closed = true
	u.mu.Unlock()
}

func (s *Server) handleDriveUploadInit(w http.ResponseWriter, r *http.Request) {
	cleanupStaleUploads()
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
	dest := proto.JoinRemote(dc.Remote, dir, name)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	pr, pw := io.Pipe()
	cmd := rcloneCmd(ctx, dc, "rcat", dest, "--retries", "3", "--drive-chunk-size", "32M")
	cmd.Stdin = &uploadBody{pr, cmd}
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Start(); err != nil {
		s.upd.uploadDone()
		cancel()
		pr.Close()
		pw.Close()
		writeErr(w, 400, "启动上传失败："+err.Error())
		return
	}

	done := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		s.upd.uploadDone()
		pr.Close()
		if err != nil {
			var lines []string
			for _, ln := range strings.Split(errb.String(), "\n") {
				ln = strings.TrimSpace(ln)
				if ln == "" || strings.Contains(ln, "NOTICE: Config file") {
					continue
				}
				lines = append(lines, ln)
			}
			msg := strings.Join(lines, "\n")
			if msg == "" {
				msg = err.Error()
			}
			done <- errors.New(truncTailUTF8(msg, 400))
		} else {
			done <- nil
		}
		cancel()
	}()

	sess := &uploadSession{
		id:      newID(8),
		relPath: path.Join(dir, name),
		pw:      pw,
		cancel:  cancel,
		done:    done,
	}
	sess.lastAct.Store(time.Now().Unix())
	uploadsMu.Lock()
	uploads[sess.id] = sess
	uploadsMu.Unlock()

	writeJSON(w, 200, map[string]any{"id": sess.id, "chunk_size": uploadChunkSize})
}

func (s *Server) handleDriveUploadChunk(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	uploadsMu.Lock()
	sess := uploads[id]
	uploadsMu.Unlock()
	if sess == nil {
		writeErr(w, 404, "上传会话不存在或已过期")
		return
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.closed {
		writeErr(w, 400, "上传会话已关闭")
		return
	}
	if _, err := io.Copy(sess, r.Body); err != nil {
		sess.closed = true
		sess.pw.CloseWithError(err)
		sess.cancel()
		uploadsMu.Lock()
		delete(uploads, id)
		uploadsMu.Unlock()
		select {
		case rerr := <-sess.done:
			if rerr != nil {
				writeErr(w, 400, "上传失败："+rerr.Error())
				return
			}
		default:
		}
		writeErr(w, 400, "写入分片失败："+err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleDriveUploadFinish(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	uploadsMu.Lock()
	sess := uploads[id]
	delete(uploads, id)
	uploadsMu.Unlock()
	if sess == nil {
		writeErr(w, 404, "上传会话不存在或已过期")
		return
	}
	sess.mu.Lock()
	if !sess.closed {
		sess.closed = true
		sess.pw.Close()
	}
	sess.mu.Unlock()
	if err := <-sess.done; err != nil {
		writeErr(w, 400, "上传失败："+err.Error())
		return
	}
	invalidateStorage()
	writeJSON(w, 200, map[string]any{"ok": true, "path": sess.relPath})
}

func (s *Server) handleDriveUploadAbort(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	uploadsMu.Lock()
	sess := uploads[id]
	delete(uploads, id)
	uploadsMu.Unlock()
	if sess != nil {
		sess.abort()
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
