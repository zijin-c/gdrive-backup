package main

// Moving, copying, renaming and deleting on the drive. Nothing here overwrites a file for good: a
// taken name is reported to the browser, and what the user chooses to replace goes to the recycle bin.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"

	"gbackup/internal/proto"
)

type driveItem struct {
	Name  string
	Path  string
	Size  int64
	IsDir bool
}

// lookup returns nil if there is nothing at rel.
func lookup(ctx context.Context, dc *proto.DriveConf, rel string) (*driveItem, error) {
	var res struct{ Item *driveItem }
	err := rcd.call(ctx, dc, "operations/stat", map[string]any{"fs": dc.Remote, "remote": rel, "opt": map[string]bool{"noMimeType": true}}, &res)
	if err == nil {
		return res.Item, nil
	}
	out, err := rcloneRun(ctx, dc, "lsjson", proto.JoinRemote(dc.Remote, rel), "--stat", "--no-mimetype")
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return nil, nil
		}
		return nil, err
	}
	err = json.Unmarshal(out, &res.Item)
	return res.Item, err
}

func listNames(ctx context.Context, dc *proto.DriveConf, dir string) (map[string]bool, error) {
	names := map[string]bool{}
	out, err := rcloneRun(ctx, dc, "lsjson", "--no-mimetype", proto.JoinRemote(dc.Remote, dir))
	if err != nil {
		if strings.Contains(err.Error(), "directory not found") {
			return names, nil
		}
		return nil, err
	}
	var items []driveItem
	if err := json.Unmarshal(out, &items); err != nil {
		return nil, err
	}
	for _, it := range items {
		names[it.Name] = true
	}
	return names, nil
}

// splitName keeps endings like .tar.zst.enc in one piece.
func splitName(name string, dir bool) (base, ext string) {
	if dir {
		return name, ""
	}
	for _, suf := range []string{".tar.zst.enc", ".tar.gz.enc", ".tar.zst", ".tar.gz"} {
		if strings.HasSuffix(strings.ToLower(name), suf) && len(name) > len(suf) {
			return name[:len(name)-len(suf)], name[len(name)-len(suf):]
		}
	}
	if ext = path.Ext(name); ext != name {
		return name[:len(name)-len(ext)], ext
	}
	return name, ""
}

func copyName(name string, dir bool) string {
	base, ext := splitName(name, dir)
	return base + " (副本)" + ext
}

func freeName(taken map[string]bool, name string, dir bool) string {
	base, ext := splitName(name, dir)
	for i := 2; taken[name]; i++ {
		name = fmt.Sprintf("%s (%d)%s", base, i, ext)
	}
	return name
}

func parentDir(p string) string {
	if d := path.Dir(p); d != "." {
		return d
	}
	return ""
}

