package main

// Cloud-drive features: quota/usage overview and a file browser over the backup root.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"gbackup/internal/proto"
)

type usageGroup struct {
	Key    string    `json:"key"`  // folder name
	Name   string    `json:"name"` // display name (agent / job)
	ID     string    `json:"id"`   // agent or job id when known
	Bytes  int64     `json:"bytes"`
	Files  int       `json:"files"`
	Latest time.Time `json:"latest"`
	Group  string    `json:"group,omitempty"` // for jobs: key of the server group they count towards
}

type storageInfo struct {
	Configured bool         `json:"configured"`
	Error      string       `json:"error,omitempty"`
	Total      int64        `json:"total"` // 0 = unknown (e.g. pooled Workspace storage)
	Used       int64        `json:"used"`  // whole drive (or shared drive) usage
	Free       int64        `json:"free"`
	Trashed    int64        `json:"trashed"`
	Backup     int64        `json:"backup"` // bytes under the GBackup root
	Files      int          `json:"files"`
	Snapshots  int          `json:"snapshots"`
	Encrypted  int64        `json:"encrypted"`
	Agents     []usageGroup `json:"agents"`
	Jobs       []usageGroup `json:"jobs"`
	Largest    []driveEntry `json:"largest"`
	Recent     []driveEntry `json:"recent"`
	Scope      string       `json:"scope"` // shared_drive | user | local
	DriveName  string       `json:"drive_name"`
	Root       string       `json:"root"`
	Updated    time.Time    `json:"updated"`

	dirs map[string]int64 // total size of every folder, for the file browser
	tree []driveEntry     // every file and folder, for the search
}

type driveEntry struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	Dir     bool      `json:"dir"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mtime"`
	Kind    string    `json:"kind"`            // folder | archive | checksum | file
	Label   string    `json:"label,omitempty"` // friendly name for agent/job folders
	AgentID string    `json:"agent_id,omitempty"`
	JobID   string    `json:"job_id,omitempty"`
	Enc     bool      `json:"encrypted,omitempty"`
}

var (
	storageScan  sync.Mutex // held during a scan
	storageMu    sync.Mutex
	storageCache *storageInfo
	storageGen   int       // counts switches to another drive
	storageSince time.Time // last change to the drive, older scans don't show it
)

func kindOf(name string, dir bool) string {
	switch {
	case dir:
		return "folder"
	case strings.HasSuffix(name, ".sha256"):
		return "checksum"
	case strings.Contains(name, ".tar"):
		return "archive"
	}
	return "file"
}

// labels maps folder paths (relative to root) to agents/jobs so the browser can show friendly names.
func (s *Server) folderLabels() (agents map[string][2]string, jobs map[string][2]string) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	agents, jobs = map[string][2]string{}, map[string][2]string{}
	base := strings.Trim(s.st.S.Settings.BackupFolder, "/")
	shared := map[string]bool{base: true} // folders that hold more than one server
	for _, j := range s.st.S.Jobs {
		jobs[j.Folder] = [2]string{j.Name, j.ID}
		parent := path.Dir(j.Folder)
		if parent == "." || parent == "" || shared[parent] {
			continue
		}
		if a := s.st.Agent(j.AgentID); a != nil {
			if cur, ok := agents[parent]; ok && cur[1] != a.ID {
				delete(agents, parent)
				shared[parent] = true
				continue
			}
			agents[parent] = [2]string{a.Name, a.ID}
		}
	}
	for _, a := range s.st.S.Agents {
		slug := proto.Slug(a.Name)
		for _, dir := range []string{path.Join(base, slug), slug} { // slug alone: layout before BackupFolder existed
			if _, ok := agents[dir]; !ok && !shared[dir] {
				agents[dir] = [2]string{a.Name, a.ID}
			}
		}
	}
	return
}

// jobOwners maps job folders to the server they belong to, skipping folders used by several servers.
func (s *Server) jobOwners() map[string][2]string {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	owners, mixed := map[string][2]string{}, map[string]bool{}
	for _, j := range s.st.S.Jobs {
		a := s.st.Agent(j.AgentID)
		if a == nil || mixed[j.Folder] {
			continue
		}
		if cur, ok := owners[j.Folder]; ok && cur[1] != a.ID {
			delete(owners, j.Folder)
			mixed[j.Folder] = true
			continue
		}
		owners[j.Folder] = [2]string{a.Name, a.ID}
	}
	return owners
}

