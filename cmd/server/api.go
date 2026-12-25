package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"gbackup/internal/proto"
)

const onlineWindow = 75 * time.Second

func isOnline(a *Agent) bool { return time.Since(a.LastSeen) < onlineWindow }

// ---------- views ----------

type agentView struct {
	*Agent
	Token    string `json:"token,omitempty"`
	Online   bool   `json:"online"`
	JobCount int    `json:"job_count"`
	Running  bool   `json:"running"`
}

func (s *Server) agentViewLocked(a *Agent, withToken bool) agentView {
	v := agentView{Agent: a, Online: isOnline(a)}
	if withToken {
		v.Token = a.Token
	}
	for _, j := range s.st.S.Jobs {
		if j.AgentID == a.ID {
			v.JobCount++
		}
	}
	for _, r := range s.st.S.Runs {
		if r.AgentID == a.ID && r.Status == "running" {
			v.Running = true
		}
	}
	return v
}

type runView struct {
	*Run
	JobName   string `json:"job_name"`
	AgentName string `json:"agent_name"`
}

func (s *Server) runViewLocked(r *Run) runView {
	v := runView{Run: r}
	if j := s.st.Job(r.JobID); j != nil {
		v.JobName = j.Name
	}
	if a := s.st.Agent(r.AgentID); a != nil {
		v.AgentName = a.Name
	}
	return v
}

type jobView struct {
	*Job
	AgentName   string `json:"agent_name"`
	AgentOnline bool   `json:"agent_online"`
	Active      string `json:"active"` // queued | running | ""
}

func (s *Server) jobViewLocked(j *Job) jobView {
	v := jobView{Job: j}
	if a := s.st.Agent(j.AgentID); a != nil {
		v.AgentName, v.AgentOnline = a.Name, isOnline(a)
	}
	for _, r := range s.st.S.Runs {
		if r.JobID == j.ID && r.Type == "backup" && (r.Status == "queued" || r.Status == "running") {
			v.Active = r.Status
		}
	}
	return v
}

