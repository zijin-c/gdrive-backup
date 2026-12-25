package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"gbackup/internal/proto"
)

type Settings struct {
	SAJSON        string `json:"sa_json"`
	SharedDriveID string `json:"shared_drive_id"`
	SharedDrive   string `json:"shared_drive_name"`
	Impersonate   string `json:"impersonate"`
	RootFolder    string `json:"root_folder"`
	BackupFolder  string `json:"backup_folder"`
	EncPassword   string `json:"enc_password"`
	TGToken       string `json:"tg_token"`
	TGChat        string `json:"tg_chat"`
	Webhook       string `json:"webhook"`
	NotifySuccess bool   `json:"notify_success"`
	NotifyOffline bool   `json:"notify_offline"`
	PasswordHash  string `json:"password_hash"`
	PublicURL     string `json:"public_url"`
	AIProvider    string `json:"ai_provider"` // openai | anthropic | openai_compat
	AIBaseURL     string `json:"ai_base_url"`
	AIKey         string `json:"ai_key"`
	AIModel       string `json:"ai_model"`
	TrashDays     int    `json:"trash_days"` // days to keep deleted files in trash (default 14)
}

type Agent struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Token     string    `json:"token"`
	Hostname  string    `json:"hostname"`
	OS        string    `json:"os"`
	Arch      string    `json:"arch"`
	Kernel    string    `json:"kernel"`
	Version   string    `json:"version"`
	Build     string    `json:"build,omitempty"` // sha256 of the agent program, empty before 1.3.0
	Rclone    string    `json:"rclone"`
	Tools     []string  `json:"tools"`
	IP        string    `json:"ip"`
	DiskFree  int64     `json:"disk_free"`
	DiskSize  int64     `json:"disk_size"`
	CreatedAt time.Time `json:"created_at"`
	LastSeen  time.Time `json:"last_seen"`
	Alerted   bool      `json:"alerted"`
	Instance  string    `json:"instance,omitempty"` // process id sent by the agent's last hello
}

type Schedule struct {
	Kind    string `json:"kind"` // manual | hourly | daily | weekly
	Every   int    `json:"every"`
	Time    string `json:"time"`
	Weekday int    `json:"weekday"`
}

type Job struct {
	proto.JobSpec
	AgentID    string    `json:"agent_id"`
	Schedule   Schedule  `json:"schedule"`
	Enabled    bool      `json:"enabled"`
	CreatedAt  time.Time `json:"created_at"`
	NextRun    time.Time `json:"next_run"`
	LastRun    time.Time `json:"last_run"`
	LastStatus string    `json:"last_status"`
	LastSize   int64     `json:"last_size"`
}

type Run struct {
	ID       string    `json:"id"`
	Type     string    `json:"type"` // backup | restore
	JobID    string    `json:"job_id"`
	AgentID  string    `json:"agent_id"`
	Trigger  string    `json:"trigger"` // schedule | manual
	Status   string    `json:"status"`  // queued | running | success | failed
	Phase    string    `json:"phase"`
	Snapshot string    `json:"snapshot"`
	Target   string    `json:"target,omitempty"`
	Error    string    `json:"error"`
	Size     int64     `json:"size"`
	Bytes    int64     `json:"bytes"`
	Created  time.Time `json:"created"`
	Started  time.Time `json:"started"`
	Finished time.Time `json:"finished"`

	lastSeen time.Time // last progress push from the agent (memory only)
}

type Session struct {
	Expires time.Time `json:"expires"`
}

type Share struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	Encrypted bool      `json:"encrypted"`
	Code      string    `json:"code,omitempty"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
	Downloads int       `json:"downloads"`
	CreatedAt time.Time `json:"created_at"`
}

type TrashItem struct {
	ID        string    `json:"id"`
	OrigPath  string    `json:"orig_path"`
	TrashPath string    `json:"trash_path"`
	Name      string    `json:"name"`
	Dir       bool      `json:"dir"`
	Size      int64     `json:"size"`
	DeletedAt time.Time `json:"deleted_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Replaced  bool      `json:"replaced,omitempty"` // by a file of the same name
}