// serverGroup decides which server the files in dir count towards: the job storing there, else a
// known server folder, else the first folder below the backup folder. id is "" when unknown.
func serverGroup(dir, base string, owners, agents map[string][2]string) (key, name, id string) {
	for _, m := range []map[string][2]string{owners, agents} {
		for d := dir; d != "." && d != ""; d = path.Dir(d) {
			if a, ok := m[d]; ok {
				return "agent:" + a[1], a[0], a[1]
			}
		}
	}
	if rel, ok := strings.CutPrefix(dir, base+"/"); ok && base != "" {
		top, _, _ := strings.Cut(rel, "/")
		return base + "/" + top, top, ""
	}
	if dir == base {
		return base, base, ""
	}
	top, _, _ := strings.Cut(dir, "/")
	return top, top, ""
}

func (s *Server) decorate(e *driveEntry, agents, jobs map[string][2]string) {
	e.Kind = kindOf(e.Name, e.Dir)
	e.Enc = strings.HasSuffix(e.Name, ".enc")
	if !e.Dir {
		if j, ok := jobs[path.Dir(e.Path)]; ok {
			e.JobID = j[1]
		}
		return
	}
	if j, ok := jobs[e.Path]; ok {
		e.Label, e.JobID = j[0], j[1]
	} else if a, ok := agents[e.Path]; ok {
		e.Label, e.AgentID = a[0], a[1]
	}
}

