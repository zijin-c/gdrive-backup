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

// viewContentType is for the other files that a browser can show. Everything readable is sent as
// plain text, so that a page or script from the drive never runs.
func viewContentType(name string) string {
	switch ext := strings.ToLower(path.Ext(name)); ext {
	case ".pdf":
		return "application/pdf"
	case ".mp4", ".m4v", ".mov": // most .mov files play when announced like this
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".ogv":
		return "video/ogg"
	case ".mp3":
		return "audio/mpeg"
	case ".m4a", ".aac":
		return "audio/mp4"
	case ".wav":
		return "audio/wav"
	case ".ogg", ".oga", ".opus":
		return "audio/ogg"
	case ".flac":
		return "audio/flac"
	case ".txt", ".log", ".md", ".csv", ".tsv", ".json", ".yml", ".yaml", ".xml", ".ini", ".conf", ".cfg", ".toml", ".env",
		".properties", ".sh", ".bat", ".ps1", ".py", ".js", ".ts", ".go", ".php", ".java", ".c", ".h", ".cpp", ".rs", ".rb",
		".sql", ".css", ".html", ".htm", ".vue", ".srt", ".vtt", ".sha256", ".service":
		return "text/plain"
	}
	return ""
}

// setImageHeaders also stops scripts inside an SVG from running with the panel's origin.
func setImageHeaders(w http.ResponseWriter, contentType string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:")
}

// purgeTrash deletes a trash folder for good; one that is already gone counts as deleted.
func purgeTrash(ctx context.Context, dc *proto.DriveConf, parts ...string) error {
	_, err := rcloneRun(ctx, dc, "purge", proto.JoinRemote(dc.Remote, append([]string{trashFolder}, parts...)...))
	if err != nil && strings.Contains(err.Error(), "directory not found") {
		return nil
	}
	return err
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

func (s *Server) handleEmptyTrash(w http.ResponseWriter, r *http.Request) {
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	if err := purgeTrash(ctx, dc); err != nil {
		writeErr(w, 400, "清空失败："+err.Error())
		return
	}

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
		err := s.purgeItem(ctx, dc, it)
		cancel()
		if err != nil {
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
