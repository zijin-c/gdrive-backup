package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"gbackup/internal/proto"
)

func (s *Server) agentAuth(h func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if tok == "" {
			writeErr(w, 401, "missing token")
			return
		}
		s.st.mu.Lock()
		a := s.st.AgentByToken(tok)
		var id string
		if a != nil {
			id = a.ID
			wasOffline := !isOnline(a)
			a.LastSeen = time.Now()
			a.IP = clientIP(r)
			if wasOffline && a.Alerted {
				a.Alerted = false
				go s.notify(fmt.Sprintf("🟢 服务器 %s 已重新上线", a.Name), false)
			}
		}
		s.st.mu.Unlock()
		if a == nil {
			writeErr(w, 401, "invalid token")
			return
		}
		h(w, r, id)
	}
}

func (s *Server) wake(agentID string) {
	s.wmu.Lock()
	ch := s.wakers[agentID]
	s.wmu.Unlock()
	if ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Agents push progress every 2 seconds while a run is active.
const runSilence = 2 * time.Minute

// wakeAll ends the wait of every polling agent.
func (s *Server) wakeAll() {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	for _, ch := range s.wakers {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (s *Server) handleAgentHello(w http.ResponseWriter, r *http.Request, id string) {
	var h proto.Hello
	if err := readJSON(r, &h); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.st.mu.Lock()
	a := s.st.Agent(id)
	if a == nil {
		s.st.mu.Unlock()
		writeErr(w, 404, "agent not found")
		return
	}
	a.Hostname, a.OS, a.Arch, a.Version, a.Rclone, a.Tools, a.Kernel = h.Hostname, h.OS, h.Arch, h.Version, h.Rclone, h.Tools, h.Kernel
	a.DiskFree, a.DiskSize, a.Build = h.DiskFree, h.DiskSize, h.Build
	// Agents say hello every 10 minutes, not only on startup. A new instance id means the process
	// restarted and whatever it was running is gone; otherwise only give up on runs that went silent
	// (the task never arrived, or an agent too old to send an instance id restarted).
	restarted := h.Instance != "" && h.Instance != a.Instance
	if h.Instance != "" { // "gbackup-agent install" says hello without one
		a.Instance = h.Instance
	}
	now := time.Now()
	for _, rn := range s.st.S.Runs {
		if rn.AgentID != id || (rn.Status != "running" && rn.Status != "queued") {
			continue
		}
		// After a failover this panel may have missed what the agent already told the previous one.
		if f, ok := h.Done[rn.ID]; ok {
			s.finishRunLocked(rn, f)
			continue
		}
		if slices.Contains(h.Active, rn.ID) {
			if rn.Status == "queued" {
				rn.Status, rn.Started = "running", now
			}
			rn.lastSeen = now
			continue
		}
		if rn.Status != "running" {
			continue
		}
		if restarted {
			s.failRunLocked(rn, "Agent 重启，任务中断")
		} else if now.Sub(rn.Started) > runSilence && now.Sub(rn.lastSeen) > runSilence {
			s.failRunLocked(rn, "Agent 长时间没有上报进度，任务可能已中断")
		}
	}
	s.st.Save()
	s.st.mu.Unlock()
	writeJSON(w, 200, proto.HelloReply{ServerVersion: proto.Version, Servers: s.cluster.urls(), AgentSum: agentSums()[h.Arch]})
}

// handleAgentPoll is a long-poll: returns as soon as there is work, or after ~25s.
func (s *Server) handleAgentPoll(w http.ResponseWriter, r *http.Request, id string) {
	ch := make(chan struct{}, 1)
	s.wmu.Lock()
	s.wakers[id] = ch
	s.wmu.Unlock()
	defer func() {
		s.wmu.Lock()
		if s.wakers[id] == ch {
			delete(s.wakers, id)
		}
		s.wmu.Unlock()
	}()

	deadline := time.NewTimer(25 * time.Second)
	defer deadline.Stop()
	for {
		if !s.active() { // became a standby meanwhile: the next poll is forwarded to the new active panel
			writeJSON(w, 200, proto.PollResponse{Tasks: []proto.Task{}})
			return
		}
		if tasks := s.collectTasks(id); len(tasks) > 0 {
			writeJSON(w, 200, proto.PollResponse{Tasks: tasks})
			return
		}
		select {
		case <-ch:
		case <-deadline.C:
			writeJSON(w, 200, proto.PollResponse{Tasks: []proto.Task{}})
			return
		case <-r.Context().Done():
			return
		}
	}
}

// snapshotPrefixesLocked returns the current and former name prefixes of a job's snapshots.
// Former ones come from the run history, so renames made before this existed are covered too.
func (s *Server) snapshotPrefixesLocked(j *Job) []string {
	out := []string{proto.Slug(j.Name)}
	for _, r := range s.st.S.Runs {
		if r.JobID != j.ID || r.Type != "backup" {
			continue
		}
		if p, _, ok := proto.ParseSnapshot(r.Snapshot); ok && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// prunePrefixesLocked drops the prefixes that another job storing into the same folder also uses.
func (s *Server) prunePrefixesLocked(j *Job) []string {
	out := s.snapshotPrefixesLocked(j)
	for _, o := range s.st.S.Jobs {
		if o.ID == j.ID || o.Folder != j.Folder {
			continue
		}
		theirs := s.snapshotPrefixesLocked(o)
		out = slices.DeleteFunc(out, func(p string) bool { return slices.Contains(theirs, p) })
	}
	return out
}

func (s *Server) collectTasks(agentID string) []proto.Task {
	var tasks []proto.Task
	s.wmu.Lock()
	for _, t := range s.rpcs[agentID] {
		tasks = append(tasks, *t)
	}
	delete(s.rpcs, agentID)
	s.wmu.Unlock()

	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	// one backup/restore at a time per agent
	for _, rn := range s.st.S.Runs {
		if rn.AgentID == agentID && rn.Status == "running" {
			return tasks
		}
	}
	for _, rn := range s.st.S.Runs {
		if rn.AgentID != agentID || rn.Status != "queued" {
			continue
		}
		j := s.st.Job(rn.JobID)
		if j == nil {
			rn.Status, rn.Error, rn.Finished = "failed", "任务已被删除", time.Now()
			continue
		}
		dc, err := s.driveConfLocked()
		if err != nil {
			s.st.AppendLog(rn.ID, []string{"✖ " + err.Error()})
			s.failRunLocked(rn, err.Error())
			s.st.Save()
			continue
		}
		spec := j.JobSpec
		if rn.Type == "backup" {
			if spec.PrunePrefixes = s.prunePrefixesLocked(j); len(spec.PrunePrefixes) == 0 {
				spec.KeepLast = 0 // can't tell our snapshots apart from another job's: delete nothing
				s.st.AppendLog(rn.ID, []string{"⚠ 同一存放目录下有其他同名任务，本次不清理旧快照。请给任务改名或更换存放目录"})
			}
		}
		t := proto.Task{ID: rn.ID, Type: rn.Type, RunID: rn.ID, Job: &spec, Drive: dc, Snapshot: rn.Snapshot, Target: rn.Target}
		if j.Encrypt || strings.HasSuffix(rn.Snapshot, ".enc") {
			t.EncKey = s.st.S.Settings.EncPassword
		}
		rn.Status, rn.Started, rn.Phase = "running", time.Now(), "starting"
		s.st.Save()
		tasks = append(tasks, t)
		break
	}
	return tasks
}

func (s *Server) handleAgentLog(w http.ResponseWriter, r *http.Request, id string) {
	var lp proto.LogPush
	if err := readJSON(r, &lp); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	runID := r.PathValue("id")
	s.st.mu.Lock()
	rn := s.st.Run(runID)
	if rn == nil || rn.AgentID != id {
		s.st.mu.Unlock()
		writeErr(w, 404, "run not found")
		return
	}
	rn.lastSeen = time.Now()
	if lp.Bytes > 0 {
		rn.Bytes = lp.Bytes
	}
	if lp.Phase != "" {
		rn.Phase = lp.Phase
	}
	s.st.mu.Unlock()
	s.st.AppendLog(runID, lp.Lines)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// finishRunLocked records the outcome of a run and sends the notification. The caller saves.
func (s *Server) finishRunLocked(rn *Run, f proto.Finish) {
	rn.Status, rn.Error, rn.Finished, rn.Phase = f.Status, f.Error, time.Now(), "done"
	if f.Snapshot != "" {
		rn.Snapshot = f.Snapshot
	}
	if f.Size > 0 {
		rn.Size, rn.Bytes = f.Size, f.Size
	}
	if rn.Type == "backup" {
		if j := s.st.Job(rn.JobID); j != nil {
			j.LastRun, j.LastStatus = rn.Finished, rn.Status
			if rn.Status == "success" {
				j.LastSize = rn.Size
			}
		}
	}
	go s.notifyRun(rn.ID)
	invalidateStorage()
}

func (s *Server) failRunLocked(rn *Run, msg string) {
	s.finishRunLocked(rn, proto.Finish{Status: "failed", Error: msg})
}

func (s *Server) handleAgentFinish(w http.ResponseWriter, r *http.Request, id string) {
	var f proto.Finish
	if err := readJSON(r, &f); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	runID := r.PathValue("id")
	s.st.mu.Lock()
	rn := s.st.Run(runID)
	if rn == nil || rn.AgentID != id {
		s.st.mu.Unlock()
		writeErr(w, 404, "run not found")
		return
	}
	s.finishRunLocked(rn, f)
	s.st.Save()
	s.st.mu.Unlock()
	s.wake(id) // there may be more queued work
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- RPC (filesystem browsing) ----------

func (s *Server) callRPC(ctx context.Context, agentID string, t *proto.Task) (*proto.RPCResult, error) {
	t.ID = newID(8)
	ch := make(chan *proto.RPCResult, 1)
	s.wmu.Lock()
	s.rpcs[agentID] = append(s.rpcs[agentID], t)
	s.rpcWait[t.ID] = ch
	s.wmu.Unlock()
	defer func() {
		s.wmu.Lock()
		delete(s.rpcWait, t.ID)
		if q := s.rpcs[agentID]; len(q) > 0 {
			kept := q[:0]
			for _, item := range q {
				if item.ID != t.ID {
					kept = append(kept, item)
				}
			}
			if len(kept) == 0 {
				delete(s.rpcs, agentID)
			} else {
				s.rpcs[agentID] = kept
			}
		}
		s.wmu.Unlock()
	}()
	s.wake(agentID)
	select {
	case res := <-ch:
		if res.Error != "" {
			return res, errors.New(res.Error)
		}
		return res, nil
	case <-time.After(15 * time.Second):
		return nil, errors.New("服务器响应超时")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Server) handleAgentRPC(w http.ResponseWriter, r *http.Request, id string) {
	var res proto.RPCResult
	if err := readJSON(r, &res); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.wmu.Lock()
	ch := s.rpcWait[r.PathValue("id")]
	s.wmu.Unlock()
	if ch != nil {
		select {
		case ch <- &res:
		default:
		}
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
