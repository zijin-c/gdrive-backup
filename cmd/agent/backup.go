package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gbackup/internal/proto"
)

// ---------- helpers ----------

func humanBytes(n int64) string {
	const u = 1024
	if n < u {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(u), 0
	for v := n / u; v >= u; v /= u {
		div *= u
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// lineWriter forwards a process' stderr to the run log, line by line.
type lineWriter struct {
	lg       *RunLog
	prefix   string
	buf      []byte
	n        int
	unreadab int // "Cannot stat/open" warnings from tar
	mu       sync.Mutex
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := strings.IndexByte(string(w.buf), '\n')
		if i < 0 {
			break
		}
		line := strings.TrimRight(string(w.buf[:i]), "\r")
		w.buf = w.buf[i+1:]
		w.emit(line)
	}
	if len(w.buf) > 8192 {
		w.emit(string(w.buf))
		w.buf = nil
	}
	return len(p), nil
}

func (w *lineWriter) emit(line string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.Contains(line, "Removing leading") {
		return
	}
	if strings.Contains(line, "Cannot stat") || strings.Contains(line, "Cannot open") {
		w.unreadab++
	}
	w.n++
	if w.n == 300 {
		w.lg.Printf("%s …（输出过多，后续省略）", w.prefix)
	}
	if w.n >= 300 {
		return
	}
	w.lg.Printf("%s %s", w.prefix, line)
}

func (w *lineWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.buf) > 0 {
		w.emit(string(w.buf))
		w.buf = nil
	}
}

func runShell(ctx context.Context, lg *RunLog, label, script string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Hour)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", script)
	lw := &lineWriter{lg: lg, prefix: "[" + label + "]"}
	cmd.Stdout, cmd.Stderr = lw, lw
	err := cmd.Run()
	lw.Flush()
	if err != nil {
		return fmt.Errorf("%s 执行失败: %v", label, err)
	}
	return nil
}

func rcloneEnv(dc *proto.DriveConf, extra ...string) []string {
	e := append(os.Environ(), "RCLONE_CONFIG="+os.DevNull)
	for k, v := range dc.Env {
		e = append(e, k+"="+v)
	}
	return append(e, extra...)
}

func gentleCmd(low, useIO bool, name string, args ...string) *exec.Cmd {
	if !low || runtime.GOOS != "linux" {
		return exec.Command(name, args...)
	}
	var prefix []string
	if useIO {
		if _, err := exec.LookPath("ionice"); err == nil {
			prefix = append(prefix, "ionice", "-c", "3")
		}
	}
	if _, err := exec.LookPath("nice"); err == nil {
		prefix = append(prefix, "nice", "-n", "19")
	}
	if len(prefix) == 0 {
		return exec.Command(name, args...)
	}
	full := append(prefix[1:], name)
	full = append(full, args...)
	return exec.Command(prefix[0], full...)
}

func rclone(dc *proto.DriveConf, args ...string) *exec.Cmd {
	cmd := exec.Command("rclone", args...)
	cmd.Env = rcloneEnv(dc)
	return cmd
}

func rcloneOutput(dc *proto.DriveConf, args ...string) ([]byte, error) {
	cmd := rclone(dc, args...)
	var errb strings.Builder
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("rclone %s: %s", args[0], strings.TrimSpace(errb.String()))
	}
	return out, nil
}

var gnuTar = sync.OnceValue(func() bool {
	out, _ := exec.Command("tar", "--version").Output()
	return strings.Contains(string(out), "GNU")
})

// ---------- pipeline ----------

type stage struct {
	name string
	cmd  *exec.Cmd
	ok   []int // acceptable non-zero exit codes
	lw   *lineWriter
}

