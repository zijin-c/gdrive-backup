package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"gbackup/internal/proto"
)

func runReadOnly(timeout time.Duration, name string, args ...string) string {
	if _, err := exec.LookPath(name); err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil && len(out) == 0 {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func limitLines(s string, max int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) <= max {
		return strings.TrimSpace(s)
	}
	return strings.Join(lines[:max], "\n") + fmt.Sprintf("\n…（共 %d 行，已截断）", len(lines))
}

// handleInspect runs a fixed allowlist of strictly read-only system probes so the
// AI assistant can see running services and data locations without any shell execution.
func (a *Agent) handleInspect(t proto.Task) {
	var b strings.Builder
	section := func(title, body string) {
		body = strings.TrimSpace(body)
		if body == "" {
			return
		}
		fmt.Fprintf(&b, "## %s\n%s\n\n", title, body)
	}

	if runtime.GOOS != "linux" {
		section("系统", fmt.Sprintf("OS: %s/%s（服务巡检仅支持 Linux）", runtime.GOOS, runtime.GOARCH))
		a.do(context.Background(), "POST", "/api/agent/rpc/"+t.ID, proto.RPCResult{Text: b.String()}, nil)
		return
	}

	// 1. Uptime & memory
	var sys []string
	if u := runReadOnly(3*time.Second, "uptime"); u != "" {
		sys = append(sys, "负载: "+u)
	}
	if m := runReadOnly(3*time.Second, "free", "-h"); m != "" {
		sys = append(sys, m)
	}
	section("资源概览", strings.Join(sys, "\n"))

	// 2. Docker containers & their host mounts
	if ps := runReadOnly(5*time.Second, "docker", "ps", "--format", "{{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}"); ps != "" {
		section("运行中的 Docker 容器", limitLines(ps, 50))
		if ids := runReadOnly(4*time.Second, "docker", "ps", "-q"); ids != "" {
			idList := strings.Fields(ids)
			if len(idList) > 40 {
				idList = idList[:40]
			}
			args := append([]string{"inspect", "--format", "{{.Name}}: {{range .Mounts}}{{.Source}} -> {{.Destination}} ({{.Type}}); {{end}}"}, idList...)
			if mounts := runReadOnly(5*time.Second, "docker", args...); mounts != "" {
				section("Docker 容器数据挂载", limitLines(mounts, 50))
			}
		}
	}

	// 3. Running systemd services (skip noisy core systemd units)
	if svc := runReadOnly(4*time.Second, "systemctl", "list-units", "--type=service", "--state=running", "--no-pager", "--no-legend"); svc != "" {
		var keep []string
		for _, ln := range strings.Split(svc, "\n") {
			ln = strings.TrimSpace(ln)
			if ln == "" {
				continue
			}
			f := strings.Fields(ln)
			if len(f) == 0 {
				continue
			}
			unit := f[0]
			if strings.HasPrefix(unit, "systemd-") || strings.HasPrefix(unit, "getty@") ||
				strings.HasPrefix(unit, "serial-getty@") || strings.HasPrefix(unit, "user@") ||
				unit == "dbus.service" || unit == "dbus-broker.service" || unit == "polkit.service" ||
				unit == "udev.service" || unit == "rsyslog.service" {
				continue
			}
			keep = append(keep, ln)
		}
		if len(keep) > 0 {
			section("运行中的系统服务 (systemd)", limitLines(strings.Join(keep, "\n"), 60))
		}
	}

	// 4. Listening TCP/UDP ports with process names
	if ss := runReadOnly(4*time.Second, "ss", "-tulpnH"); ss != "" {
		section("监听端口与进程", limitLines(ss, 45))
	}

	// 5. Top-level subdirectories in common app/data locations
	var dirs []string
	for _, root := range []string{"/opt", "/srv", "/var/www", "/var/lib/docker/volumes", "/var/lib/mysql", "/var/lib/postgresql", "/etc/nginx/sites-enabled", "/etc/caddy"} {
		ents, err := os.ReadDir(root)
		if err != nil || len(ents) == 0 {
			continue
		}
		var names []string
		for i, e := range ents {
			if i >= 25 {
				names = append(names, fmt.Sprintf("…共%d项", len(ents)))
				break
			}
			n := e.Name()
			if e.IsDir() {
				n += "/"
			}
			names = append(names, n)
		}
		dirs = append(dirs, fmt.Sprintf("%s: %s", root, strings.Join(names, ", ")))
	}
	if len(dirs) > 0 {
		section("常见数据与配置目录", strings.Join(dirs, "\n"))
	}

	out := b.String()
	if out == "" {
		out = "未检测到运行中的服务或数据目录。"
	}
	if len(out) > 12000 {
		out = out[:12000] + "\n…（输出过长已截断）"
	}
	a.do(context.Background(), "POST", "/api/agent/rpc/"+t.ID, proto.RPCResult{Text: out}, nil)
}
