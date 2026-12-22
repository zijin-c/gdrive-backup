package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	binPath  = "/usr/local/bin/gbackup-agent"
	unitPath = "/etc/systemd/system/gbackup-agent.service"
)

const unit = `[Unit]
Description=GBackup Agent
Wants=network-online.target
After=network-online.target

[Service]
ExecStart=/usr/local/bin/gbackup-agent run
Restart=always
RestartSec=5
Nice=10
IOSchedulingClass=best-effort
IOSchedulingPriority=7

[Install]
WantedBy=multi-user.target
`

func install(server, token string) error {
	if server == "" || token == "" {
		return errors.New("需要 --server 和 --token")
	}
	if os.Geteuid() != 0 {
		return errors.New("请用 root 运行")
	}
	server = strings.TrimRight(server, "/")
	cfg := Config{Server: server, Token: token}
	a := &Agent{cfg: cfg, srv: newServers(cfg), http: &http.Client{Timeout: 20 * time.Second}}
	if err := a.hello(); err != nil {
		if strings.Contains(err.Error(), "401") {
			return errors.New("令牌无效，请回到面板重新复制安装命令")
		}
		return fmt.Errorf("无法连接面板 %s：%v", server, err)
	}

	exe, err := os.Executable()
	if err == nil && exe != binPath {
		if err := copyFile(exe, binPath, 0o755); err != nil {
			return err
		}
	}
	if err := os.MkdirAll("/etc/gbackup", 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(a.cfg, "", "  ")
	if err := os.WriteFile(defaultConfig, b, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(unitPath, []byte(unit), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", "gbackup-agent"}, {"restart", "gbackup-agent"}} {
		if out, err := exec.Command("systemctl", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl %s: %s", strings.Join(args, " "), out)
		}
	}
	fmt.Println("\033[32m✔\033[0m 已注册 systemd 服务 gbackup-agent 并启动")
	return nil
}

func uninstall() error {
	exec.Command("systemctl", "disable", "--now", "gbackup-agent").Run()
	os.Remove(unitPath)
	exec.Command("systemctl", "daemon-reload").Run()
	os.RemoveAll("/etc/gbackup")
	os.Remove(binPath)
	fmt.Println("已卸载 GBackup Agent（云端备份不受影响）")
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	out.Close()
	return os.Rename(tmp, dst)
}
