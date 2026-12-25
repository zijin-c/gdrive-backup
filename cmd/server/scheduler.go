package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"
)

// nextRun computes the next scheduled time strictly after `from`.
func nextRun(sc Schedule, from time.Time) time.Time {
	hm, err := time.ParseInLocation("15:04", sc.Time, time.Local)
	if err != nil {
		hm, _ = time.ParseInLocation("15:04", "03:30", time.Local)
	}
	at := func(d time.Time) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day(), hm.Hour(), hm.Minute(), 0, 0, time.Local)
	}
	switch sc.Kind {
	case "hourly":
		n := sc.Every
		if n <= 0 {
			n = 6
		}
		// anchor at midnight so "every 6h" lands on 00/06/12/18 (+ minute offset)
		base := time.Date(from.Year(), from.Month(), from.Day(), 0, hm.Minute(), 0, 0, time.Local)
		for t := base; ; t = t.Add(time.Duration(n) * time.Hour) {
			if t.After(from) {
				return t
			}
		}
	case "daily":
		t := at(from)
		if !t.After(from) {
			t = at(from.AddDate(0, 0, 1))
		}
		return t
	case "weekly":
		for i := 0; i < 8; i++ {
			d := from.AddDate(0, 0, i)
			if int(d.Weekday()) == sc.Weekday {
				if t := at(d); t.After(from) {
					return t
				}
			}
		}
		return at(from.AddDate(0, 0, 7))
	}
	return time.Time{}
}

func (s *Server) scheduler() {
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		s.schedTick()
		<-tick.C
	}
}

func (s *Server) schedTick() {
	if !s.active() {
		return
	}
	now := time.Now()
	var wake []string
	var offline []string
	s.st.mu.Lock()
	changed := s.st.bad != nil // try again
	for _, j := range s.st.S.Jobs {
		if !j.Enabled || j.Schedule.Kind == "manual" {
			continue
		}
		if j.NextRun.IsZero() {
			j.NextRun = nextRun(j.Schedule, now)
			changed = true
			continue
		}
		if now.Before(j.NextRun) {
			continue
		}
		if _, err := s.enqueueLocked(j, "schedule"); err == nil {
			wake = append(wake, j.AgentID)
		}
		j.NextRun = nextRun(j.Schedule, now)
		changed = true
	}
	// stale runs: queued > 24h (agent never came back) or running > 24h
	for _, r := range s.st.S.Runs {
		if (r.Status == "queued" && now.Sub(r.Created) > 24*time.Hour) ||
			(r.Status == "running" && now.Sub(r.Started) > 24*time.Hour && now.Sub(r.lastSeen) > time.Hour) {
			s.failRunLocked(r, "超时：服务器长时间未响应")
			changed = true
		}
	}
	if s.st.S.Settings.NotifyOffline {
		for _, a := range s.st.S.Agents {
			if !a.LastSeen.IsZero() && !a.Alerted && now.Sub(a.LastSeen) > 5*time.Minute {
				a.Alerted = true
				offline = append(offline, a.Name)
				changed = true
			}
		}
	}
	if changed {
		s.st.Save()
	}
	s.st.mu.Unlock()
	for _, id := range wake {
		s.wake(id)
	}
	for _, n := range offline {
		s.notify(fmt.Sprintf("🔴 服务器 %s 已离线超过 5 分钟", n), false)
	}
	go s.purgeExpiredTrash()
}

// ---------- notifications ----------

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

func (s *Server) notifyRun(runID string) {
	s.st.mu.Lock()
	r := s.st.Run(runID)
	if r == nil {
		s.st.mu.Unlock()
		return
	}
	v := s.runViewLocked(r)
	notifyOK := s.st.S.Settings.NotifySuccess
	s.st.mu.Unlock()
	kind := map[string]string{"backup": "备份", "restore": "还原"}[r.Type]
	var msg string
	if r.Status == "success" {
		if !notifyOK {
			return
		}
		msg = fmt.Sprintf("✅ %s成功\n服务器：%s\n任务：%s\n大小：%s\n耗时：%s", kind, v.AgentName, v.JobName,
			humanBytes(r.Size), r.Finished.Sub(r.Started).Round(time.Second))
	} else {
		msg = fmt.Sprintf("❌ %s失败\n服务器：%s\n任务：%s\n原因：%s", kind, v.AgentName, v.JobName, r.Error)
	}
	if err := s.notify(msg, false); err != nil {
		log.Printf("notify: %v", err)
	}
}

func (s *Server) notify(msg string, mustHaveChannel bool) error {
	s.st.mu.Lock()
	c := s.st.S.Settings
	s.st.mu.Unlock()
	if c.TGToken == "" && c.Webhook == "" {
		if mustHaveChannel {
			return errors.New("还没有配置任何通知渠道")
		}
		return nil
	}
	cl := &http.Client{Timeout: 15 * time.Second}
	var errs []error
	if c.TGToken != "" && c.TGChat != "" {
		resp, err := cl.PostForm("https://api.telegram.org/bot"+c.TGToken+"/sendMessage",
			url.Values{"chat_id": {c.TGChat}, "text": {msg}})
		if err != nil {
			errs = append(errs, fmt.Errorf("Telegram: %v", err))
		} else {
			if resp.StatusCode != 200 {
				errs = append(errs, fmt.Errorf("Telegram 返回 %s", resp.Status))
			}
			resp.Body.Close()
		}
	}
	if c.Webhook != "" {
		b, _ := json.Marshal(map[string]string{"text": msg, "content": msg, "msg_type": "text"})
		resp, err := cl.Post(c.Webhook, "application/json", bytes.NewReader(b))
		if err != nil {
			errs = append(errs, fmt.Errorf("Webhook: %v", err))
		} else {
			if resp.StatusCode >= 300 {
				errs = append(errs, fmt.Errorf("Webhook 返回 %s", resp.Status))
			}
			resp.Body.Close()
		}
	}
	return errors.Join(errs...)
}
