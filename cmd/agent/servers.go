package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"gbackup/internal/proto"
)

const (
	probeInterval = 10 * time.Second
	probeTTL      = 25 * time.Second // how long a panel counts as active after it last said so
)

// servers tracks the panels of a cluster and which of them this agent talks to.
type servers struct {
	mu   sync.Mutex
	list []string // the address given at install time first, then whatever the panel announced
	cur  string
	seen map[string]nodeSeen
}

type nodeSeen struct {
	proto.NodeInfo
	at time.Time
}

func newServers(cfg Config) *servers {
	s := &servers{cur: cfg.Server, seen: map[string]nodeSeen{}}
	s.set(cfg.Server, cfg.Servers)
	return s
}

// set replaces the list and reports whether it changed.
func (s *servers) set(first string, more []string) bool {
	list := []string{first}
	for _, u := range more {
		if u = strings.TrimRight(u, "/"); u != "" && !slices.Contains(list, u) {
			list = append(list, u)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.Equal(list, s.list) {
		return false
	}
	s.list = list
	if !slices.Contains(list, s.cur) {
		s.cur = first
	}
	return true
}

func (s *servers) current() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cur
}

func (s *servers) all() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.list)
}

// bestLocked returns the active panel with the highest term among recent probes, except not.
func (s *servers) bestLocked(not string) string {
	best, term := "", int64(-1)
	for _, u := range s.list {
		if n := s.seen[u]; u != not && n.Active && n.Term > term && time.Since(n.at) < probeTTL {
			best, term = u, n.Term
		}
	}
	return best
}

func (s *servers) seesActive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bestLocked("") != ""
}

// failed moves on from a panel that did not answer. Any other panel will do: a standby forwards
// requests to the active one.
func (s *servers) failed(u string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur != u || len(s.list) < 2 {
		return
	}
	next := s.bestLocked(u)
	if next == "" {
		next = s.list[(slices.Index(s.list, u)+1)%len(s.list)]
	}
	log.Printf("面板 %s 无法连接，改用 %s", u, next)
	s.cur = next
}

// probed records an answer (nil = none) and leaves a panel that has been replaced by a newer one.
func (s *servers) probed(u string, info *proto.NodeInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if info == nil {
		return // the previous answer expires on its own
	}
	s.seen[u] = nodeSeen{*info, time.Now()}
	cur := s.seen[s.cur]
	if best := s.bestLocked(s.cur); best != "" && cur.Active && s.seen[best].Term > cur.Term {
		log.Printf("主面板已切换到 %s", best)
		s.cur = best
	}
}

// probeLoop asks every panel of a cluster for its role. The answers steer this agent, and what it
// reports back is what standby panels base their decision to take over on.
func (a *Agent) probeLoop() {
	for ; ; time.Sleep(probeInterval) {
		list := a.srv.all()
		if len(list) < 2 {
			continue
		}
		probe := proto.NodeProbe{SeesActive: a.srv.seesActive()}
		var wg sync.WaitGroup
		for _, u := range list {
			wg.Go(func() {
				ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
				defer cancel()
				var info proto.NodeInfo
				if err := a.request(ctx, u, "POST", "/api/agent/node", probe, &info); err != nil {
					a.srv.probed(u, nil)
					return
				}
				a.srv.probed(u, &info)
			})
		}
		wg.Wait()
	}
}

// learnServers remembers the panels of the cluster, also across restarts.
func (a *Agent) learnServers(list []string) {
	if len(list) == 0 || !a.srv.set(a.cfg.Server, list) {
		return
	}
	log.Printf("面板地址：%s", strings.Join(a.srv.all(), "、"))
	if a.cfgPath == "" {
		return
	}
	a.cfg.Servers = list
	b, _ := json.MarshalIndent(a.cfg, "", "  ")
	tmp := a.cfgPath + ".tmp"
	err := os.WriteFile(tmp, b, 0o600)
	if err == nil {
		err = os.Rename(tmp, a.cfgPath)
	}
	if err != nil {
		log.Printf("保存面板地址失败: %v", err)
	}
}

// ---------- what this process is and was running ----------

type taskLog struct {
	mu     sync.Mutex
	active []string
	done   map[string]proto.Finish
	order  []string
}

func (l *taskLog) start(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.active = append(l.active, id)
}

func (l *taskLog) finish(id string, f proto.Finish) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.active = slices.DeleteFunc(l.active, func(x string) bool { return x == id })
	if l.done == nil {
		l.done = map[string]proto.Finish{}
	}
	l.done[id] = f
	if l.order = append(l.order, id); len(l.order) > 20 {
		delete(l.done, l.order[0])
		l.order = l.order[1:]
	}
}

// known reports whether a task was already accepted, so a panel that took over can't start it twice.
func (l *taskLog) known(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, done := l.done[id]
	return done || slices.Contains(l.active, id)
}

func (l *taskLog) fill(h *proto.Hello) {
	l.mu.Lock()
	defer l.mu.Unlock()
	h.Active = slices.Clone(l.active)
	h.Done = map[string]proto.Finish{}
	for id, f := range l.done {
		h.Done[id] = f
	}
}