func (s *Server) computeStorage(ctx context.Context) *storageInfo {
	info := &storageInfo{Updated: time.Now(), Agents: []usageGroup{}, Jobs: []usageGroup{}, Largest: []driveEntry{}, Recent: []driveEntry{}}
	dc, err := s.driveConf()
	if err != nil {
		info.Error = err.Error()
		return info
	}
	info.Configured = true
	s.st.mu.Lock()
	cfg := s.st.S.Settings
	s.st.mu.Unlock()
	info.Root = cfg.RootFolder
	switch {
	case env("GB_DEV_REMOTE", "") != "":
		info.Scope = "local"
	case cfg.SharedDriveID != "":
		info.Scope, info.DriveName = "shared_drive", cfg.SharedDrive
	default:
		info.Scope, info.DriveName = "user", cfg.Impersonate
	}

	type result struct {
		out []byte
		err error
	}
	about := make(chan result, 1)
	go func() {
		out, err := rcloneRun(ctx, dc, "about", "--json", dc.Remote)
		about <- result{out, err}
	}()
	out, err := rcloneRun(ctx, dc, "lsjson", "-R", "--no-mimetype", dc.Remote)
	if ab := <-about; ab.err == nil {
		out := ab.out
		var ab struct {
			Total, Used, Free, Trashed *int64
		}
		json.Unmarshal(out, &ab)
		if ab.Total != nil {
			info.Total = *ab.Total
		}
		if ab.Used != nil {
			info.Used = *ab.Used
		}
		if ab.Free != nil {
			info.Free = *ab.Free
		}
		if ab.Trashed != nil {
			info.Trashed = *ab.Trashed
		}
	}

	if err != nil {
		if !strings.Contains(err.Error(), "directory not found") {
			info.Error = err.Error()
		}
		return info
	}
	var items []struct {
		Path    string
		Name    string
		Size    int64
		ModTime time.Time
		IsDir   bool
	}
	if err := json.Unmarshal(out, &items); err != nil {
		info.Error = err.Error()
		return info
	}
	agentLbl, jobLbl := s.folderLabels()
	owners, base := s.jobOwners(), strings.Trim(cfg.BackupFolder, "/")
	info.dirs = map[string]int64{}
	ag, jb := map[string]*usageGroup{}, map[string]*usageGroup{}
	add := func(m map[string]*usageGroup, g usageGroup, size int64, mod time.Time) {
		if m[g.Key] == nil {
			m[g.Key] = &g
		}
		t := m[g.Key]
		t.Bytes += size
		t.Files++
		if mod.After(t.Latest) {
			t.Latest = mod
		}
	}
	var files []driveEntry
	for _, it := range items {
		if strings.HasPrefix(it.Name, ".gbackup-probe") || it.Path == trashFolder || strings.HasPrefix(it.Path, trashFolder+"/") {
			continue
		}
		e := driveEntry{Name: it.Name, Path: it.Path, Dir: it.IsDir, Size: it.Size, ModTime: it.ModTime}
		s.decorate(&e, agentLbl, jobLbl)
		info.tree = append(info.tree, e)
		if e.Dir {
			continue
		}
		info.Backup += it.Size
		info.Files++
		if e.Kind == "archive" {
			info.Snapshots++
			files = append(files, e)
		}
		if e.Enc {
			info.Encrypted += it.Size
		}
		dir := path.Dir(it.Path)
		if dir == "." { // loose file in the root
			continue
		}
		for d := dir; d != "."; d = path.Dir(d) {
			info.dirs[d] += it.Size
		}
		key, name, id := serverGroup(dir, base, owners, agentLbl)
		add(ag, usageGroup{Key: key, Name: name, ID: id}, it.Size, it.ModTime)
		if l, ok := jobLbl[dir]; ok {
			add(jb, usageGroup{Key: dir, Name: l[0], ID: l[1], Group: key}, it.Size, it.ModTime)
		} else if depth := strings.Count(strings.TrimPrefix(dir, base+"/"), "/"); depth >= 1 {
			// folder of a deleted job: <server>/<job>, possibly below the backup folder
			parts := strings.Split(dir, "/")
			jk := strings.Join(parts[:len(parts)-depth+1], "/")
			add(jb, usageGroup{Key: jk, Name: path.Base(jk), Group: key}, it.Size, it.ModTime)
		}
	}
	for _, g := range ag {
		info.Agents = append(info.Agents, *g)
	}
	for _, g := range jb {
		info.Jobs = append(info.Jobs, *g)
	}
	sort.Slice(info.Agents, func(i, j int) bool { return info.Agents[i].Bytes > info.Agents[j].Bytes })
	sort.Slice(info.Jobs, func(i, j int) bool { return info.Jobs[i].Bytes > info.Jobs[j].Bytes })
	sort.Slice(files, func(i, j int) bool { return files[i].Size > files[j].Size })
	info.Largest = append(info.Largest, files[:min(6, len(files))]...)
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime.After(files[j].ModTime) })
	info.Recent = append(info.Recent, files[:min(8, len(files))]...)
	if info.Used == 0 {
		info.Used = info.Backup
	}
	return info
}

func (s *Server) handleStorage(w http.ResponseWriter, r *http.Request) {
	since := time.Now()
	if r.URL.Query().Get("refresh") == "" {
		since = usableSince(2 * time.Minute)
	}
	writeJSON(w, 200, s.storage(since))
}