// ---------- overview ----------

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	now := time.Now()
	online := 0
	for _, a := range s.st.S.Agents {
		if isOnline(a) {
			online++
		}
	}
	enabled := 0
	for _, j := range s.st.S.Jobs {
		if j.Enabled {
			enabled++
		}
	}
	type day struct {
		Date    string `json:"date"`
		Success int    `json:"success"`
		Failed  int    `json:"failed"`
		Bytes   int64  `json:"bytes"`
	}
	days := make([]day, 14)
	idx := map[string]int{}
	for i := 0; i < 14; i++ {
		d := now.AddDate(0, 0, i-13).Format("2006-01-02")
		days[i] = day{Date: d}
		idx[d] = i
	}
	var s24, f24, running, ok30, all30 int
	var bytes7 int64
	for _, rn := range s.st.S.Runs {
		if rn.Type != "backup" {
			continue
		}
		if rn.Status == "running" || rn.Status == "queued" {
			running++
			continue
		}
		age := now.Sub(rn.Created)
		if age < 24*time.Hour {
			if rn.Status == "success" {
				s24++
			} else {
				f24++
			}
		}
		if age < 7*24*time.Hour && rn.Status == "success" {
			bytes7 += rn.Size
		}
		if age < 30*24*time.Hour {
			all30++
			if rn.Status == "success" {
				ok30++
			}
		}
		if i, ok := idx[rn.Created.Format("2006-01-02")]; ok {
			if rn.Status == "success" {
				days[i].Success++
				days[i].Bytes += rn.Size
			} else {
				days[i].Failed++
			}
		}
	}
	rate := -1.0
	if all30 > 0 {
		rate = float64(ok30) / float64(all30) * 100
	}
	recent := []runView{}
	for _, rn := range s.st.RunsNewestFirst() {
		if len(recent) >= 8 {
			break
		}
		recent = append(recent, s.runViewLocked(rn))
	}
	saveErr := ""
	if s.st.bad != nil {
		saveErr = s.st.bad.Error()
	}
	upcoming := []jobView{}
	for _, j := range s.st.S.Jobs {
		if j.Enabled && !j.NextRun.IsZero() && j.Schedule.Kind != "manual" {
			upcoming = append(upcoming, s.jobViewLocked(j))
		}
	}
	sort.Slice(upcoming, func(i, k int) bool { return upcoming[i].NextRun.Before(upcoming[k].NextRun) })
	if len(upcoming) > 6 {
		upcoming = upcoming[:6]
	}
	var totalLatest int64
	for _, j := range s.st.S.Jobs {
		totalLatest += j.LastSize
	}
	// per-job health matrix: 14 days, worst status of the day wins
	type mrow struct {
		ID         string    `json:"id"`
		Name       string    `json:"name"`
		AgentName  string    `json:"agent_name"`
		Enabled    bool      `json:"enabled"`
		Days       []string  `json:"days"`
		LastStatus string    `json:"last_status"`
		LastSize   int64     `json:"last_size"`
		LastRun    time.Time `json:"last_run"`
		NextRun    time.Time `json:"next_run"`
		Active     string    `json:"active"`
	}
	matrix := []mrow{}
	for _, j := range s.st.S.Jobs {
		v := s.jobViewLocked(j)
		row := mrow{ID: j.ID, Name: j.Name, AgentName: v.AgentName, Enabled: j.Enabled, Days: make([]string, 14),
			LastStatus: j.LastStatus, LastSize: j.LastSize, LastRun: j.LastRun, NextRun: j.NextRun, Active: v.Active}
		for _, rn := range s.st.S.Runs {
			if rn.JobID != j.ID || rn.Type != "backup" || (rn.Status != "success" && rn.Status != "failed") {
				continue
			}
			if i, ok := idx[rn.Created.Format("2006-01-02")]; ok {
				cur := row.Days[i]
				switch {
				case cur == "":
					row.Days[i] = rn.Status
				case cur != rn.Status:
					row.Days[i] = "mixed"
				}
			}
		}
		matrix = append(matrix, row)
	}
	var lastOK time.Time
	for _, rn := range s.st.S.Runs {
		if rn.Type == "backup" && rn.Status == "success" && rn.Finished.After(lastOK) {
			lastOK = rn.Finished
		}
	}
	_, derr := s.driveConfLocked()
	writeJSON(w, 200, map[string]any{
		"agents":           map[string]int{"total": len(s.st.S.Agents), "online": online},
		"jobs":             map[string]int{"total": len(s.st.S.Jobs), "enabled": enabled},
		"runs24h":          map[string]int{"success": s24, "failed": f24, "running": running},
		"bytes7d":          bytes7,
		"latest_total":     totalLatest,
		"success_rate":     rate,
		"chart":            days,
		"recent":           recent,
		"upcoming":         upcoming,
		"matrix":           matrix,
		"last_success":     lastOK,
		"ai_ready":         s.st.S.Settings.AIKey != "",
		"trash_count":      len(s.st.S.Trash),
		"drive_configured": derr == nil,
		"save_error":       saveErr,
		"drive_error":      errString(derr),
	})
}

func errString(e error) string {
	if e == nil {
		return ""
	}
	return e.Error()
}

// ---------- agents ----------

func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	out := []agentView{}
	for _, a := range s.st.S.Agents {
		out = append(out, s.agentViewLocked(a, false))
	}
	writeJSON(w, 200, out)
}

func (s *Server) installCmd(r *http.Request, tok string) string {
	u := s.publicURL(r)
	return fmt.Sprintf("curl -fsSL %s/install.sh | $(command -v sudo) bash -s -- --token %s", u, tok)
}

func (s *Server) handleCreateAgent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeErr(w, 400, "请填写服务器名称")
		return
	}
	a := &Agent{ID: newID(6), Name: req.Name, Token: newID(24), CreatedAt: time.Now()}
	s.st.mu.Lock()
	s.st.S.Agents = append(s.st.S.Agents, a)
	s.st.Save()
	v := s.agentViewLocked(a, true)
	s.st.mu.Unlock()
	writeJSON(w, 200, map[string]any{"agent": v, "install_cmd": s.installCmd(r, a.Token)})
}

