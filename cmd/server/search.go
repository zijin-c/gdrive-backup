package main

// Search over the whole drive. It reads the listing that the usage scan keeps in memory, so typing
// doesn't send a request to Google for every letter.

import (
	"net/http"
	"path"
	"sort"
	"strings"
	"time"
)

const (
	searchMax   = 300
	searchFresh = 2 * time.Minute
)

// searchTree finds entries whose name or path contains every word of q; at least one word has to be
// in the name itself, or a folder's name would bring up everything below it. Best matches first.
func searchTree(tree []driveEntry, q string) []driveEntry {
	q = strings.ToLower(strings.TrimSpace(q))
	words := strings.Fields(q)
	if len(words) == 0 {
		return nil
	}
	type hit struct {
		e    *driveEntry
		rank int
	}
	var hits []hit
next:
	for i := range tree {
		e := &tree[i]
		name, label, full := strings.ToLower(e.Name), strings.ToLower(e.Label), strings.ToLower(e.Path)
		named := false
		for _, w := range words {
			if strings.Contains(name, w) || strings.Contains(label, w) {
				named = true
			} else if !strings.Contains(full, w) {
				continue next
			}
		}
		if !named {
			continue
		}
		rank := 3
		switch {
		case name == q || label == q || strings.TrimSuffix(name, path.Ext(name)) == q:
			rank = 0
		case strings.HasPrefix(name, q) || strings.HasPrefix(label, q):
			rank = 1
		case strings.Contains(name, q) || strings.Contains(label, q):
			rank = 2
		}
		hits = append(hits, hit{e, rank})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if a.e.Dir != b.e.Dir {
			return a.e.Dir
		}
		return a.e.ModTime.After(b.e.ModTime)
	})
	out := make([]driveEntry, len(hits))
	for i, h := range hits {
		out[i] = *h.e
	}
	return out
}

// handleDriveSearch answers from the last listing at once. "stale" tells the browser that it is a
// little old; asking again with fresh=1 waits for a new one.
func (s *Server) handleDriveSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if len(q) > 500 {
		writeErr(w, 400, "关键词太长")
		return
	}
	storageMu.Lock()
	info := storageCache
	storageMu.Unlock()
	if fresh := time.Now().Add(-searchFresh); info == nil || r.URL.Query().Get("fresh") != "" && info.Updated.Before(fresh) {
		info = s.storage(fresh)
	}
	if info.Error != "" {
		code := 502
		if !info.Configured {
			code = 409
		}
		writeErr(w, code, info.Error)
		return
	}
	hits := searchTree(info.tree, q)
	total := len(hits)
	hits = append([]driveEntry{}, hits[:min(total, searchMax)]...)
	for i := range hits {
		if hits[i].Dir {
			hits[i].Size = info.dirs[hits[i].Path]
		}
	}
	writeJSON(w, 200, map[string]any{"entries": hits, "total": total, "stale": time.Since(info.Updated) > searchFresh})
}
