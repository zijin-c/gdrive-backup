package main

// A resident rclone for short operations. A fresh rclone signs in to Google and looks up the root
// folder before it does anything, which takes longer than most operations themselves.
//
// It is only a shortcut: whatever it can't do is left to a process of its own, as are uploads and
// downloads, so that one transfer can't take the others down with it.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"gbackup/internal/proto"
)

const (
	rcIdle  = 10 * time.Minute // without work it ends and gives its memory back
	rcRetry = time.Minute      // after it failed to start
	// rclone remembers folder IDs. Folders can also be moved on Google's own pages, so it has to
	// look again now and then.
	rcForget = 2 * time.Minute
)

type rcDaemon struct {
	mu      sync.Mutex
	key     string // remote and credentials it was started with
	cmd     *exec.Cmd
	exited  chan struct{}
	base    string
	pass    string
	busy    int
	last    time.Time
	cleared time.Time
	pause   time.Time // don't try to start before
}

var (
	rcd      rcDaemon
	rcClient = &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 8, IdleConnTimeout: time.Minute}}
	errNoRc  = errors.New("no resident rclone")
)

func (d *rcDaemon) stopLocked() {
	if d.cmd != nil {
		d.cmd.Process.Kill()
		<-d.exited
		d.cmd = nil
	}
}

// stop ends the daemon, and keeps it from coming back while the panel is being replaced.
func (d *rcDaemon) stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stopLocked()
	d.pause = time.Now().Add(rcRetry)
}