func (s *Server) handleAgent(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	a := s.st.Agent(r.PathValue("id"))
	if a == nil {
		s.st.mu.Unlock()
		writeErr(w, 404, "服务器不存在")
		return
	}
	v := s.agentViewLocked(a, true)
	jobs := []jobView{}
	for _, j := range s.st.S.Jobs {
		if j.AgentID == a.ID {
			jobs = append(jobs, s.jobViewLocked(j))
		}
	}
	runs := []runView{}
	for _, rn := range s.st.RunsNewestFirst() {
		if rn.AgentID == a.ID && len(runs) < 20 {
			runs = append(runs, s.runViewLocked(rn))
		}
	}
	s.st.mu.Unlock()
	writeJSON(w, 200, map[string]any{"agent": v, "jobs": jobs, "runs": runs, "install_cmd": s.installCmd(r, a.Token)})
}

func (s *Server) handleUpdateAgent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeErr(w, 400, "名称不能为空")
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	a := s.st.Agent(r.PathValue("id"))
	if a == nil {
		writeErr(w, 404, "服务器不存在")
		return
	}
	a.Name = strings.TrimSpace(req.Name)
	s.st.Save()
	writeJSON(w, 200, s.agentViewLocked(a, false))
}

func (s *Server) handleRotateToken(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	a := s.st.Agent(r.PathValue("id"))
	if a == nil {
		s.st.mu.Unlock()
		writeErr(w, 404, "服务器不存在")
		return
	}
	a.Token = newID(24)
	s.st.Save()
	tok := a.Token
	s.st.mu.Unlock()
	writeJSON(w, 200, map[string]string{"install_cmd": s.installCmd(r, tok)})
}

func (s *Server) handleDeleteAgent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.st.mu.Lock()
	agents := s.st.S.Agents[:0]
	for _, a := range s.st.S.Agents {
		if a.ID != id {
			agents = append(agents, a)
		}
	}
	s.st.S.Agents = agents
	jobs := s.st.S.Jobs[:0]
	for _, j := range s.st.S.Jobs {
		if j.AgentID != id {
			jobs = append(jobs, j)
		}
	}
	s.st.S.Jobs = jobs
	now := time.Now()
	for _, rn := range s.st.S.Runs {
		if rn.AgentID == id && (rn.Status == "queued" || rn.Status == "running") {
			rn.Status, rn.Error, rn.Finished = "failed", "服务器已被删除", now
		}
	}
	s.st.Save()
	s.st.mu.Unlock()
	invalidateStorage()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleAgentFS(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p := r.URL.Query().Get("path")
	if p == "" {
		p = "/"
	}
	s.st.mu.Lock()
	a := s.st.Agent(id)
	online := a != nil && isOnline(a)
	s.st.mu.Unlock()
	if !online {
		writeErr(w, 409, "服务器不在线，无法浏览文件")
		return
	}
	res, err := s.callRPC(r.Context(), id, &proto.Task{Type: "fs", Path: p})
	if err != nil {
		writeErr(w, 504, err.Error())
		return
	}
	writeJSON(w, 200, res)
}

// ---------- jobs ----------

