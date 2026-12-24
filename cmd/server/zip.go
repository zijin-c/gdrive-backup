package main

// Several files or whole folders as one ZIP, written while it is being downloaded.

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"gbackup/internal/proto"
)

const (
	zipMaxFiles = 20000
	zipSmall    = 2 << 20 // smaller files are read ahead
	zipAhead    = 5
	zipKeep     = 10 * time.Minute
)

type zipEntry struct {
	path, name string // on the drive, in the archive
	size       int64
	dir        bool
	mtime      time.Time
}

type zipJob struct {
	name    string
	entries []zipEntry
	at      time.Time
}

var (
	zipsMu   sync.Mutex
	zips     = map[string]*zipJob{}
	zipSlots = make(chan struct{}, 2)
)

// handleDriveZip collects the files first, so that problems show up before the download starts.
func (s *Server) handleDriveZip(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Items []struct {
			Path string `json:"path"`
			Dir  bool   `json:"dir"`
		} `json:"items"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if len(req.Items) == 0 || len(req.Items) > 1000 {
		writeErr(w, 400, "请选择 1 到 1000 个项目")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	job := &zipJob{name: "GBackup-" + time.Now().Format("20060102-150405") + ".zip", at: time.Now()}
	taken := map[string]bool{}
	for _, it := range req.Items {
		p, ok := userPath(it.Path)
		if !ok || p == "" {
			writeErr(w, 400, "非法路径")
			return
		}
		top := freeName(taken, path.Base(p), it.Dir)
		taken[top] = true
		if !it.Dir {
			st, err := statDriveFile(ctx, dc, p)
			if err != nil {
				writeErr(w, 502, path.Base(p)+"："+err.Error())
				return
			}
			job.entries = append(job.entries, zipEntry{path: p, name: top, size: st.Size, mtime: st.ModTime})
			continue
		}
		if len(req.Items) == 1 {
			job.name = top + ".zip"
		}
		out, err := rcloneRun(ctx, dc, "lsjson", "-R", "--no-mimetype", proto.JoinRemote(dc.Remote, p))
		var list []struct {
			Path    string
			Size    int64
			IsDir   bool
			ModTime time.Time
		}
		if err == nil {
			err = json.Unmarshal(out, &list)
		}
		if err != nil {
			writeErr(w, 502, "读取文件夹失败："+err.Error())
			return
		}
		job.entries = append(job.entries, zipEntry{name: top + "/", dir: true, mtime: time.Now()})
		for _, e := range list {
			z := zipEntry{path: path.Join(p, e.Path), name: top + "/" + e.Path, size: e.Size, dir: e.IsDir, mtime: e.ModTime}
			if e.IsDir {
				z.name += "/"
			}
			job.entries = append(job.entries, z)
		}
		if len(job.entries) > zipMaxFiles {
			writeErr(w, 400, "文件太多，一次最多打包 20000 个")
			return
		}
	}
	var total int64
	files := 0
	for _, e := range job.entries {
		if !e.dir {
			files++
			total += max(e.size, 0)
		}
	}
	id := newID(16)
	zipsMu.Lock()
	for k, v := range zips {
		if time.Since(v.at) > zipKeep {
			delete(zips, k)
		}
	}
	zips[id] = job
	zipsMu.Unlock()
	writeJSON(w, 200, map[string]any{"id": id, "name": job.name, "files": files, "size": total})
}

func (s *Server) handleDriveZipDownload(w http.ResponseWriter, r *http.Request) {
	zipsMu.Lock()
	job := zips[r.PathValue("id")]
	zipsMu.Unlock()
	if job == nil {
		writeErr(w, 404, "打包任务已过期，请重新选择文件下载")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	select {
	case zipSlots <- struct{}{}:
		defer func() { <-zipSlots }()
	default:
		writeErr(w, 503, "已有两个打包下载正在进行，请稍后再试")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(job.name))
	w.Header().Set("Cache-Control", "no-store, no-transform")
	if err := writeZip(r.Context(), w, dc, job.entries); err != nil {
		panic(http.ErrAbortHandler) // the browser has to see that the archive is incomplete
	}
}

type zipFetch struct {
	zipEntry
	data []byte
	err  error
	done chan struct{} // nil for large files, they are read when it's their turn
}

func writeZip(ctx context.Context, w io.Writer, dc *proto.DriveConf, entries []zipEntry) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	queue := make(chan *zipFetch, zipAhead)
	go func() {
		defer close(queue)
		for _, e := range entries {
			f := &zipFetch{zipEntry: e}
			if !e.dir && e.size >= 0 && e.size <= zipSmall {
				f.done = make(chan struct{})
				go func() {
					defer close(f.done)
					for try := 0; try < 3 && ctx.Err() == nil; try++ {
						if f.data, f.err = readDriveFile(ctx, dc, e.path, e.size); f.err == nil {
							return
						}
						time.Sleep(time.Duration(try) * time.Second)
					}
				}()
			}
			select {
			case queue <- f:
			case <-ctx.Done():
				return
			}
		}
	}()
	z := zip.NewWriter(w)
	for f := range queue {
		h := &zip.FileHeader{Name: strings.TrimPrefix(f.name, "/"), Modified: f.mtime.Local()} // stored: photos and backups don't get smaller
		out, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		switch {
		case f.dir:
		case f.done != nil:
			<-f.done
			if err = f.err; err == nil {
				_, err = out.Write(f.data)
			}
		case f.size < 0: // unknown until it is read
			var in io.ReadCloser
			if in, err = openDriveFile(ctx, dc, f.path); err == nil {
				_, err = io.Copy(out, in)
				in.Close()
			}
		default:
			in := &driveReader{ctx: ctx, dc: dc, file: proto.JoinRemote(dc.Remote, f.path), size: f.size, end: f.size}
			_, err = io.Copy(out, in)
			in.Close()
		}
		if err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return z.Close()
}

func readDriveFile(ctx context.Context, dc *proto.DriveConf, rel string, size int64) ([]byte, error) {
	if size == 0 {
		return nil, nil
	}
	in, err := openDriveFile(ctx, dc, rel)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	b, err := io.ReadAll(io.LimitReader(in, size+1))
	if err == nil && int64(len(b)) != size {
		err = errors.New("文件在下载期间被修改了")
	}
	return b, err
}