// use returns a request function for a running daemon. release has to be called afterwards.
func (d *rcDaemon) use(dc *proto.DriveConf) (send func(*http.Request) (*http.Response, error), base string, release func(), err error) {
	if env("GB_RCLONE_DAEMON", "on") == "off" {
		return nil, "", nil, errNoRc
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cmd != nil {
		select {
		case <-d.exited:
			d.cmd = nil
		default:
		}
	}
	keys := make([]string, 0, len(dc.Env)+1)
	for k, v := range dc.Env {
		keys = append(keys, k+"="+v)
	}
	sort.Strings(keys)
	key := strings.Join(append(keys, dc.Remote), "\n")
	if d.cmd == nil || d.key != key {
		if time.Now().Before(d.pause) {
			return nil, "", nil, errNoRc
		}
		d.stopLocked()
		d.key = key
		if err := d.startLocked(dc); err != nil {
			d.pause = time.Now().Add(rcRetry)
			log.Printf("常驻 rclone 没有启动，改用单次运行：%v", err)
			return nil, "", nil, errNoRc
		}
	}
	d.busy++
	d.last = time.Now()
	pass := d.pass
	send = func(r *http.Request) (*http.Response, error) {
		r.SetBasicAuth("gbackup", pass)
		return rcClient.Do(r)
	}
	if time.Since(d.cleared) > rcForget {
		d.cleared = time.Now()
		if r, err := http.NewRequest("POST", d.base+"/fscache/clear", nil); err == nil {
			if resp, err := send(r); err == nil {
				resp.Body.Close()
			}
		}
	}
	return send, d.base, func() {
		d.mu.Lock()
		d.busy--
		d.last = time.Now()
		d.mu.Unlock()
	}, nil
}

func (d *rcDaemon) startLocked(dc *proto.DriveConf) error {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	addr := l.Addr().String()
	l.Close()
	d.pass = newID(24)
	cmd := rcloneCmd(context.Background(), dc, "rcd", "--rc-addr", addr, "--rc-serve", "--buffer-size", "1M", "--log-level", "ERROR")
	cmd.Env = append(cmd.Env, "RCLONE_RC_USER=gbackup", "RCLONE_RC_PASS="+d.pass) // not visible in the process list
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()
	d.cmd, d.exited, d.base, d.cleared = cmd, exited, "http://"+addr, time.Now()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		select {
		case <-exited:
			d.cmd = nil
			return errors.New("rclone rcd ended at once")
		case <-time.After(50 * time.Millisecond):
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		r, _ := http.NewRequestWithContext(ctx, "POST", d.base+"/rc/noopauth", nil)
		r.SetBasicAuth("gbackup", d.pass)
		resp, err := rcClient.Do(r)
		if err == nil {
			resp.Body.Close()
		}
		cancel()
		if err == nil && resp.StatusCode == 200 {
			go d.watch(cmd)
			return nil
		}
	}
	d.stopLocked()
	return errors.New("rclone rcd did not answer")
}

// watch ends the daemon once nobody has needed it for a while.
func (d *rcDaemon) watch(cmd *exec.Cmd) {
	for {
		time.Sleep(time.Minute)
		d.mu.Lock()
		if d.cmd != cmd {
			d.mu.Unlock()
			return
		}
		if d.busy == 0 && time.Since(d.last) > rcIdle {
			d.stopLocked()
		}
		d.mu.Unlock()
	}
}

// forget makes the daemon look up folders again, after another process has moved some.
func (d *rcDaemon) forget() {
	d.mu.Lock()
	d.cleared = time.Time{}
	d.mu.Unlock()
}

func (d *rcDaemon) call(ctx context.Context, dc *proto.DriveConf, method string, in map[string]any, out any) error {
	send, base, release, err := d.use(dc)
	if err != nil {
		return err
	}
	defer release()
	body, _ := json.Marshal(in)
	r, err := http.NewRequestWithContext(ctx, "POST", base+"/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	resp, err := send(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		var e struct{ Error string }
		json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return errors.New(e.Error)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// open reads a file. Only for small jobs like thumbnails.
func (d *rcDaemon) open(ctx context.Context, dc *proto.DriveConf, rel string) (io.ReadCloser, error) {
	send, base, release, err := d.use(dc)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(rel, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	r, err := http.NewRequestWithContext(ctx, "GET", base+"/"+url.PathEscape("["+dc.Remote+"]")+"/"+strings.Join(parts, "/"), nil)
	if err != nil {
		release()
		return nil, err
	}
	resp, err := send(r)
	if err != nil {
		release()
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		release()
		return nil, fmt.Errorf("rclone: %s", resp.Status)
	}
	return &rcBody{resp.Body, sync.OnceFunc(release)}, nil
}

type rcBody struct {
	io.ReadCloser
	release func()
}

func (b *rcBody) Close() error {
	defer b.release()
	return b.ReadCloser.Close()
}

// tryRc runs an rclone command line on the daemon. ok is false when it has to run on its own:
// because the daemon doesn't take this command, or because it failed there. Failing commands are
// repeated, as rclone does by itself; the daemon may also have relied on an outdated folder ID.
func tryRc(ctx context.Context, dc *proto.DriveConf, args []string) (out []byte, err error, ok bool) {
	var paths []string
	flags := map[string]bool{}
	for _, a := range args[1:] {
		if strings.HasPrefix(a, "-") {
			flags[a] = true
		} else if a == dc.Remote {
			paths = append(paths, "")
		} else if rel, found := strings.CutPrefix(a, proto.JoinRemote(dc.Remote, "x")[:len(proto.JoinRemote(dc.Remote, "x"))-1]); found {
			paths = append(paths, rel)
		} else {
			return nil, nil, false
		}
	}
	one := func(method string) error {
		return rcd.call(ctx, dc, "operations/"+method, map[string]any{"fs": dc.Remote, "remote": paths[0]}, nil)
	}
	switch cmd := args[0]; {
	case cmd == "lsjson" && len(paths) == 1:
		opt := map[string]bool{}
		for f := range flags {
			name, known := map[string]string{"-R": "recurse", "--files-only": "filesOnly", "--no-mimetype": "noMimeType", "--stat": ""}[f]
			if !known {
				return nil, nil, false
			}
			if name != "" {
				opt[name] = true
			}
		}
		if opt["recurse"] && paths[0] != "" {
			return nil, nil, false // "Path" would be relative to the root instead of this folder
		}
		var res struct{ List, Item json.RawMessage }
		method := "operations/list"
		if flags["--stat"] {
			method = "operations/stat"
		}
		err = rcd.call(ctx, dc, method, map[string]any{"fs": dc.Remote, "remote": paths[0], "opt": opt}, &res)
		if out = res.List; flags["--stat"] {
			out = res.Item
		}
		if err == nil && (len(out) == 0 || string(out) == "null") {
			return nil, nil, false // let rclone itself say what is wrong
		}
	case cmd == "about" && len(paths) == 1 && len(flags) == 1 && flags["--json"]:
		var res json.RawMessage
		err = rcd.call(ctx, dc, "operations/about", map[string]any{"fs": dc.Remote}, &res)
		out = res
	case (cmd == "mkdir" || cmd == "rmdir" || cmd == "purge" || cmd == "deletefile") && len(paths) == 1 && len(flags) == 0:
		err = one(cmd)
	case (cmd == "moveto" || cmd == "copyto") && len(paths) == 2 && len(flags) == 0:
		err = rcd.call(ctx, dc, "operations/"+strings.TrimSuffix(cmd, "to")+"file", map[string]any{
			"srcFs": dc.Remote, "srcRemote": paths[0], "dstFs": dc.Remote, "dstRemote": paths[1],
		}, nil)
		if err != nil && strings.HasSuffix(paths[0], ".sha256") && strings.Contains(err.Error(), "not found") {
			return nil, err, true // most files have no checksum next to them
		}
	default:
		return nil, nil, false
	}
	if err == nil {
		return out, nil, true
	}
	if ctx.Err() != nil {
		return nil, nil, false // reported by the caller
	}
	if !errors.Is(err, errNoRc) {
		rcd.forget()
	}
	return nil, nil, false
}
