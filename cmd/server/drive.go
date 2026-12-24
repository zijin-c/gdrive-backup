package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"gbackup/internal/proto"
)

// driveConf builds the rclone remote + credentials from settings. Caller must hold st.mu.
func (s *Server) driveConfLocked() (*proto.DriveConf, error) {
	if dev := os.Getenv("GB_DEV_REMOTE"); dev != "" {
		return &proto.DriveConf{Remote: dev}, nil
	}
	cfg := s.st.S.Settings
	if cfg.SAJSON == "" {
		return nil, errors.New("还没有配置 Google Drive 服务账号（设置 → Google Drive）")
	}
	if cfg.SharedDriveID == "" && cfg.Impersonate == "" {
		return nil, errors.New("服务账号需要配合「共享云端硬盘」或「模拟用户」使用，请在设置中填写其一")
	}
	params := ""
	if cfg.SharedDriveID != "" {
		params = ",team_drive=" + cfg.SharedDriveID
	}
	root := strings.Trim(cfg.RootFolder, "/")
	if root == "" {
		root = "GBackup"
	}
	e := map[string]string{
		"RCLONE_DRIVE_SERVICE_ACCOUNT_CREDENTIALS": cfg.SAJSON,
		"RCLONE_DRIVE_SCOPE":                       "drive",
	}
	if cfg.Impersonate != "" {
		e["RCLONE_DRIVE_IMPERSONATE"] = cfg.Impersonate
	}
	return &proto.DriveConf{Remote: ":drive" + params + ":" + root, Env: e}, nil
}

func (s *Server) driveConf() (*proto.DriveConf, error) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	return s.driveConfLocked()
}

func rcloneCmd(ctx context.Context, dc *proto.DriveConf, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, env("GB_RCLONE", "rclone"), args...)
	cmd.Env = append(os.Environ(), "RCLONE_CONFIG="+os.DevNull)
	for k, v := range dc.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	return cmd
}

func rcloneRun(ctx context.Context, dc *proto.DriveConf, args ...string) ([]byte, error) {
	if out, err, ok := tryRc(ctx, dc, args); ok {
		return out, err
	}
	if args[0] == "move" { // the resident rclone still knows the folders at their old place
		defer rcd.forget()
	}
	cmd := rcloneCmd(ctx, dc, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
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
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				msg = "连接 Google Drive 超时，请稍后重试"
			} else {
				msg = err.Error()
			}
		}
		if len(msg) > 600 {
			msg = truncTailUTF8(msg, 600)
		}
		return nil, errors.New(msg)
	}
	return out.Bytes(), nil
}

// streamFile sends a Drive file as the response body. When rclone fails halfway the connection is
// cut, so the browser reports a broken download instead of saving a truncated backup as complete.
func (s *Server) streamFile(w http.ResponseWriter, r *http.Request, dc *proto.DriveConf, rel string) {
	cmd := rcloneCmd(r.Context(), dc, "cat", proto.JoinRemote(dc.Remote, rel))
	out := &countingWriter{w: w}
	var errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = out, &errb
	err := cmd.Run()
	if err == nil {
		return
	}
	if out.n > 0 {
		panic(http.ErrAbortHandler)
	}
	for _, h := range []string{"Content-Disposition", "Cache-Control", "Content-Security-Policy"} {
		w.Header().Del(h)
	}
	msg := strings.TrimSpace(errb.String())
	if msg == "" {
		msg = err.Error()
	}
	writeErr(w, 502, truncTailUTF8(msg, 400))
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// uploadBody feeds an upload into rclone. If the source breaks off, rclone is killed before it sees
// the end of its input; otherwise it would store the partial file as if it were complete.
type uploadBody struct {
	r   io.Reader
	cmd *exec.Cmd
}

func (u *uploadBody) Read(p []byte) (int, error) {
	n, err := u.r.Read(p)
	if err != nil && err != io.EOF {
		u.cmd.Process.Kill()
	}
	return n, err
}

func truncTailUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	i := len(s) - maxBytes
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return s[i:]
}

func truncHeadUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	i := maxBytes
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i]
}

type Snapshot struct {
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	ModTime   time.Time `json:"mtime"`
	Encrypted bool      `json:"encrypted"`
}

func (s *Server) listSnapshots(ctx context.Context, folder string) ([]Snapshot, error) {
	dc, err := s.driveConf()
	if err != nil {
		return nil, err
	}
	out, err := rcloneRun(ctx, dc, "lsjson", "--files-only", proto.JoinRemote(dc.Remote, folder))
	if err != nil {
		if strings.Contains(err.Error(), "directory not found") {
			return []Snapshot{}, nil
		}
		return nil, err
	}
	var items []struct {
		Name    string
		Size    int64
		ModTime time.Time
	}
	if err := json.Unmarshal(out, &items); err != nil {
		return nil, err
	}
	snaps := []Snapshot{}
	for _, it := range items {
		if strings.HasSuffix(it.Name, ".sha256") || !strings.Contains(it.Name, ".tar") {
			continue
		}
		snaps = append(snaps, Snapshot{Name: it.Name, Size: it.Size, ModTime: it.ModTime, Encrypted: strings.HasSuffix(it.Name, ".enc")})
	}
	// newest first, by the timestamp in the name (the job may have been renamed)
	stamp := func(sn Snapshot) string {
		if _, t, ok := proto.ParseSnapshot(sn.Name); ok {
			return t
		}
		return sn.ModTime.Local().Format("20060102-150405")
	}
	sort.SliceStable(snaps, func(i, j int) bool { return stamp(snaps[i]) > stamp(snaps[j]) })
	return snaps, nil
}

func (s *Server) deleteSnapshot(ctx context.Context, folder, name string) error {
	dc, err := s.driveConf()
	if err != nil {
		return err
	}
	p := proto.JoinRemote(dc.Remote, folder, name)
	if _, err := rcloneRun(ctx, dc, "deletefile", p); err != nil {
		return err
	}
	rcloneRun(ctx, dc, "deletefile", p+".sha256")
	return nil
}

func (s *Server) testDrive(ctx context.Context) (map[string]any, error) {
	dc, err := s.driveConf()
	if err != nil {
		return nil, err
	}
	if _, err := rcloneRun(ctx, dc, "mkdir", dc.Remote); err != nil {
		return nil, err
	}
	probe := proto.JoinRemote(dc.Remote, ".gbackup-probe")
	cmd := rcloneCmd(ctx, dc, "rcat", probe)
	cmd.Stdin = strings.NewReader("ok " + time.Now().Format(time.RFC3339))
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("写入测试失败：%s", strings.TrimSpace(errb.String()))
	}
	rcloneRun(ctx, dc, "deletefile", probe)
	res := map[string]any{"ok": true, "remote": dc.Remote}
	if out, err := rcloneRun(ctx, dc, "about", "--json", dc.Remote); err == nil {
		var about map[string]any
		json.Unmarshal(out, &about)
		res["about"] = about
	}
	return res, nil
}

type DriveInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Server) listSharedDrives(ctx context.Context) ([]DriveInfo, error) {
	s.st.mu.Lock()
	cfg := s.st.S.Settings
	s.st.mu.Unlock()
	if cfg.SAJSON == "" {
		return nil, errors.New("请先上传服务账号 JSON")
	}
	dc := &proto.DriveConf{Remote: ":drive:", Env: map[string]string{
		"RCLONE_DRIVE_SERVICE_ACCOUNT_CREDENTIALS": cfg.SAJSON,
		"RCLONE_DRIVE_SCOPE":                       "drive",
	}}
	if cfg.Impersonate != "" {
		dc.Env["RCLONE_DRIVE_IMPERSONATE"] = cfg.Impersonate
	}
	out, err := rcloneRun(ctx, dc, "backend", "drives", ":drive:")
	if err != nil {
		return nil, err
	}
	var drives []DriveInfo
	if err := json.Unmarshal(out, &drives); err != nil {
		return nil, err
	}
	return drives, nil
}