type State struct {
	Settings Settings            `json:"settings"`
	Agents   []*Agent            `json:"agents"`
	Jobs     []*Job              `json:"jobs"`
	Runs     []*Run              `json:"runs"`
	Shares   []*Share            `json:"shares,omitempty"`
	Trash    []*TrashItem        `json:"trash,omitempty"`
	Sessions map[string]*Session `json:"sessions"`

	// Nodes lists every panel of the cluster once panels were added or removed in the UI. It then
	// replaces GB_PEERS on all of them.
	Nodes []string `json:"nodes,omitempty"`
}

const maxRuns = 3000

// Store is a tiny JSON-file database. Fine for dozens of servers and thousands of runs.
type Store struct {
	mu   sync.Mutex
	path string
	dir  string
	S    State
	rev  int64 // bumped by every Save, tells standby panels when to sync
	bad  error // why the last Save did not reach the disk
}

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0o700); err != nil {
		return nil, err
	}
	st := &Store{path: filepath.Join(dir, "state.json"), dir: dir}
	b, err := os.ReadFile(st.path)
	if err == nil {
		if err := json.Unmarshal(b, &st.S); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	st.normalize()
	return st, nil
}

// normalize fills defaults after the state was loaded from disk or from another panel.
func (st *Store) normalize() {
	for _, r := range st.S.Runs {
		r.lastSeen = time.Now() // give agents time to report before calling their runs dead
	}
	if st.S.Sessions == nil {
		st.S.Sessions = map[string]*Session{}
	}
	if st.S.Settings.RootFolder == "" {
		st.S.Settings.RootFolder = "GBackup"
	}
	if st.S.Settings.BackupFolder == "" {
		st.S.Settings.BackupFolder = "VPS"
	}
	if st.S.Settings.TrashDays <= 0 {
		st.S.Settings.TrashDays = 14
	}
}

// Save must be called with mu held. When it fails the panel goes on with what it has in memory, and
// the next Save may work; but a restart would lose the changes, so the user has to know.
func (st *Store) Save() error {
	st.rev++
	if len(st.S.Runs) > maxRuns {
		drop := st.S.Runs[:len(st.S.Runs)-maxRuns]
		for _, r := range drop {
			os.Remove(st.logPath(r.ID))
		}
		st.S.Runs = append([]*Run(nil), st.S.Runs[len(st.S.Runs)-maxRuns:]...)
	}
	now := time.Now()
	for k, s := range st.S.Sessions {
		if now.After(s.Expires) {
			delete(st.S.Sessions, k)
		}
	}
	b, err := json.MarshalIndent(&st.S, "", "  ")
	if err == nil {
		tmp := st.path + ".tmp"
		if err = os.WriteFile(tmp, b, 0o600); err == nil {
			err = os.Rename(tmp, st.path)
		}
	}
	if err != nil && (st.bad == nil || st.bad.Error() != err.Error()) {
		log.Printf("数据没有保存到磁盘，重启后会丢失: %v", err)
	}
	st.bad = err
	return err
}

func (st *Store) logPath(runID string) string {
	return filepath.Join(st.dir, "logs", runID+".log")
}

func (st *Store) AppendLog(runID string, lines []string) {
	if len(lines) == 0 {
		return
	}
	f, err := os.OpenFile(st.logPath(runID), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	if fi, err := f.Stat(); err == nil && fi.Size() > 2<<20 {
		return // cap logs at ~2MB
	}
	for _, l := range lines {
		f.WriteString(l + "\n")
	}
}

func (st *Store) ReadLog(runID string) string {
	b, _ := os.ReadFile(st.logPath(runID))
	return string(b)
}

func (st *Store) Agent(id string) *Agent {
	for _, a := range st.S.Agents {
		if a.ID == id {
			return a
		}
	}
	return nil
}

func (st *Store) AgentByToken(tok string) *Agent {
	for _, a := range st.S.Agents {
		if a.Token == tok {
			return a
		}
	}
	return nil
}

func (st *Store) Job(id string) *Job {
	for _, j := range st.S.Jobs {
		if j.ID == id {
			return j
		}
	}
	return nil
}

func (st *Store) Run(id string) *Run {
	for i := len(st.S.Runs) - 1; i >= 0; i-- {
		if st.S.Runs[i].ID == id {
			return st.S.Runs[i]
		}
	}
	return nil
}

func (st *Store) RunsNewestFirst() []*Run {
	out := append([]*Run(nil), st.S.Runs...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out
}

func newID(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}
