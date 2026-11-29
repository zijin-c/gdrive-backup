package main

import (
	"context"
	"log"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"gbackup/internal/proto"
)

const trashFolder = ".trash"

func imageContentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".bmp":
		return "image/bmp"
	case ".ico":
		return "image/x-icon"
	case ".avif":
		return "image/avif"
	}
	return ""
}

func (s *Server) trashDaysLocked() int {
	if s.st.S.Settings.TrashDays > 0 {
		return s.st.S.Settings.TrashDays
	}
	return 14
}

func (s *Server) handleListTrash(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	days := s.trashDaysLocked()
	items := make([]*TrashItem, 0, len(s.st.S.Trash))
	for i := len(s.st.S.Trash) - 1; i >= 0; i-- {
		items = append(items, s.st.S.Trash[i])
	}
	s.st.mu.Unlock()
	writeJSON(w, 200, map[string]any{"items": items, "trash_days": days})
}

func (s *Server) handleRestoreTrash(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.st.mu.Lock()
	var item *TrashItem
	for _, it := range s.st.S.Trash {
		if it.ID == id {
			item = it
			break
		}
	}
	s.st.mu.Unlock()
	if item == nil {
		writeErr(w, 404, "回收站中找不到该项目")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	src := proto.JoinRemote(dc.Remote, item.TrashPath)
	dst := proto.JoinRemote(dc.Remote, item.OrigPath)
	if item.Dir {
		if _, err := rcloneRun(ctx, dc, "move", src, dst); err != nil {
			writeErr(w, 400, "恢复失败："+err.Error())
			return
		}
	} else {
		if _, err := rcloneRun(ctx, dc, "moveto", src, dst); err != nil {
			writeErr(w, 400, "恢复失败："+err.Error())
			return
		}
		// restore companion .sha256 if present
		rcloneRun(ctx, dc, "moveto", src+".sha256", dst+".sha256")
	}
	// clean up empty wrapper folder .trash/<id>
	rcloneRun(ctx, dc, "purge", proto.JoinRemote(dc.Remote, trashFolder, item.ID))

	s.st.mu.Lock()
	kept := s.st.S.Trash[:0]
	for _, it := range s.st.S.Trash {
		if it.ID != id {
			kept = append(kept, it)
		}
	}
	s.st.S.Trash = kept
	s.st.Save()
	s.st.mu.Unlock()
	invalidateStorage()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteTrash(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.st.mu.Lock()
	var item *TrashItem
	for _, it := range s.st.S.Trash {
		if it.ID == id {
			item = it
			break
		}
	}
	s.st.mu.Unlock()
	if item == nil {
		writeErr(w, 404, "项目不存在")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	rcloneRun(ctx, dc, "purge", proto.JoinRemote(dc.Remote, trashFolder, item.ID))

	s.st.mu.Lock()
	kept := s.st.S.Trash[:0]
	for _, it := range s.st.S.Trash {
		if it.ID != id {
			kept = append(kept, it)
		}
	}
	s.st.S.Trash = kept
	s.st.Save()
	s.st.mu.Unlock()
	invalidateStorage()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleEmptyTrash(w http.ResponseWriter, r *http.Request) {
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	rcloneRun(ctx, dc, "purge", proto.JoinRemote(dc.Remote, trashFolder))

	s.st.mu.Lock()
	s.st.S.Trash = nil
	s.st.Save()
	s.st.mu.Unlock()
	invalidateStorage()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

var (
	trashPurgeMu   sync.Mutex
	lastTrashPurge time.Time
)

func (s *Server) purgeExpiredTrash() {
	trashPurgeMu.Lock()
	if time.Since(lastTrashPurge) < 10*time.Minute {
		trashPurgeMu.Unlock()
		return
	}
	lastTrashPurge = time.Now()
	trashPurgeMu.Unlock()

	now := time.Now()
	s.st.mu.Lock()
	var expired []*TrashItem
	for _, it := range s.st.S.Trash {
		if !it.ExpiresAt.IsZero() && now.After(it.ExpiresAt) {
			expired = append(expired, it)
		}
	}
	s.st.mu.Unlock()
	if len(expired) == 0 {
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		return
	}
	done := map[string]bool{}
	for _, it := range expired {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		_, err := rcloneRun(ctx, dc, "purge", proto.JoinRemote(dc.Remote, trashFolder, it.ID))
		cancel()
		if err != nil && !strings.Contains(err.Error(), "directory not found") {
			log.Printf("trash purge %s: %v", it.ID, err)
			continue
		}
		done[it.ID] = true
	}
	if len(done) > 0 {
		s.st.mu.Lock()
		kept := s.st.S.Trash[:0]
		for _, it := range s.st.S.Trash {
			if !done[it.ID] {
				kept = append(kept, it)
			}
		}
		s.st.S.Trash = kept
		s.st.Save()
		s.st.mu.Unlock()
		invalidateStorage()
	}
}