func (s *Server) handleJobs(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	out := []jobView{}
	for _, j := range s.st.S.Jobs {
		out = append(out, s.jobViewLocked(j))
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleJob(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	j := s.st.Job(r.PathValue("id"))
	if j == nil {
		writeErr(w, 404, "任务不存在")
		return
	}
	runs := []runView{}
	for _, rn := range s.st.RunsNewestFirst() {
		if rn.JobID == j.ID && len(runs) < 30 {
			runs = append(runs, s.runViewLocked(rn))
		}
	}
	writeJSON(w, 200, map[string]any{"job": s.jobViewLocked(j), "runs": runs})
}

func cleanList(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func (s *Server) handleSaveJob(w http.ResponseWriter, r *http.Request) {
	var in Job
	if err := readJSON(r, &in); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Folder = strings.TrimSpace(in.Folder)
	if in.Folder != "" {
		clean, err := cleanDrivePath(in.Folder)
		if err != nil || clean == trashFolder || strings.HasPrefix(clean, trashFolder+"/") {
			writeErr(w, 400, "云盘存放目录不合法")
			return
		}
		in.Folder = clean
	}
	in.Paths = cleanList(in.Paths)
	in.Excludes = cleanList(in.Excludes)
	if in.Name == "" {
		writeErr(w, 400, "请填写任务名称")
		return
	}
	if len(in.Paths) == 0 && in.DBType == "" {
		writeErr(w, 400, "至少选择一个要备份的路径或数据库")
		return
	}
	switch in.Compression {
	case "zstd", "gzip", "none":
	default:
		in.Compression = "zstd"
	}
	if in.KeepLast <= 0 {
		in.KeepLast = 7
	}
	switch in.Schedule.Kind {
	case "manual", "hourly", "daily", "weekly":
	default:
		writeErr(w, 400, "无效的计划类型")
		return
	}
	switch in.DBType {
	case "", "mysql", "postgres", "custom":
	default:
		writeErr(w, 400, "无效的数据库类型")
		return
	}
	if in.Schedule.Weekday < 0 || in.Schedule.Weekday > 6 {
		in.Schedule.Weekday = 0
	}
	if in.Schedule.Every <= 0 {
		in.Schedule.Every = 6
	}
	if _, err := time.Parse("15:04", in.Schedule.Time); err != nil {
		in.Schedule.Time = "03:30"
	}

	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	a := s.st.Agent(in.AgentID)
	if a == nil {
		writeErr(w, 400, "请选择服务器")
		return
	}
	if in.Encrypt && s.st.S.Settings.EncPassword == "" {
		writeErr(w, 400, "要启用加密，请先在「设置 → 加密」中设置加密密码")
		return
	}
	id := r.PathValue("id")
	var j *Job
	if id == "" {
		j = &Job{CreatedAt: time.Now()}
		j.ID = newID(6)
		if in.Folder != "" {
			j.Folder = in.Folder
		} else {
			base := strings.Trim(s.st.S.Settings.BackupFolder, "/")
			j.Folder = path.Join(base, proto.Slug(a.Name), proto.Slug(in.Name)+"-"+j.ID[:4])
		}
		s.st.S.Jobs = append(s.st.S.Jobs, j)
	} else {
		j = s.st.Job(id)
		if j == nil {
			writeErr(w, 404, "任务不存在")
			return
		}
		if in.Folder != "" {
			j.Folder = in.Folder
		}
	}
	keep := struct {
		id, folder string
		created    time.Time
		last       time.Time
		status     string
		size       int64
	}{j.ID, j.Folder, j.CreatedAt, j.LastRun, j.LastStatus, j.LastSize}
	*j = in
	j.ID, j.Folder, j.CreatedAt, j.LastRun, j.LastStatus, j.LastSize = keep.id, keep.folder, keep.created, keep.last, keep.status, keep.size
	j.NextRun = nextRun(j.Schedule, time.Now())
	s.st.Save()
	writeJSON(w, 200, s.jobViewLocked(j))
}

func (s *Server) handleDeleteJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	jobs := s.st.S.Jobs[:0]
	for _, j := range s.st.S.Jobs {
		if j.ID != id {
			jobs = append(jobs, j)
		}
	}
	s.st.S.Jobs = jobs
	now := time.Now()
	for _, rn := range s.st.S.Runs {
		if rn.JobID == id && rn.Status == "queued" {
			rn.Status, rn.Error, rn.Finished = "failed", "任务已被删除", now
		}
	}
	s.st.Save()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleRunJob(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	j := s.st.Job(r.PathValue("id"))
	if j == nil {
		s.st.mu.Unlock()
		writeErr(w, 404, "任务不存在")
		return
	}
	run, err := s.enqueueLocked(j, "manual")
	s.st.mu.Unlock()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	s.wake(j.AgentID)
	writeJSON(w, 200, run)
}

// enqueueLocked creates a queued backup run unless one is already pending.
func (s *Server) enqueueLocked(j *Job, trigger string) (*Run, error) {
	for _, r := range s.st.S.Runs {
		if r.JobID == j.ID && r.Type == "backup" && (r.Status == "queued" || r.Status == "running") {
			return nil, fmt.Errorf("该任务已经在%s中", map[string]string{"queued": "排队", "running": "运行"}[r.Status])
		}
	}
	run := &Run{ID: newID(8), Type: "backup", JobID: j.ID, AgentID: j.AgentID, Trigger: trigger, Status: "queued", Created: time.Now()}
	s.st.S.Runs = append(s.st.S.Runs, run)
	s.st.Save()
	return run, nil
}

func (s *Server) jobFolder(id string) (string, bool) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	j := s.st.Job(id)
	if j == nil {
		return "", false
	}
	return j.Folder, true
}

func validSnapName(n string) bool {
	return n != "" && !strings.ContainsAny(n, "/\\") && !strings.Contains(n, "..") && strings.Contains(n, ".tar")
}

func (s *Server) handleSnapshots(w http.ResponseWriter, r *http.Request) {
	folder, ok := s.jobFolder(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "任务不存在")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	snaps, err := s.listSnapshots(ctx, folder)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, snaps)
}

func (s *Server) handleDeleteSnapshot(w http.ResponseWriter, r *http.Request) {
	folder, ok := s.jobFolder(r.PathValue("id"))
	name := r.PathValue("name")
	if !ok || !validSnapName(name) {
		writeErr(w, 404, "快照不存在")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if err := s.deleteSnapshot(ctx, folder, name); err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	invalidateStorage()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleDownloadSnapshot(w http.ResponseWriter, r *http.Request) {
	folder, ok := s.jobFolder(r.PathValue("id"))
	name := r.PathValue("name")
	if !ok || !validSnapName(name) {
		writeErr(w, 404, "快照不存在")
		return
	}
	dc, err := s.driveConf()
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
	s.serveDriveFile(w, r, dc, path.Join(folder, name))
}

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Snapshot string `json:"snapshot"`
		AgentID  string `json:"agent_id"`
		Target   string `json:"target"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	req.Target = strings.TrimSpace(req.Target)
	if !validSnapName(req.Snapshot) || req.Target == "" || !strings.HasPrefix(req.Target, "/") {
		writeErr(w, 400, "请填写快照和以 / 开头的还原目录")
		return
	}
	s.st.mu.Lock()
	j := s.st.Job(r.PathValue("id"))
	if j == nil {
		s.st.mu.Unlock()
		writeErr(w, 404, "任务不存在")
		return
	}
	if req.AgentID == "" {
		req.AgentID = j.AgentID
	}
	if s.st.Agent(req.AgentID) == nil {
		s.st.mu.Unlock()
		writeErr(w, 400, "目标服务器不存在")
		return
	}
	run := &Run{ID: newID(8), Type: "restore", JobID: j.ID, AgentID: req.AgentID, Trigger: "manual",
		Status: "queued", Snapshot: req.Snapshot, Target: req.Target, Created: time.Now()}
	s.st.S.Runs = append(s.st.S.Runs, run)
	s.st.Save()
	s.st.mu.Unlock()
	s.wake(req.AgentID)
	writeJSON(w, 200, run)
}

// ---------- runs ----------

func (s *Server) handleRuns(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status, job, agent := q.Get("status"), q.Get("job"), q.Get("agent")
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	out := []runView{}
	for _, rn := range s.st.RunsNewestFirst() {
		if status != "" && rn.Status != status {
			continue
		}
		if job != "" && rn.JobID != job {
			continue
		}
		if agent != "" && rn.AgentID != agent {
			continue
		}
		out = append(out, s.runViewLocked(rn))
		if len(out) >= 300 {
			break
		}
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	rn := s.st.Run(r.PathValue("id"))
	if rn == nil {
		s.st.mu.Unlock()
		writeErr(w, 404, "记录不存在")
		return
	}
	v := s.runViewLocked(rn)
	s.st.mu.Unlock()
	writeJSON(w, 200, map[string]any{"run": v, "log": s.st.ReadLog(rn.ID)})
}

// ---------- settings ----------

type settingsView struct {
	SAEmail       string `json:"sa_email"`
	SAProject     string `json:"sa_project"`
	SharedDriveID string `json:"shared_drive_id"`
	SharedDrive   string `json:"shared_drive_name"`
	Impersonate   string `json:"impersonate"`
	RootFolder    string `json:"root_folder"`
	BackupFolder  string `json:"backup_folder"`
	HasEncPass    bool   `json:"has_enc_password"`
	TGToken       string `json:"tg_token"`
	TGChat        string `json:"tg_chat"`
	Webhook       string `json:"webhook"`
	NotifySuccess bool   `json:"notify_success"`
	NotifyOffline bool   `json:"notify_offline"`
	PublicURL     string `json:"public_url"`
	DevRemote     string `json:"dev_remote,omitempty"`
	AIProvider    string `json:"ai_provider"`
	AIBaseURL     string `json:"ai_base_url"`
	AIKey         string `json:"ai_key"`
	AIModel       string `json:"ai_model"`
	AIReady       bool   `json:"ai_ready"`
	TrashDays     int    `json:"trash_days"`
	Cluster       bool   `json:"cluster"`
}

func saInfo(js string) (email, project string) {
	var sa struct {
		ClientEmail string `json:"client_email"`
		ProjectID   string `json:"project_id"`
	}
	json.Unmarshal([]byte(js), &sa)
	return sa.ClientEmail, sa.ProjectID
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	c := s.st.S.Settings
	s.st.mu.Unlock()
	email, proj := saInfo(c.SAJSON)
	tok := c.TGToken
	if len(tok) > 10 {
		tok = tok[:6] + "••••••" + tok[len(tok)-4:]
	}
	writeJSON(w, 200, settingsView{
		SAEmail: email, SAProject: proj, SharedDriveID: c.SharedDriveID, SharedDrive: c.SharedDrive,
		Impersonate: c.Impersonate, RootFolder: c.RootFolder, BackupFolder: c.BackupFolder, HasEncPass: c.EncPassword != "",
		TGToken: tok, TGChat: c.TGChat, Webhook: c.Webhook, NotifySuccess: c.NotifySuccess,
		NotifyOffline: c.NotifyOffline, PublicURL: c.PublicURL, DevRemote: env("GB_DEV_REMOTE", ""),
		AIProvider: c.AIProvider, AIBaseURL: c.AIBaseURL, AIKey: mask(c.AIKey), AIModel: c.AIModel, AIReady: c.AIKey != "",
		TrashDays: c.TrashDays, Cluster: s.cluster != nil,
	})
}

func mask(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 12 {
		return "••••••"
	}
	return s[:6] + "••••••" + s[len(s)-4:]
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var req map[string]json.RawMessage
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	str := func(k string) (string, bool) {
		raw, ok := req[k]
		if !ok {
			return "", false
		}
		var v string
		json.Unmarshal(raw, &v)
		return strings.TrimSpace(v), true
	}
	boolean := func(k string) (bool, bool) {
		raw, ok := req[k]
		if !ok {
			return false, false
		}
		var v bool
		json.Unmarshal(raw, &v)
		return v, true
	}
	s.st.mu.Lock()
	c := &s.st.S.Settings
	if v, ok := str("sa_json"); ok {
		if v != "" {
			var sa map[string]any
			if json.Unmarshal([]byte(v), &sa) != nil || sa["type"] != "service_account" || sa["private_key"] == nil {
				s.st.mu.Unlock()
				writeErr(w, 400, "这不是有效的服务账号 JSON 密钥文件")
				return
			}
		}
		c.SAJSON = v
	}
	if v, ok := str("shared_drive_id"); ok {
		c.SharedDriveID = v
	}
	if v, ok := str("shared_drive_name"); ok {
		c.SharedDrive = v
	}
	if v, ok := str("impersonate"); ok {
		c.Impersonate = v
	}
	if v, ok := str("root_folder"); ok {
		v = strings.Trim(v, "/")
		if v == "" {
			v = "GBackup"
		}
		c.RootFolder = v
	}
	if v, ok := str("backup_folder"); ok {
		if v != "" {
			clean, err := cleanDrivePath(v)
			if err != nil || clean == trashFolder || strings.HasPrefix(clean, trashFolder+"/") {
				s.st.mu.Unlock()
				writeErr(w, 400, "服务器备份目录不合法")
				return
			}
			v = clean
		}
		c.BackupFolder = v
	}
	if v, ok := str("enc_password"); ok {
		if c.EncPassword != "" && v != c.EncPassword {
			if old, _ := str("enc_password_old"); old != c.EncPassword {
				s.st.mu.Unlock()
				writeErr(w, 400, "修改加密密码需要输入原密码（旧的备份仍需要用旧密码解密）")
				return
			}
		}
		if len(v) < 8 {
			s.st.mu.Unlock()
			writeErr(w, 400, "加密密码至少 8 位")
			return
		}
		c.EncPassword = v
	}
	if v, ok := str("tg_token"); ok && !strings.Contains(v, "••") {
		c.TGToken = v
	}
	if v, ok := str("tg_chat"); ok {
		c.TGChat = v
	}
	if v, ok := str("webhook"); ok {
		c.Webhook = v
	}
	if v, ok := boolean("notify_success"); ok {
		c.NotifySuccess = v
	}
	if v, ok := boolean("notify_offline"); ok {
		c.NotifyOffline = v
	}
	if v, ok := str("ai_provider"); ok {
		switch v {
		case "openai", "anthropic", "openai_compat":
		default:
			v = "openai"
		}
		c.AIProvider = v
	}
	if v, ok := str("ai_base_url"); ok {
		c.AIBaseURL = strings.TrimRight(v, "/")
	}
	if v, ok := str("ai_key"); ok && !strings.Contains(v, "••") {
		c.AIKey = v
	}
	if v, ok := str("ai_model"); ok {
		c.AIModel = v
	}
	if v, ok := str("public_url"); ok {
		c.PublicURL = strings.TrimRight(v, "/")
	}
	if raw, ok := req["trash_days"]; ok {
		var days int
		if json.Unmarshal(raw, &days) == nil && days >= 1 && days <= 3650 {
			c.TrashDays = days
		}
	}
	s.st.Save()
	s.st.mu.Unlock()
	dropStorage()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleTestDrive(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	res, err := s.testDrive(ctx)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleListDrives(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	d, err := s.listSharedDrives(ctx)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, d)
}

func (s *Server) handleTestNotify(w http.ResponseWriter, r *http.Request) {
	if err := s.notify("🔔 GBackup 测试通知：通知通道工作正常", true); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Old string `json:"old"`
		New string `json:"new"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if len(req.New) < 8 {
		writeErr(w, 400, "新密码至少 8 位")
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	if !checkPassword(s.st.S.Settings.PasswordHash, req.Old) {
		writeErr(w, 400, "原密码不正确")
		return
	}
	s.st.S.Settings.PasswordHash = hashPassword(req.New)
	// sign out every other browser
	c, _ := r.Cookie("gb_session")
	for tok := range s.st.S.Sessions {
		if c == nil || tok != c.Value {
			delete(s.st.S.Sessions, tok)
		}
	}
	s.st.Save()
	writeJSON(w, 200, map[string]bool{"ok": true})
}
