// Package proto holds the types shared by the server and the agent.
package proto

import (
	"regexp"
	"strings"
)

const Version = "1.0.0"

// DriveConf tells rclone where to put data and how to authenticate.
// Remote is an rclone path such as ":drive,team_drive=XXXX:GBackup".
// Env holds RCLONE_* variables (credentials are passed this way so they never touch disk).
type DriveConf struct {
	Remote string            `json:"remote"`
	Env    map[string]string `json:"env,omitempty"`
}

// JobSpec is everything an agent needs to run one backup job.
type JobSpec struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Folder      string   `json:"folder"`
	Paths       []string `json:"paths"`
	Excludes    []string `json:"excludes"`
	Compression string   `json:"compression"` // zstd | gzip | none
	Encrypt     bool     `json:"encrypt"`
	KeepLast    int      `json:"keep_last"`
	DBType      string   `json:"db_type"` // "" | mysql | postgres
	DBNames     string   `json:"db_names"`
	DBArgs      string   `json:"db_args"`
	PreCmd      string   `json:"pre_cmd"`
	PostCmd     string   `json:"post_cmd"`
	BwLimit     string   `json:"bwlimit"`
	LowResource bool     `json:"low_resource,omitempty"`
}

// Task is handed from server to agent through the poll endpoint.
type Task struct {
	ID       string     `json:"id"`
	Type     string     `json:"type"` // backup | restore | fs
	RunID    string     `json:"run_id,omitempty"`
	Job      *JobSpec   `json:"job,omitempty"`
	Drive    *DriveConf `json:"drive,omitempty"`
	EncKey   string     `json:"enc_key,omitempty"`
	Snapshot string     `json:"snapshot,omitempty"`
	Target   string     `json:"target,omitempty"`
	Path     string     `json:"path,omitempty"`
}

type PollResponse struct {
	Tasks []Task `json:"tasks"`
}

type Hello struct {
	Hostname string   `json:"hostname"`
	OS       string   `json:"os"`
	Arch     string   `json:"arch"`
	Version  string   `json:"version"`
	Rclone   string   `json:"rclone"`
	Tools    []string `json:"tools"`
	Kernel   string   `json:"kernel"`
	DiskFree int64    `json:"disk_free"`
	DiskSize int64    `json:"disk_size"`
}

type LogPush struct {
	Lines []string `json:"lines"`
	Bytes int64    `json:"bytes"`
	Phase string   `json:"phase"`
}

type Finish struct {
	Status   string `json:"status"` // success | failed
	Error    string `json:"error,omitempty"`
	Snapshot string `json:"snapshot,omitempty"`
	Size     int64  `json:"size"`
}

type FSEntry struct {
	Name    string `json:"name"`
	Dir     bool   `json:"dir"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mtime"`
}

type RPCResult struct {
	Error   string    `json:"error,omitempty"`
	Path    string    `json:"path,omitempty"`
	Entries []FSEntry `json:"entries,omitempty"`
	Text    string    `json:"text,omitempty"`
}

var slugRe = regexp.MustCompile(`[^\p{L}\p{N}._-]+`)

// Slug turns a display name into a safe file/folder name (keeps CJK and other letters).
func Slug(s string) string {
	s = strings.Trim(slugRe.ReplaceAllString(strings.TrimSpace(s), "-"), "-.")
	if r := []rune(s); len(r) > 40 {
		s = strings.Trim(string(r[:40]), "-.")
	}
	if s == "" {
		return "backup"
	}
	return s
}

// JoinRemote appends a path to an rclone remote.
func JoinRemote(remote string, parts ...string) string {
	r := remote
	for _, p := range parts {
		p = strings.Trim(p, "/")
		if p == "" {
			continue
		}
		if strings.HasSuffix(r, ":") || strings.HasSuffix(r, "/") {
			r += p
		} else {
			r += "/" + p
		}
	}
	return r
}