// storage returns a usage scan that began after since, and shares one between everyone who waits.
func (s *Server) storage(since time.Time) *storageInfo {
	storageScan.Lock()
	defer storageScan.Unlock()
	storageMu.Lock()
	cached, gen := storageCache, storageGen
	storageMu.Unlock()
	if cached != nil && !cached.Updated.Before(since) {
		return cached
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	info := s.computeStorage(ctx)
	storageMu.Lock()
	defer storageMu.Unlock()
	if info.Error == "" && gen == storageGen {
		storageCache = info
	}
	return info
}

// usableSince is the time from which on a scan is recent enough: at most age old, and begun after
// the last change.
func usableSince(age time.Duration) time.Time {
	storageMu.Lock()
	defer storageMu.Unlock()
	if t := time.Now().Add(-age); t.After(storageSince) {
		return t
	}
	return storageSince
}

// invalidateStorage marks the last scan as outdated. It stays for places that show something at
// once and check it afterwards.
func invalidateStorage() {
	storageMu.Lock()
	storageSince = time.Now()
	storageMu.Unlock()
	forgetDriveStats()
}

// dropStorage is for another drive or other settings: nothing known applies any more.
func dropStorage() {
	storageMu.Lock()
	storageCache = nil
	storageGen++
	storageMu.Unlock()
	invalidateStorage()
}

// forgetEntry takes a deleted or moved file or folder out of the last scan.
func forgetEntry(p string) {
	storageMu.Lock()
	defer storageMu.Unlock()
	if storageCache == nil {
		return
	}
	info := *storageCache // others may be reading the old one
	info.tree = make([]driveEntry, 0, len(storageCache.tree))
	for _, e := range storageCache.tree {
		if e.Path != p && e.Path != p+".sha256" && !strings.HasPrefix(e.Path, p+"/") {
			info.tree = append(info.tree, e)
		}
	}
	storageCache = &info
}

// knownFolder lists a folder from the last scan.
func knownFolder(p string) ([]driveEntry, bool) {
	storageMu.Lock()
	info := storageCache
	storageMu.Unlock()
	if info == nil {
		return nil, false
	}
	found, entries := p == "", []driveEntry{}
	for _, e := range info.tree {
		if e.Dir && e.Path == p {
			found = true
		}
		if parent, _ := path.Split(e.Path); strings.TrimSuffix(parent, "/") == p {
			if e.Dir {
				e.Size = -1
			}
			entries = append(entries, e)
		}
	}
	return entries, found
}

// cleanDrivePath keeps browsing inside the backup root.
func cleanDrivePath(p string) (string, error) {
	p = strings.Trim(path.Clean("/"+strings.ReplaceAll(p, "\\", "/")), "/")
	if p == "." {
		p = ""
	}
	// Clean on a rooted path already resolved every ".."; names like "v1..v2" are fine.
	if p == ".." || strings.HasPrefix(p, "../") {
		return "", errors.New("非法路径")
	}
	return p, nil
}

func (s *Server) handleDriveList(w http.ResponseWriter, r *http.Request) {
	p, err := cleanDrivePath(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	if r.URL.Query().Get("quick") != "" {
		entries, ok := knownFolder(p)
		if !ok {
			writeJSON(w, 200, map[string]bool{"unknown": true})
			return
		}
		s.writeDriveList(w, p, entries)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	out, err := rcloneRun(ctx, dc, "lsjson", "--no-mimetype", proto.JoinRemote(dc.Remote, p))
	entries := []driveEntry{}
	if err != nil {
		if !strings.Contains(err.Error(), "directory not found") {
			writeErr(w, 502, err.Error())
			return
		}
	} else {
		var items []struct {
			Name    string
			Size    int64
			ModTime time.Time
			IsDir   bool
		}
		json.Unmarshal(out, &items)
		agentLbl, jobLbl := s.folderLabels()
		for _, it := range items {
			if strings.HasPrefix(it.Name, ".gbackup-probe") || (p == "" && it.Name == trashFolder) {
				continue
			}
			e := driveEntry{Name: it.Name, Path: path.Join(p, it.Name), Dir: it.IsDir, Size: it.Size, ModTime: it.ModTime}
			if it.IsDir {
				e.Size = -1
			}
			s.decorate(&e, agentLbl, jobLbl)
			entries = append(entries, e)
		}
	}
	s.writeDriveList(w, p, entries)
}

func (s *Server) writeDriveList(w http.ResponseWriter, p string, entries []driveEntry) {
	// folder sizes come from the cached usage scan when available
	storageMu.Lock()
	if storageCache != nil {
		for i := range entries {
			if entries[i].Dir {
				if v, ok := storageCache.dirs[entries[i].Path]; ok {
					entries[i].Size = v
				}
			}
		}
	}
	storageMu.Unlock()
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Dir != entries[j].Dir {
			return entries[i].Dir
		}
		if entries[i].Dir {
			return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
		}
		return entries[i].Name > entries[j].Name // newest snapshot first
	})
	// friendly names for each breadcrumb segment
	crumbs := map[string]string{}
	if p != "" {
		agentLbl, jobLbl := s.folderLabels()
		parts := strings.Split(p, "/")
		for i := range parts {
			sub := strings.Join(parts[:i+1], "/")
			if l, ok := jobLbl[sub]; ok {
				crumbs[sub] = l[0]
			} else if l, ok := agentLbl[sub]; ok {
				crumbs[sub] = l[0]
			}
		}
	}
	writeJSON(w, 200, map[string]any{"path": p, "entries": entries, "crumbs": crumbs})
}

func (s *Server) handleDriveDownload(w http.ResponseWriter, r *http.Request) {
	p, err := cleanDrivePath(r.URL.Query().Get("path"))
	if err != nil || p == "" {
		writeErr(w, 400, "非法路径")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	name := path.Base(p)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
	s.serveDriveFile(w, r, dc, p)
}

func (s *Server) handleDrivePreview(w http.ResponseWriter, r *http.Request) {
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
	setImageHeaders(w, ct)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	s.streamFile(w, r, dc, p)
}

func (s *Server) handleDriveDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
		Dir  bool   `json:"dir"`
		Size int64  `json:"size"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	p, err := cleanDrivePath(req.Path)
	if err != nil || p == "" || p == trashFolder || strings.HasPrefix(p, trashFolder+"/") {
		writeErr(w, 400, "非法路径")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	id := newID(6)
	name := path.Base(p)
	trashRel := path.Join(trashFolder, id, name)
	src := proto.JoinRemote(dc.Remote, p)
	dst := proto.JoinRemote(dc.Remote, trashRel)
	isDir := req.Dir
	if isDir {
		if _, err := rcloneRun(ctx, dc, "move", src, dst); err != nil {
			writeErr(w, 400, "移入回收站失败："+err.Error())
			return
		}
	} else {
		if _, err := rcloneRun(ctx, dc, "moveto", src, dst); err != nil {
			// fallback if caller didn't pass Dir=true for a folder
			if _, err2 := rcloneRun(ctx, dc, "move", src, dst); err2 != nil {
				writeErr(w, 400, "移入回收站失败："+err.Error())
				return
			}
			isDir = true
		} else if !strings.HasSuffix(p, ".sha256") {
			rcloneRun(ctx, dc, "moveto", src+".sha256", dst+".sha256")
		}
	}
	forgetEntry(p)
	s.st.mu.Lock()
	days := s.trashDaysLocked()
	now := time.Now()
	s.st.S.Trash = append(s.st.S.Trash, &TrashItem{
		ID:        id,
		OrigPath:  p,
		TrashPath: trashRel,
		Name:      name,
		Dir:       isDir,
		Size:      req.Size,
		DeletedAt: now,
		ExpiresAt: now.AddDate(0, 0, days),
	})
	s.st.Save()
	s.st.mu.Unlock()
	invalidateStorage()
	writeJSON(w, 200, map[string]any{"ok": true, "trash_days": days})
}

func (s *Server) handleDriveUpload(w http.ResponseWriter, r *http.Request) {
	dir, err := cleanDrivePath(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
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
	defer s.upd.uploadDone()
	dest := proto.JoinRemote(dc.Remote, dir, name)
	cmd := rcloneCmd(r.Context(), dc, "rcat", dest, "--retries", "3", "--drive-chunk-size", "32M")
	cmd.Stdin = &uploadBody{r.Body, cmd}
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		writeErr(w, 400, "上传失败："+truncTailUTF8(msg, 400))
		return
	}
	invalidateStorage()
	writeJSON(w, 200, map[string]any{"ok": true, "path": path.Join(dir, name)})
}

func (s *Server) handleDriveMkdir(w http.ResponseWriter, r *http.Request) {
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
		writeErr(w, 400, "文件夹名称不合法")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if _, err := rcloneRun(ctx, dc, "mkdir", proto.JoinRemote(dc.Remote, dir, name)); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	invalidateStorage()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func copyName(name string, isDir bool) string {
	if isDir {
		return name + " (副本)"
	}
	for _, suf := range []string{".tar.zst.enc", ".tar.gz.enc", ".tar.zst", ".tar.gz"} {
		if strings.HasSuffix(strings.ToLower(name), suf) {
			return name[:len(name)-len(suf)] + " (副本)" + name[len(name)-len(suf):]
		}
	}
	ext := path.Ext(name)
	if ext != "" && ext != name {
		return name[:len(name)-len(ext)] + " (副本)" + ext
	}
	return name + " (副本)"
}

func (s *Server) handleDriveMove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		From  string `json:"from"`
		ToDir string `json:"to_dir"`
		Dir   bool   `json:"dir"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	from, err := cleanDrivePath(req.From)
	if err != nil || from == "" || from == trashFolder || strings.HasPrefix(from, trashFolder+"/") {
		writeErr(w, 400, "非法源路径")
		return
	}
	toDir, err := cleanDrivePath(req.ToDir)
	if err != nil || toDir == trashFolder || strings.HasPrefix(toDir, trashFolder+"/") {
		writeErr(w, 400, "非法目标路径")
		return
	}
	srcParent := path.Dir(from)
	if srcParent == "." {
		srcParent = ""
	}
	if srcParent == toDir {
		writeErr(w, 400, "已在目标文件夹中")
		return
	}
	if req.Dir && (toDir == from || strings.HasPrefix(toDir, from+"/")) {
		writeErr(w, 400, "不能将文件夹移动到自身或其子文件夹中")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	dstRel := path.Join(toDir, path.Base(from))
	src := proto.JoinRemote(dc.Remote, from)
	dst := proto.JoinRemote(dc.Remote, dstRel)
	if req.Dir {
		if _, err := rcloneRun(ctx, dc, "move", src, dst, "--delete-empty-src-dirs"); err != nil {
			writeErr(w, 400, "移动失败："+err.Error())
			return
		}
		rcloneRun(ctx, dc, "mkdir", dst)
		rcloneRun(ctx, dc, "rmdir", src)
	} else {
		if _, err := rcloneRun(ctx, dc, "moveto", src, dst); err != nil {
			writeErr(w, 400, "移动失败："+err.Error())
			return
		}
		if !strings.HasSuffix(from, ".sha256") {
			rcloneRun(ctx, dc, "moveto", src+".sha256", dst+".sha256")
		}
	}
	forgetEntry(from)
	invalidateStorage()
	writeJSON(w, 200, map[string]any{"ok": true, "path": dstRel})
}

func (s *Server) handleDriveCopy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		From  string `json:"from"`
		ToDir string `json:"to_dir"`
		Dir   bool   `json:"dir"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	from, err := cleanDrivePath(req.From)
	if err != nil || from == "" || from == trashFolder || strings.HasPrefix(from, trashFolder+"/") {
		writeErr(w, 400, "非法源路径")
		return
	}
	toDir, err := cleanDrivePath(req.ToDir)
	if err != nil || toDir == trashFolder || strings.HasPrefix(toDir, trashFolder+"/") {
		writeErr(w, 400, "非法目标路径")
		return
	}
	if req.Dir && (toDir == from || strings.HasPrefix(toDir, from+"/")) {
		writeErr(w, 400, "不能将文件夹复制到自身或其子文件夹中")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	srcParent := path.Dir(from)
	if srcParent == "." {
		srcParent = ""
	}
	name := path.Base(from)
	if srcParent == toDir {
		name = copyName(name, req.Dir)
	}
	dstRel := path.Join(toDir, name)
	src := proto.JoinRemote(dc.Remote, from)
	dst := proto.JoinRemote(dc.Remote, dstRel)
	if req.Dir {
		if _, err := rcloneRun(ctx, dc, "copy", src, dst); err != nil {
			writeErr(w, 400, "复制失败："+err.Error())
			return
		}
		rcloneRun(ctx, dc, "mkdir", dst)
	} else {
		if _, err := rcloneRun(ctx, dc, "copyto", src, dst); err != nil {
			writeErr(w, 400, "复制失败："+err.Error())
			return
		}
		if !strings.HasSuffix(from, ".sha256") {
			rcloneRun(ctx, dc, "copyto", src+".sha256", dst+".sha256")
		}
	}
	invalidateStorage()
	writeJSON(w, 200, map[string]any{"ok": true, "path": dstRel})
}
