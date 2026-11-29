package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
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
	a.DiskFree, a.DiskSize = h.DiskFree, h.DiskSize
	// Agent (re)started: anything it was running is gone.
	for _, rn := range s.st.S.Runs {
		if rn.AgentID == id && rn.Status == "running" {
			rn.Status, rn.Error, rn.Finished = "failed", "Agent 重启，任务中断", time.Now()
		}
	}
	s.st.Save()
	s.st.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true, "server_version": proto.Version})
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
			rn.Status, rn.Error, rn.Finished = "failed", err.Error(), time.Now()
			s.st.AppendLog(rn.ID, []string{"✖ " + err.Error()})
			s.st.Save()
			go s.notifyRun(rn.ID)
			continue
		}
		spec := j.JobSpec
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
	rn.Status, rn.Error, rn.Finished, rn.Phase = f.Status, f.Error, time.Now(), "done"
	if f.Snapshot != "" {
		rn.Snapshot = f.Snapshot
	}
	if f.Size > 0 {
		rn.Size = f.Size
		rn.Bytes = f.Size
	}
	if rn.Type == "backup" {
		if j := s.st.Job(rn.JobID); j != nil {
			j.LastRun, j.LastStatus = rn.Finished, rn.Status
			if rn.Status == "success" {
				j.LastSize = rn.Size
			}
		}
	}
	s.st.Save()
	s.st.mu.Unlock()
	go s.notifyRun(runID)
	invalidateStorage()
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