// runPipeline connects the stages with pipes. Between stage[tap] and stage[tap+1]
// data flows through Go so we can count bytes and hash them.
func runPipeline(lg *RunLog, stages []*stage, tap int, h hash.Hash) (int64, error) {
	var parentClose []io.Closer
	var tapR, tapW *os.File
	for i := 0; i < len(stages)-1; i++ {
		if i == tap {
			r1, w1, err := os.Pipe()
			if err != nil {
				return 0, err
			}
			r2, w2, err := os.Pipe()
			if err != nil {
				return 0, err
			}
			stages[i].cmd.Stdout = w1
			stages[i+1].cmd.Stdin = r2
			parentClose = append(parentClose, w1, r2)
			tapR, tapW = r1, w2
		} else {
			r, w, err := os.Pipe()
			if err != nil {
				return 0, err
			}
			stages[i].cmd.Stdout = w
			stages[i+1].cmd.Stdin = r
			parentClose = append(parentClose, w, r)
		}
	}
	for _, s := range stages {
		lw := &lineWriter{lg: lg, prefix: "[" + s.name + "]"}
		s.lw = lw
		s.cmd.Stderr = lw
		if s.cmd.Stdout == nil {
			s.cmd.Stdout = lw
		}
	}
	for i, s := range stages {
		if err := s.cmd.Start(); err != nil {
			for _, p := range stages[:i] {
				p.cmd.Process.Kill()
			}
			for _, c := range parentClose {
				c.Close()
			}
			if tapR != nil {
				tapR.Close()
			}
			if tapW != nil {
				tapW.Close()
			}
			return 0, fmt.Errorf("无法启动 %s: %v", s.name, err)
		}
	}
	for _, c := range parentClose {
		c.Close()
	}

	var total atomic.Int64
	stop := make(chan struct{})
	go func() { // progress reporter
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		last, lastLog := int64(0), time.Now()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				n := total.Load()
				lg.SetBytes(n)
				if time.Since(lastLog) >= 15*time.Second {
					speed := float64(n-last) / time.Since(lastLog).Seconds()
					lg.Printf("… 已传输 %s（%s/s）", humanBytes(n), humanBytes(int64(speed)))
					last, lastLog = n, time.Now()
				}
			}
		}
	}()

	var copyErr error
	if tapR != nil {
		dst := []io.Writer{tapW, countWriter{&total}}
		if h != nil {
			dst = append(dst, h)
		}
		_, copyErr = io.CopyBuffer(io.MultiWriter(dst...), tapR, make([]byte, 1<<20))
		tapW.Close()
		tapR.Close()
	}
	var errs []string
	for i := len(stages) - 1; i >= 0; i-- { // downstream failures usually cause upstream "broken pipe"
		s := stages[i]
		if err := s.cmd.Wait(); err != nil {
			s.lw.Flush()
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				code := ee.ExitCode()
				accepted := false
				for _, c := range s.ok {
					if c == code {
						accepted = true
					}
				}
				if accepted {
					continue
				}
			}
			errs = append(errs, fmt.Sprintf("%s: %v", s.name, err))
		} else {
			s.lw.Flush()
		}
	}
	close(stop)
	lg.SetBytes(total.Load())
	if len(errs) > 0 {
		return total.Load(), errors.New(strings.Join(errs, "; "))
	}
	if copyErr != nil {
		return total.Load(), copyErr
	}
	return total.Load(), nil
}

type countWriter struct{ n *atomic.Int64 }

func (c countWriter) Write(p []byte) (int, error) { c.n.Add(int64(len(p))); return len(p), nil }

// ---------- backup ----------

func dumpDatabases(ctx context.Context, job *proto.JobSpec, dir string, lg *RunLog) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	names := strings.Fields(job.DBNames)
	switch job.DBType {
	case "mysql":
		if len(names) == 0 {
			names = []string{"ALL"}
		}
		for _, db := range names {
			file := filepath.Join(dir, "mysql-"+proto.Slug(db)+".sql")
			target := shellQuote(db)
			if db == "ALL" {
				target = "--all-databases"
			}
			lg.Printf("导出 MySQL：%s", db)
			script := fmt.Sprintf("mysqldump %s --single-transaction --quick --routines --events --triggers %s > %s",
				job.DBArgs, target, shellQuote(file))
			if err := runShell(ctx, lg, "mysqldump", script); err != nil {
				return err
			}
		}
	case "postgres":
		if len(names) == 0 {
			names = []string{"ALL"}
		}
		for _, db := range names {
			var inner, file string
			if db == "ALL" {
				inner, file = "pg_dumpall "+job.DBArgs, filepath.Join(dir, "pg-all.sql")
			} else {
				inner, file = fmt.Sprintf("pg_dump %s -Fc %s", job.DBArgs, shellQuote(db)), filepath.Join(dir, "pg-"+proto.Slug(db)+".dump")
			}
			script := inner + " > " + shellQuote(file)
			if job.DBArgs == "" { // default: peer auth as the postgres user
				script = "su postgres -s /bin/sh -c " + shellQuote(inner) + " > " + shellQuote(file)
			}
			lg.Printf("导出 PostgreSQL：%s", db)
			if err := runShell(ctx, lg, "pg_dump", script); err != nil {
				return err
			}
		}
	case "custom":
		if strings.TrimSpace(job.DBArgs) == "" {
			return errors.New("自定义导出命令为空")
		}
		file := filepath.Join(dir, "custom-dump.sql")
		lg.Printf("执行自定义导出命令")
		if err := runShell(ctx, lg, "dump", "("+job.DBArgs+") > "+shellQuote(file)); err != nil {
			return err
		}
	default:
		return fmt.Errorf("不支持的数据库类型 %q", job.DBType)
	}
	if ents, _ := os.ReadDir(dir); len(ents) > 0 {
		var sz int64
		for _, e := range ents {
			if i, err := e.Info(); err == nil {
				sz += i.Size()
			}
		}
		lg.Printf("数据库导出完成，共 %d 个文件，%s", len(ents), humanBytes(sz))
	}
	return nil
}

