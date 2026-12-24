package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gbackup/internal/proto"
)

// Agents run the program their panel ships. The panel names its checksum in the reply to hello;
// when it differs the agent downloads it, replaces its own file and exits, and systemd starts it again.

func fileSum(file string) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// managed tells whether this process is the installed service, the only one that may replace itself.
func managed() (sum string, ok bool) {
	exe, err := os.Executable()
	if err != nil {
		return "", false
	}
	return fileSum(exe), runtime.GOOS == "linux" && exe == binPath
}

func versionNum(v string) (n int) {
	for _, p := range strings.Split(v, ".") {
		i, _ := strconv.Atoi(p)
		n = n*1000 + i
	}
	return n
}

// updateDue reports whether to replace this program now. Never while a task runs or its result has
// not been delivered, and never by an older panel (a standby that took over before it was updated).
func (a *Agent) updateDue() bool {
	return a.managed && a.wantSum != "" && a.wantSum != a.build &&
		versionNum(a.wantVersion) >= versionNum(proto.Version) &&
		a.busy.Load() == 0 && time.Now().After(a.nextUpdate)
}

func (a *Agent) update(dst string) error {
	client := &http.Client{Timeout: 10 * time.Minute}
	tmp := dst + ".new"
	defer os.Remove(tmp)
	// While the panels are being updated only some of them have the wanted program.
	list := append([]string{a.srv.current()}, a.srv.all()...)
	var last error
	for i, u := range list {
		if i > 0 && u == list[0] {
			continue
		}
		if last = download(client, u+"/dl/gbackup-agent-linux-"+runtime.GOARCH, tmp, a.wantSum); last == nil {
			break
		}
	}
	if last != nil {
		return last
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, tmp, "version").CombinedOutput(); err != nil {
		return fmt.Errorf("新程序无法运行：%v %s", err, out)
	}
	return os.Rename(tmp, dst)
}

func download(client *http.Client, url, file, sum string) error {
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New(resp.Status)
	}
	out, err := os.OpenFile(filepath.Clean(file), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, resp.Body)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && fileSum(file) != sum {
		err = errors.New("下载的程序校验不一致")
	}
	return err
}

// selfUpdate is called by the loop that accepts tasks, so none can arrive meanwhile.
func (a *Agent) selfUpdate() {
	if !a.updateDue() {
		return
	}
	a.nextUpdate = time.Now().Add(10 * time.Minute)
	log.Printf("面板带有新的 Agent，开始更新")
	if err := a.update(binPath); err != nil {
		log.Printf("更新失败，稍后重试: %v", err)
		return
	}
	log.Printf("更新完成，重新启动")
	os.Exit(0)
}