func validName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\`)
}

// userPath accepts paths of the drive, but not of the recycle bin.
func userPath(p string) (string, bool) {
	p, err := cleanDrivePath(p)
	return p, err == nil && p != trashFolder && !strings.HasPrefix(p, trashFolder+"/")
}

// ---------- recycle bin ----------

func (s *Server) addTrash(items ...*TrashItem) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	now := time.Now()
	for _, it := range items {
		it.DeletedAt, it.ExpiresAt = now, now.AddDate(0, 0, s.trashDaysLocked())
		s.st.S.Trash = append(s.st.S.Trash, it)
	}
	s.st.Save()
}

func (s *Server) dropTrash(id string) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	kept := []*TrashItem{}
	for _, it := range s.st.S.Trash {
		if it.ID != id {
			kept = append(kept, it)
		}
	}
	s.st.S.Trash = kept
	s.st.Save()
}

func (s *Server) trashItem(id string) *TrashItem {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	for _, it := range s.st.S.Trash {
		if it.ID == id {
			c := *it
			return &c
		}
	}
	return nil
}

func (s *Server) toTrash(ctx context.Context, dc *proto.DriveConf, p string, dir bool, size int64) (*TrashItem, error) {
	it := &TrashItem{ID: newID(6), OrigPath: p, Name: path.Base(p), Dir: dir, Size: max(size, 0)}
	it.TrashPath = path.Join(trashFolder, it.ID, it.Name)
	src, dst := proto.JoinRemote(dc.Remote, p), proto.JoinRemote(dc.Remote, it.TrashPath)
	if dir {
		if _, err := rcloneRun(ctx, dc, "move", src, dst); err != nil {
			return nil, err
		}
	} else {
		if _, err := rcloneRun(ctx, dc, "moveto", src, dst); err != nil {
			return nil, err
		}
		if !strings.HasSuffix(p, ".sha256") {
			rcloneRun(ctx, dc, "moveto", src+".sha256", dst+".sha256")
		}
	}
	forgetEntry(p)
	s.addTrash(it)
	return it, nil
}

// purgeItem deletes an item for good. Files replaced by one upload share a folder in the bin.
func (s *Server) purgeItem(ctx context.Context, dc *proto.DriveConf, it *TrashItem) error {
	wrapper := path.Dir(it.TrashPath)
	if path.Dir(wrapper) != trashFolder { // never the whole bin
		return purgeTrash(ctx, dc, it.ID)
	}
	shared := false
	s.st.mu.Lock()
	for _, o := range s.st.S.Trash {
		shared = shared || o.ID != it.ID && path.Dir(o.TrashPath) == wrapper
	}
	s.st.mu.Unlock()
	if !shared {
		return purgeTrash(ctx, dc, path.Base(wrapper))
	}
	at := proto.JoinRemote(dc.Remote, it.TrashPath)
	verb := "deletefile"
	if it.Dir {
		verb = "purge"
	}
	if _, err := rcloneRun(ctx, dc, verb, at); err != nil && !strings.Contains(err.Error(), "not found") {
		return err
	}
	return nil
}

// adoptReplaced lists what rclone's --backup-dir has put into the bin, one item for each file or
// folder of the target.
func (s *Server) adoptReplaced(ctx context.Context, dc *proto.DriveConf, id, dir string) {
	out, err := rcloneRun(ctx, dc, "lsjson", "-R", "--files-only", "--no-mimetype", proto.JoinRemote(dc.Remote, trashFolder, id))
	var files []driveItem
	if err != nil || json.Unmarshal(out, &files) != nil {
		return // nothing was replaced
	}
	byName := map[string]*TrashItem{}
	var items []*TrashItem
	for _, f := range files {
		top, _, inside := strings.Cut(f.Path, "/")
		it := byName[top]
		if it == nil {
			it = &TrashItem{ID: newID(6), OrigPath: path.Join(dir, top), TrashPath: path.Join(trashFolder, id, top), Name: top, Dir: inside, Replaced: true}
			byName[top] = it
			items = append(items, it)
		}
		it.Size += max(f.Size, 0)
	}
	if len(items) > 0 {
		s.addTrash(items...)
	}
}

// ---------- taken names ----------

type takenError struct {
	item  *driveItem
	merge bool
}

func (e *takenError) Error() string {
	if e.item.IsDir {
		return "这里已经有同名文件夹「" + e.item.Name + "」"
	}
	return "这里已经有同名文件「" + e.item.Name + "」"
}

// landing is where something can go once a taken name has been dealt with.
type landing struct {
	path   string
	args   []string // for rclone copy and move
	finish func(ok bool)
}

// land prepares a place at dst for the file or folder from. policy is what the user has chosen:
// "replace" (folders are merged), "keep" for both, or nothing yet.
func (s *Server) land(ctx context.Context, dc *proto.DriveConf, from, dst string, dir bool, policy string) (*landing, error) {
	l := &landing{path: dst, finish: func(bool) {}}
	old, err := lookup(ctx, dc, dst)
	if err != nil || old == nil {
		return l, err
	}
	old.Name = path.Base(dst)
	switch {
	case policy == "keep":
		names, err := listNames(ctx, dc, parentDir(dst))
		if err != nil {
			return nil, err
		}
		names[old.Name] = true
		l.path = path.Join(parentDir(dst), freeName(names, old.Name, dir))
	case policy != "replace":
		return nil, &takenError{old, dir && old.IsDir}
	case strings.HasPrefix(from, dst+"/"):
		return nil, errors.New("它就在这个同名文件夹里面，不能替换，请选择两个都保留")
	case dir && old.IsDir:
		id := newID(6)
		l.args = []string{"--backup-dir", proto.JoinRemote(dc.Remote, trashFolder, id, old.Name)}
		l.finish = func(bool) { // also after a failure: some files may have been replaced already
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			s.adoptReplaced(ctx, dc, id, parentDir(dst))
		}
	default:
		it, err := s.toTrash(ctx, dc, dst, old.IsDir, old.Size)
		if err != nil {
			return nil, err
		}
		l.finish = func(ok bool) {
			if ok {
				s.st.mu.Lock()
				it.Replaced = true
				s.st.Save()
				s.st.mu.Unlock()
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if s.relocate(ctx, dc, it.TrashPath, dst, it.Dir, false) == nil {
				s.dropTrash(it.ID)
				purgeTrash(ctx, dc, it.ID)
			}
		}
	}
	return l, nil
}

// relocate moves or copies without looking at what is at dst.
func (s *Server) relocate(ctx context.Context, dc *proto.DriveConf, from, to string, dir, cp bool, args ...string) error {
	src, dst := proto.JoinRemote(dc.Remote, from), proto.JoinRemote(dc.Remote, to)
	verb := "move"
	if cp {
		verb = "copy"
	}
	if !dir {
		if _, err := rcloneRun(ctx, dc, verb+"to", src, dst); err != nil {
			return err
		}
		if !strings.HasSuffix(from, ".sha256") {
			rcloneRun(ctx, dc, verb+"to", src+".sha256", dst+".sha256")
		}
		return nil
	}
	args = append([]string{verb, src, dst, "--create-empty-src-dirs"}, args...)
	if !cp {
		args = append(args, "--delete-empty-src-dirs")
	}
	if _, err := rcloneRun(ctx, dc, args...); err != nil {
		return err
	}
	rcloneRun(ctx, dc, "mkdir", dst)
	if !cp {
		rcloneRun(ctx, dc, "rmdir", src)
	}
	return nil
}

// transfer does the whole job for a request and answers it.
func (s *Server) transfer(w http.ResponseWriter, r *http.Request, dc *proto.DriveConf, from, dst string, dir, cp bool, policy, what string) (string, bool) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	l, err := s.land(ctx, dc, from, dst, dir, policy)
	if err == nil {
		err = s.relocate(ctx, dc, from, l.path, dir, cp, l.args...)
		l.finish(err == nil)
		if !cp && err == nil {
			forgetEntry(from)
		}
		invalidateStorage()
	}
	var taken *takenError
	if errors.As(err, &taken) {
		writeJSON(w, 409, map[string]any{"error": taken.Error(), "conflict": true, "merge": taken.merge, "existing_dir": taken.item.IsDir})
		return "", false
	}
	if err != nil {
		writeErr(w, 400, what+"失败："+err.Error())
		return "", false
	}
	return l.path, true
}

// ---------- requests ----------

type fileOp struct {
	Path       string `json:"path"`
	From       string `json:"from"`
	ToDir      string `json:"to_dir"`
	Name       string `json:"name"`
	Dir        bool   `json:"dir"`
	Size       int64  `json:"size"`
	OnConflict string `json:"on_conflict"`
}

func (s *Server) handleDriveDelete(w http.ResponseWriter, r *http.Request) {
	var req fileOp
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	p, ok := userPath(req.Path)
	if !ok || p == "" {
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
	it, err := s.toTrash(ctx, dc, p, req.Dir, req.Size)
	if err != nil {
		writeErr(w, 400, "移入回收站失败："+err.Error())
		return
	}
	invalidateStorage()
	s.st.mu.Lock()
	days := s.trashDaysLocked()
	s.st.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true, "id": it.ID, "trash_days": days})
}

func (s *Server) handleDriveMove(w http.ResponseWriter, r *http.Request) { s.moveOrCopy(w, r, false) }
func (s *Server) handleDriveCopy(w http.ResponseWriter, r *http.Request) { s.moveOrCopy(w, r, true) }

func (s *Server) moveOrCopy(w http.ResponseWriter, r *http.Request, cp bool) {
	var req fileOp
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	what := "移动"
	if cp {
		what = "复制"
	}
	from, ok := userPath(req.From)
	if !ok || from == "" {
		writeErr(w, 400, "非法源路径")
		return
	}
	toDir, ok := userPath(req.ToDir)
	if !ok {
		writeErr(w, 400, "非法目标路径")
		return
	}
	if req.Dir && (toDir == from || strings.HasPrefix(toDir, from+"/")) {
		writeErr(w, 400, "不能将文件夹"+what+"到自身或其子文件夹中")
		return
	}
	name := path.Base(from)
	if parentDir(from) == toDir {
		if !cp {
			writeErr(w, 400, "已在目标文件夹中")
			return
		}
		name = copyName(name, req.Dir)
		req.OnConflict = "keep"
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	if p, ok := s.transfer(w, r, dc, from, path.Join(toDir, name), req.Dir, cp, req.OnConflict, what); ok {
		writeJSON(w, 200, map[string]any{"ok": true, "path": p})
	}
}

func (s *Server) handleDriveRename(w http.ResponseWriter, r *http.Request) {
	var req fileOp
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	from, ok := userPath(req.Path)
	name := strings.TrimSpace(req.Name)
	dst := path.Join(parentDir(from), name)
	if !ok || from == "" || !validName(name) || dst == trashFolder {
		writeErr(w, 400, "名称不合法")
		return
	}
	if dst == from {
		writeJSON(w, 200, map[string]any{"ok": true, "path": from})
		return
	}
	if req.Dir {
		e := driveEntry{Name: path.Base(from), Path: from, Dir: true}
		agents, jobs := s.folderLabels()
		s.decorate(&e, agents, jobs)
		used := e.AgentID != "" || e.JobID != ""
		for _, m := range []map[string][2]string{agents, jobs} {
			for p := range m {
				used = used || strings.HasPrefix(p, from+"/")
			}
		}
		if used {
			writeErr(w, 400, "这个文件夹由备份任务使用，改名后任务会找不到旧快照。请到服务器或任务页面修改名称")
			return
		}
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	if p, ok := s.transfer(w, r, dc, from, dst, req.Dir, false, req.OnConflict, "重命名"); ok {
		writeJSON(w, 200, map[string]any{"ok": true, "path": p})
	}
}

func (s *Server) handleRestoreTrash(w http.ResponseWriter, r *http.Request) {
	var req fileOp
	readJSON(r, &req) // optional
	it := s.trashItem(r.PathValue("id"))
	if it == nil {
		writeErr(w, 404, "回收站中找不到该项目")
		return
	}
	if path.Dir(path.Dir(it.TrashPath)) != trashFolder || it.OrigPath == "" {
		writeErr(w, 400, "这个项目的记录不完整，无法恢复")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	p, ok := s.transfer(w, r, dc, it.TrashPath, it.OrigPath, it.Dir, false, req.OnConflict, "恢复")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	s.purgeItem(ctx, dc, it) // the empty folder around it
	s.dropTrash(it.ID)
	writeJSON(w, 200, map[string]any{"ok": true, "path": p})
}

func (s *Server) handleDeleteTrash(w http.ResponseWriter, r *http.Request) {
	it := s.trashItem(r.PathValue("id"))
	if it == nil {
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
	if err := s.purgeItem(ctx, dc, it); err != nil {
		writeErr(w, 400, "删除失败："+err.Error())
		return
	}
	s.dropTrash(it.ID)
	invalidateStorage()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// uploadTarget says where to store an upload. If the name is taken, the new file is stored aside
// first: the old one stays until the new one is complete, and then goes to the recycle bin.
func (s *Server) uploadTarget(ctx context.Context, dc *proto.DriveConf, rel string) (at string, done func(error) error, err error) {
	old, err := lookup(ctx, dc, rel)
	if err != nil {
		return "", nil, err
	}
	if old == nil {
		return rel, func(err error) error { return err }, nil
	}
	if old.IsDir {
		return "", nil, errors.New("这里已经有同名文件夹")
	}
	id := "new-" + newID(6)
	at = path.Join(trashFolder, id, path.Base(rel))
	return at, func(err error) error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if err == nil {
			var l *landing
			if l, err = s.land(ctx, dc, at, rel, false, "replace"); err == nil {
				err = s.relocate(ctx, dc, at, rel, false, false)
				l.finish(err == nil)
			}
		}
		purgeTrash(ctx, dc, id)
		return err
	}, nil
}