// separateMounts lists disk-backed mount points that "tar --one-file-system /" skips and that the
// job neither includes nor excludes explicitly.
func separateMounts(mounts string, sources, excludes []string) []string {
	covered := append([]string{"/mnt", "/media", "/run", "/tmp", "/proc", "/sys", "/dev"}, excludes...)
	for _, s := range sources {
		if s != "/" {
			covered = append(covered, s)
		}
	}
	var out []string
next:
	for _, line := range strings.Split(mounts, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || f[1] == "/" || slices.Contains(out, f[1]) {
			continue
		}
		if f[2] == "squashfs" || !(strings.HasPrefix(f[0], "/dev/") || f[2] == "zfs") {
			continue
		}
		for _, c := range covered {
			if c = strings.TrimRight(c, "/"); c != "" && (f[1] == c || strings.HasPrefix(f[1], c+"/")) {
				continue next
			}
		}
		out = append(out, f[1])
	}
	return out
}

func runBackup(t proto.Task, lg *RunLog) (string, int64, error) {
	job, dc := t.Job, t.Drive
	if job == nil || dc == nil {
		return "", 0, errors.New("任务数据不完整")
	}
	if _, err := exec.LookPath("rclone"); err != nil {
		return "", 0, errors.New("这台服务器没有安装 rclone")
	}
	ctx := context.Background()
	lg.Printf("开始备份任务「%s」", job.Name)

	tmp, err := os.MkdirTemp("", "gbackup-")
	if err != nil {
		return "", 0, err
	}
	defer os.RemoveAll(tmp)

	if strings.TrimSpace(job.PreCmd) != "" {
		lg.Phase("pre")
		lg.Printf("执行备份前命令")
		if err := runShell(ctx, lg, "pre", job.PreCmd); err != nil {
			return "", 0, err
		}
	}

	var sources []string
	for _, p := range job.Paths {
		if _, err := os.Stat(p); err != nil {
			lg.Printf("⚠ 路径不存在，已跳过：%s", p)
			continue
		}
		if runtime.GOOS == "windows" {
			p = filepath.ToSlash(p) // MSYS tar treats backslashes as escapes
		}
		sources = append(sources, p)
	}
	hasDB := false
	if job.DBType != "" {
		lg.Phase("dump")
		if err := dumpDatabases(ctx, job, filepath.Join(tmp, "_databases"), lg); err != nil {
			return "", 0, err
		}
		hasDB = true
	}
	if len(sources) == 0 && !hasDB {
		return "", 0, errors.New("没有可备份的内容（所有路径都不存在）")
	}

	// tar
	hasRoot := false
	for _, s := range sources {
		if s == "/" {
			hasRoot = true
			break
		}
	}
	args := []string{"-cf", "-"}
	if gnuTar() {
		args = append(args, "--ignore-failed-read", "--warning=no-file-changed", "--warning=no-file-removed", "--warning=no-file-ignored")
		if hasRoot {
			args = append(args, "--one-file-system")
		}
		if runtime.GOOS == "windows" {
			args = append(args, "--force-local")
		}
	}
	seenEx := map[string]bool{}
	addEx := func(ex string) {
		if ex != "" && !seenEx[ex] {
			seenEx[ex] = true
			args = append(args, "--exclude="+ex)
		}
	}
	for _, ex := range job.Excludes {
		addEx(ex)
	}
	if hasRoot {
		// Always safeguard virtual/runtime filesystems and our own temp dir on rootfs snapshots.
		for _, sysEx := range []string{"/proc", "/sys", "/dev", "/run", "/tmp", "/mnt", "/media", "/lost+found", tmp} {
			addEx(sysEx)
		}
	}
	if hasRoot {
		if b, err := os.ReadFile("/proc/self/mounts"); err == nil {
			if m := separateMounts(string(b), sources, job.Excludes); len(m) > 0 {
				lg.Printf("⚠ 整机快照只包含根分区，以下独立分区没有备份：%s。需要的话请把它们加到备份路径", strings.Join(m, " "))
			}
		}
	}
	args = append(args, sources...)
	if hasDB {
		args = append(args, "-C", tmp, "_databases")
	}
	low := job.LowResource
	if low {
		lg.Printf("已启用低资源占用模式（单核低优先级 + 空闲磁盘 I/O + 低内存缓冲）")
	}
	stages := []*stage{{name: "tar", cmd: gentleCmd(low, true, "tar", args...), ok: []int{1}}}

	ext := ".tar"
	switch job.Compression {
	case "zstd":
		if _, err := exec.LookPath("zstd"); err == nil {
			zargs := []string{"-q", "-T0", "-6", "-c"}
			if low {
				zargs = []string{"-q", "-T1", "-1", "-c"}
			}
			stages = append(stages, &stage{name: "zstd", cmd: gentleCmd(low, false, "zstd", zargs...)})
			ext += ".zst"
			break
		}
		lg.Printf("⚠ 未安装 zstd，改用 gzip 压缩")
		fallthrough
	case "gzip":
		gz, lvl := "gzip", "-6"
		if low {
			lvl = "-1"
		} else if _, err := exec.LookPath("pigz"); err == nil {
			gz = "pigz"
		}
		stages = append(stages, &stage{name: gz, cmd: gentleCmd(low, false, gz, lvl, "-c")})
		ext += ".gz"
	}
	if job.Encrypt {
		if t.EncKey == "" {
			return "", 0, errors.New("任务要求加密，但面板没有下发加密密码")
		}
		if _, err := exec.LookPath("openssl"); err != nil {
			return "", 0, errors.New("启用了加密，但这台服务器没有安装 openssl")
		}
		enc := gentleCmd(low, false, "openssl", "enc", "-aes-256-cbc", "-salt", "-pbkdf2", "-iter", "100000", "-pass", "env:GB_ENC_KEY")
		enc.Env = append(os.Environ(), "GB_ENC_KEY="+t.EncKey)
		stages = append(stages, &stage{name: "openssl", cmd: enc})
		ext += ".enc"
	}

	name := fmt.Sprintf("%s-%s%s", proto.Slug(job.Name), time.Now().Format("20060102-150405"), ext)
	dest := proto.JoinRemote(dc.Remote, job.Folder, name)
	rcArgs := []string{"rcat", dest, "--retries", "5", "--low-level-retries", "20", "--drive-chunk-size", "64M"}
	if low {
		rcArgs = []string{"rcat", dest, "--retries", "5", "--low-level-retries", "20", "--drive-chunk-size", "8M", "--buffer-size", "4M", "--transfers", "1"}
	}
	if job.BwLimit != "" {
		rcArgs = append(rcArgs, "--bwlimit", job.BwLimit)
	}
	rc := gentleCmd(low, false, "rclone", rcArgs...)
	rc.Env = rcloneEnv(dc)
	stages = append(stages, &stage{name: "rclone", cmd: rc})

	names := make([]string, len(stages))
	for i, s := range stages {
		names[i] = s.name
	}
	lg.Phase("upload")
	lg.Printf("打包 %d 个路径 → %s", len(sources), name)
	lg.Printf("管道：%s", strings.Join(names, " | "))
	h := sha256.New()
	size, err := runPipeline(lg, stages, len(stages)-2, h)
	if err == nil && len(sources) > 0 && stages[0].lw.unreadab >= len(sources) && !hasDB {
		err = fmt.Errorf("tar 无法读取任何备份路径（%d 个警告），请检查路径和权限", stages[0].lw.unreadab)
	}
	if err != nil {
		rclone(dc, "deletefile", dest).Run() // don't leave a half file behind
		return "", size, err
	}
	if n := stages[0].lw.unreadab; n > 0 {
		lg.Printf("⚠ 有 %d 个文件或目录无法读取，已跳过（见上方 tar 输出）", n)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	lg.Printf("上传完成：%s，sha256 %s…", humanBytes(size), sum[:16])

	sc := rclone(dc, "rcat", dest+".sha256")
	sc.Stdin = strings.NewReader(sum + "  " + name + "\n")
	if err := sc.Run(); err != nil {
		lg.Printf("⚠ 校验文件上传失败：%v", err)
	}

	lg.Phase("prune")
	if err := prune(dc, job, name, lg); err != nil {
		lg.Printf("⚠ 清理旧备份失败：%v", err)
	}

	if strings.TrimSpace(job.PostCmd) != "" {
		lg.Phase("post")
		lg.Printf("执行备份后命令")
		if err := runShell(ctx, lg, "post", job.PostCmd); err != nil {
			return name, size, err
		}
	}
	return name, size, nil
}

// snapshotsToPrune picks the snapshots of this job beyond the newest KeepLast. Order comes from the
// timestamp, not the whole name, so renaming a job is safe; files of other jobs are never returned,
// and neither is current, the snapshot that was just uploaded.
func snapshotsToPrune(job *proto.JobSpec, current string, names []string) []string {
	if job.KeepLast <= 0 {
		return nil
	}
	mine := map[string]bool{}
	for _, p := range job.PrunePrefixes {
		mine[p] = true
	}
	if len(mine) == 0 { // older panel
		mine[proto.Slug(job.Name)] = true
	}
	type snap struct{ name, stamp string }
	var snaps []snap
	for _, n := range names {
		if prefix, stamp, ok := proto.ParseSnapshot(n); ok && mine[prefix] {
			snaps = append(snaps, snap{n, stamp})
		}
	}
	sort.Slice(snaps, func(i, j int) bool {
		if snaps[i].stamp != snaps[j].stamp {
			return snaps[i].stamp > snaps[j].stamp
		}
		return snaps[i].name > snaps[j].name
	})
	var drop []string
	for i, s := range snaps {
		if i >= job.KeepLast && s.name != current {
			drop = append(drop, s.name)
		}
	}
	return drop
}

func prune(dc *proto.DriveConf, job *proto.JobSpec, current string, lg *RunLog) error {
	if job.KeepLast <= 0 {
		return nil
	}
	out, err := rcloneOutput(dc, "lsjson", "--files-only", proto.JoinRemote(dc.Remote, job.Folder))
	if err != nil {
		return err
	}
	var items []struct{ Name string }
	if err := json.Unmarshal(out, &items); err != nil {
		return err
	}
	names := make([]string, 0, len(items))
	for _, it := range items {
		names = append(names, it.Name)
	}
	for _, n := range snapshotsToPrune(job, current, names) {
		p := proto.JoinRemote(dc.Remote, job.Folder, n)
		if err := rclone(dc, "deletefile", p).Run(); err != nil {
			lg.Printf("⚠ 删除 %s 失败", n)
			continue
		}
		rclone(dc, "deletefile", p+".sha256").Run()
		lg.Printf("🗑 已删除旧备份 %s（保留最近 %d 份）", n, job.KeepLast)
	}
	return nil
}

// ---------- restore ----------

func runRestore(t proto.Task, lg *RunLog) error {
	job, dc := t.Job, t.Drive
	if job == nil || dc == nil || t.Snapshot == "" || t.Target == "" {
		return errors.New("还原任务数据不完整")
	}
	lg.Printf("开始还原 %s → %s", t.Snapshot, t.Target)
	if err := os.MkdirAll(t.Target, 0o755); err != nil {
		return err
	}
	src := proto.JoinRemote(dc.Remote, job.Folder, t.Snapshot)
	stages := []*stage{{name: "rclone", cmd: rclone(dc, "cat", src, "--retries", "5")}}
	if strings.HasSuffix(t.Snapshot, ".enc") {
		if t.EncKey == "" {
			return errors.New("快照已加密，但面板没有设置加密密码")
		}
		dec := exec.Command("openssl", "enc", "-d", "-aes-256-cbc", "-pbkdf2", "-iter", "100000", "-pass", "env:GB_ENC_KEY")
		dec.Env = append(os.Environ(), "GB_ENC_KEY="+t.EncKey)
		stages = append(stages, &stage{name: "openssl", cmd: dec})
	}
	base := strings.TrimSuffix(t.Snapshot, ".enc")
	switch {
	case strings.HasSuffix(base, ".zst"):
		stages = append(stages, &stage{name: "zstd", cmd: exec.Command("zstd", "-q", "-d", "-c")})
	case strings.HasSuffix(base, ".gz"):
		stages = append(stages, &stage{name: "gzip", cmd: exec.Command("gzip", "-d", "-c")})
	}
	args := []string{"-xf", "-", "-C", t.Target}
	if runtime.GOOS == "windows" && gnuTar() {
		args = append(args, "--force-local")
	}
	stages = append(stages, &stage{name: "tar", cmd: exec.Command("tar", args...)})
	lg.Phase("download")
	n, err := runPipeline(lg, stages, 0, nil)
	if err != nil {
		return err
	}
	lg.Printf("已下载并解压 %s 到 %s", humanBytes(n), t.Target)
	if _, err := os.Stat(filepath.Join(t.Target, "_databases")); err == nil {
		lg.Printf("💡 数据库导出文件位于 %s，需要手动导入", filepath.Join(t.Target, "_databases"))
	}
	return nil
}
