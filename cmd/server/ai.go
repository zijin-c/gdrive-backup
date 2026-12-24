package main

// AI assistant: a server-side tool loop so the API key never reaches the browser.
// Read-only tools run directly; anything that changes state is returned to the UI
// as a proposed action that the user has to confirm.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"gbackup/internal/proto"
)

const (
	defaultOpenAIModel   = "gpt-6.2-sol"
	defaultOpenAIBaseURL = "https://api.openai.com/v1"
	defaultClaudeModel   = "claude-opus-5-5"
)

type aiTool struct {
	Name  string
	Desc  string
	Props map[string]any
	Req   []string
	Label string // shown in the UI while the tool runs
}

var aiTools = []aiTool{
	{Name: "get_overview", Desc: "获取整体状态：服务器在线数、24 小时成功/失败次数、30 天成功率、最近运行、即将执行的任务。", Props: map[string]any{}, Label: "查看整体状态"},
	{Name: "list_agents", Desc: "列出所有服务器（Agent）：id、名称、主机名、系统、是否在线、最后心跳、磁盘、已安装工具（如 mysqldump、pg_dump、docker、zstd）。", Props: map[string]any{}, Label: "查询服务器列表"},
	{Name: "list_jobs", Desc: "列出所有备份任务及其配置、计划、上次运行状态、下次运行时间。", Props: map[string]any{}, Label: "查询备份任务"},
	{Name: "get_job", Desc: "获取单个任务的完整配置和最近 15 次运行。", Props: map[string]any{
		"job_id": map[string]any{"type": "string"}}, Req: []string{"job_id"}, Label: "查看任务详情"},
	{Name: "list_runs", Desc: "查询运行记录，可按状态（success/failed/running/queued）、任务、服务器过滤，按时间倒序。", Props: map[string]any{
		"status":   map[string]any{"type": "string", "enum": []string{"", "success", "failed", "running", "queued"}},
		"job_id":   map[string]any{"type": "string"},
		"agent_id": map[string]any{"type": "string"},
		"limit":    map[string]any{"type": "integer", "description": "默认 20，最多 100"}}, Label: "查询运行记录"},
	{Name: "get_run_log", Desc: "读取某次运行的日志（末尾约 8000 字符），用于分析失败原因。", Props: map[string]any{
		"run_id": map[string]any{"type": "string"}}, Req: []string{"run_id"}, Label: "读取运行日志"},
	{Name: "browse_server", Desc: "列出某台在线服务器上某个目录的内容（只读），用于了解服务器上有哪些需要备份的数据。", Props: map[string]any{
		"agent_id": map[string]any{"type": "string"},
		"path":     map[string]any{"type": "string", "description": "绝对路径，如 /var/www"}}, Req: []string{"agent_id", "path"}, Label: "浏览服务器目录"},
	{Name: "inspect_server", Desc: "只读巡检某台在线服务器：查看正在运行的 Docker 容器及挂载卷路径、运行中的 systemd 服务、监听端口进程、内存/负载以及常见数据目录，用于识别各个服务并定制单独的备份方案。", Props: map[string]any{
		"agent_id": map[string]any{"type": "string"}}, Req: []string{"agent_id"}, Label: "巡检服务器服务"},
	{Name: "list_snapshots", Desc: "列出某个任务在 Google Drive 上的快照（文件名、大小、时间）。", Props: map[string]any{
		"job_id": map[string]any{"type": "string"}}, Req: []string{"job_id"}, Label: "查询云端快照"},
	{Name: "get_storage", Desc: "获取云盘空间：总容量、已用、剩余（共享云端硬盘可能没有总容量上限）、备份占用，以及按服务器、按任务的占用排行和最大的快照。", Props: map[string]any{}, Label: "查看云盘空间"},
	{Name: "propose_action", Desc: `向用户提出一个需要确认的操作，界面会显示确认卡片，用户点击后才执行。所有会改变系统状态的操作都必须用这个工具，不要声称你已经执行了。
action 取值与 params：
- run_job: {job_id}
- set_job_enabled: {job_id, enabled}
- create_job: {agent_id, name, folder（可选，留空自动放入 VPS/服务器名/任务名）, paths[], excludes[], schedule{kind: daily|hourly|weekly|manual, every, time:"HH:MM", weekday:0-6}, keep_last, compression: zstd|gzip|none, low_resource（布尔，小配置/跑业务服务器推荐 true）, encrypt, db_type: ""|mysql|postgres|custom, db_names, db_args, pre_cmd, post_cmd}（用户会在编辑器里检查后保存）
- update_job: {job_id, 以及要修改的字段（同 create_job）}（用户会在编辑器里检查后保存）
- delete_job: {job_id}
- restore_snapshot: {job_id, snapshot, target（以 / 开头的目录，推荐新目录）, agent_id（可选，默认原服务器）}`,
		Props: map[string]any{
			"action": map[string]any{"type": "string", "enum": []string{"run_job", "set_job_enabled", "create_job", "update_job", "delete_job", "restore_snapshot"}},
			"title":  map[string]any{"type": "string", "description": "卡片标题，一句话说明要做什么"},
			"reason": map[string]any{"type": "string", "description": "为什么建议这样做（简短）"},
			"params": map[string]any{"type": "object"}},
		Req: []string{"action", "title", "params"}, Label: "准备操作建议"},
}

func aiToolLabel(name string) string {
	for _, t := range aiTools {
		if t.Name == name {
			return t.Label
		}
	}
	return name
}

func (s *Server) aiSystemPrompt() string {
	now := time.Now()
	return `你是 GBackup 的运维助手。GBackup 是一个把多台 Linux 服务器的数据备份到 Google Workspace 共享云端硬盘的系统：
面板负责调度，每台服务器上的 Agent 执行 tar | zstd | (openssl 加密) | rclone 流式上传，按「保留最近 N 份」自动清理。

工作方式：
- 先用工具查询真实数据再回答，不要编造 id、路径或数字。
- 任何会改变系统的操作（运行、创建、修改、暂停、删除任务、还原）都通过 propose_action 提给用户确认；一次回复里可以提多个。不要说「已经帮你执行了」。
- 分析失败时读取日志，指出具体原因和可操作的修复办法（命令、配置）。
- 设计备份方案或用户询问服务器跑了哪些服务时，先调用 inspect_server 只读巡检运行中的 Docker 容器（及挂载卷）、systemd 服务和监听端口，再按需用 browse_server 查看具体目录；排除 node_modules、缓存、日志等无用数据；对低配置或跑线上业务的服务器推荐开启 low_resource（低资源占用模式）。
- 回答简洁、直接，用用户使用的语言。可以用 Markdown（列表、粗体、行内代码、代码块、表格）。不要使用 emoji。
- 绝不输出任何令牌、密钥或密码。

当前时间：` + now.Format("2006-01-02 15:04 (Mon) MST")
}

// ---------- tool execution ----------

func (s *Server) execAITool(ctx context.Context, name string, raw json.RawMessage, emit func(map[string]any)) string {
	var in map[string]any
	json.Unmarshal(raw, &in)
	str := func(k string) string { v, _ := in[k].(string); return strings.TrimSpace(v) }
	out := func(v any) string { b, _ := json.Marshal(v); return string(b) }

	switch name {
	case "get_overview":
		rec := httptestRecorder()
		s.handleOverview(rec, nil)
		return rec.String()

	case "list_agents":
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		var list []map[string]any
		for _, a := range s.st.S.Agents {
			list = append(list, map[string]any{"id": a.ID, "name": a.Name, "hostname": a.Hostname, "os": a.OS, "arch": a.Arch,
				"online": isOnline(a), "last_seen": a.LastSeen, "ip": a.IP, "tools": a.Tools, "rclone": a.Rclone,
				"disk_free": humanBytes(a.DiskFree), "disk_size": humanBytes(a.DiskSize)})
		}
		return out(list)

	case "list_jobs":
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		var list []any
		for _, j := range s.st.S.Jobs {
			list = append(list, s.jobBriefLocked(j))
		}
		return out(list)

	case "get_job":
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		j := s.st.Job(str("job_id"))
		if j == nil {
			return `{"error":"任务不存在"}`
		}
		runs := []any{}
		for _, r := range s.st.RunsNewestFirst() {
			if r.JobID == j.ID && len(runs) < 15 {
				runs = append(runs, s.runBriefLocked(r))
			}
		}
		return out(map[string]any{"job": s.jobBriefLocked(j), "recent_runs": runs})

	case "list_runs":
		limit := 20
		if f, ok := in["limit"].(float64); ok && f > 0 {
			limit = min(int(f), 100)
		}
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		runs := []any{}
		for _, r := range s.st.RunsNewestFirst() {
			if st := str("status"); st != "" && r.Status != st {
				continue
			}
			if v := str("job_id"); v != "" && r.JobID != v {
				continue
			}
			if v := str("agent_id"); v != "" && r.AgentID != v {
				continue
			}
			runs = append(runs, s.runBriefLocked(r))
			if len(runs) >= limit {
				break
			}
		}
		return out(runs)

	case "get_run_log":
		log := s.st.ReadLog(str("run_id"))
		if log == "" {
			return `{"error":"没有这条记录的日志"}`
		}
		if len(log) > 8000 {
			log = "…\n" + truncTailUTF8(log, 8000)
		}
		return log

	case "browse_server":
		id, p := str("agent_id"), str("path")
		if p == "" {
			p = "/"
		}
		s.st.mu.Lock()
		a := s.st.Agent(id)
		online := a != nil && isOnline(a)
		s.st.mu.Unlock()
		if !online {
			return `{"error":"服务器不存在或不在线"}`
		}
		res, err := s.callRPC(ctx, id, &proto.Task{Type: "fs", Path: p})
		if err != nil {
			return out(map[string]string{"error": err.Error()})
		}
		var lines []string
		for i, e := range res.Entries {
			if i >= 200 {
				lines = append(lines, fmt.Sprintf("…（共 %d 项，只显示前 200）", len(res.Entries)))
				break
			}
			if e.Dir {
				lines = append(lines, e.Name+"/")
			} else {
				lines = append(lines, fmt.Sprintf("%s  %s", e.Name, humanBytes(e.Size)))
			}
		}
		return res.Path + "\n" + strings.Join(lines, "\n")

	case "inspect_server":
		id := str("agent_id")
		s.st.mu.Lock()
		a := s.st.Agent(id)
		online := a != nil && isOnline(a)
		s.st.mu.Unlock()
		if !online {
			return `{"error":"服务器不存在或不在线"}`
		}
		res, err := s.callRPC(ctx, id, &proto.Task{Type: "inspect"})
		if err != nil {
			return out(map[string]string{"error": err.Error() + "（如果该服务器 Agent 还是旧版本，请先重新执行安装命令升级 Agent）"})
		}
		if res.Text == "" {
			return `{"error":"未获取到巡检结果（请确认该服务器 Agent 已升级到最新版本）"}`
		}
		return res.Text

	case "list_snapshots":
		folder, ok := s.jobFolder(str("job_id"))
		if !ok {
			return `{"error":"任务不存在"}`
		}
		c, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		snaps, err := s.listSnapshots(c, folder)
		if err != nil {
			return out(map[string]string{"error": err.Error()})
		}
		var list []any
		for _, sn := range snaps {
			list = append(list, map[string]any{"name": sn.Name, "size": humanBytes(sn.Size), "time": sn.ModTime.Local().Format("2006-01-02 15:04"), "encrypted": sn.Encrypted})
		}
		return out(list)

	case "get_storage":
		storageMu.Lock()
		info := storageCache
		storageMu.Unlock()
		if info == nil || time.Since(info.Updated) > 5*time.Minute {
			c, cancel := context.WithTimeout(ctx, 90*time.Second)
			info = s.computeStorage(c)
			cancel()
			storageMu.Lock()
			storageCache = info
			storageMu.Unlock()
		}
		groups := func(gs []usageGroup) []string {
			var o []string
			for _, g := range gs {
				o = append(o, fmt.Sprintf("%s: %s（%d 个文件）", g.Name, humanBytes(g.Bytes), g.Files))
			}
			return o
		}
		total := "未知（Workspace 共享存储池）"
		if info.Total > 0 {
			total = humanBytes(info.Total)
		}
		return out(map[string]any{"total": total, "used": humanBytes(info.Used), "free": humanBytes(info.Free), "trashed": humanBytes(info.Trashed),
			"backup_bytes": humanBytes(info.Backup), "snapshots": info.Snapshots, "by_server": groups(info.Agents), "by_job": groups(info.Jobs), "error": info.Error})

	case "propose_action":
		act := map[string]any{"action": str("action"), "title": str("title"), "reason": str("reason"), "params": in["params"]}
		if act["action"] == "" {
			return `{"error":"缺少 action"}`
		}
		emit(map[string]any{"t": "action", "action": act})
		return `{"ok":true,"note":"确认卡片已展示给用户，是否执行由用户决定。"}`
	}
	return `{"error":"未知工具"}`
}

func (s *Server) jobBriefLocked(j *Job) map[string]any {
	v := s.jobViewLocked(j)
	m := map[string]any{"id": j.ID, "name": j.Name, "agent_id": j.AgentID, "agent_name": v.AgentName, "agent_online": v.AgentOnline,
		"paths": j.Paths, "excludes": j.Excludes, "schedule": j.Schedule, "enabled": j.Enabled, "keep_last": j.KeepLast,
		"compression": j.Compression, "encrypt": j.Encrypt, "db_type": j.DBType, "db_names": j.DBNames,
		"last_status": j.LastStatus, "last_size": humanBytes(j.LastSize), "active": v.Active, "folder": j.Folder}
	if !j.LastRun.IsZero() {
		m["last_run"] = j.LastRun.Local().Format("2006-01-02 15:04")
	}
	if j.Enabled && j.Schedule.Kind != "manual" && !j.NextRun.IsZero() {
		m["next_run"] = j.NextRun.Local().Format("2006-01-02 15:04")
	}
	if j.PreCmd != "" {
		m["pre_cmd"] = j.PreCmd
	}
	if j.PostCmd != "" {
		m["post_cmd"] = j.PostCmd
	}
	return m
}

func (s *Server) runBriefLocked(r *Run) map[string]any {
	v := s.runViewLocked(r)
	m := map[string]any{"id": r.ID, "type": r.Type, "job": v.JobName, "job_id": r.JobID, "agent": v.AgentName, "status": r.Status,
		"trigger": r.Trigger, "created": r.Created.Local().Format("2006-01-02 15:04:05"), "size": humanBytes(r.Size)}
	if r.Error != "" {
		m["error"] = r.Error
	}
	if !r.Started.IsZero() && !r.Finished.IsZero() {
		m["duration"] = r.Finished.Sub(r.Started).Round(time.Second).String()
	}
	if r.Snapshot != "" {
		m["snapshot"] = r.Snapshot
	}
	return m
}

// tiny ResponseWriter to reuse JSON handlers
type recorder struct {
	h   http.Header
	buf bytes.Buffer
}

func httptestRecorder() *recorder               { return &recorder{h: http.Header{}} }
func (r *recorder) Header() http.Header         { return r.h }
func (r *recorder) Write(b []byte) (int, error) { return r.buf.Write(b) }
func (r *recorder) WriteHeader(int)             {}
func (r *recorder) String() string              { return r.buf.String() }

// ---------- chat endpoint ----------

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type aiConf struct{ Provider, BaseURL, Key, Model string }

func (s *Server) aiConfig() (aiConf, error) {
	s.st.mu.Lock()
	c := s.st.S.Settings
	s.st.mu.Unlock()
	if c.AIKey == "" {
		return aiConf{}, errors.New("还没有配置 AI 助手的 API Key（设置 → AI 助手）")
	}
	cf := aiConf{Provider: c.AIProvider, BaseURL: strings.TrimRight(c.AIBaseURL, "/"), Key: c.AIKey, Model: c.AIModel}
	if cf.Provider == "" {
		cf.Provider = "openai"
	}
	if cf.Model == "" {
		switch cf.Provider {
		case "anthropic":
			cf.Model = defaultClaudeModel
		case "openai":
			cf.Model = defaultOpenAIModel
		default:
			return cf, errors.New("请在设置中填写模型名称")
		}
	}
	if cf.Provider == "openai" && cf.BaseURL == "" {
		cf.BaseURL = defaultOpenAIBaseURL
	}
	if cf.Provider == "openai_compat" && cf.BaseURL == "" {
		return cf, errors.New("请在设置中填写 Base URL")
	}
	return cf, nil
}

func (s *Server) handleAIChat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Messages []chatMsg `json:"messages"`
	}
	if err := readJSON(r, &req); err != nil || len(req.Messages) == 0 {
		writeErr(w, 400, "消息为空")
		return
	}
	if len(req.Messages) > 24 {
		req.Messages = req.Messages[len(req.Messages)-24:]
	}
	cf, err := s.aiConfig()
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, _ := w.(http.Flusher)
	enc := json.NewEncoder(w)
	emit := func(ev map[string]any) {
		enc.Encode(ev)
		if flusher != nil {
			flusher.Flush()
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	switch cf.Provider {
	case "anthropic":
		err = s.chatAnthropic(ctx, cf, req.Messages, emit)
	case "openai":
		err = s.chatOpenAIResponses(ctx, cf, req.Messages, emit)
	default:
		err = s.chatOpenAI(ctx, cf, req.Messages, emit)
	}
	if err != nil {
		emit(map[string]any{"t": "error", "error": err.Error()})
	}
	emit(map[string]any{"t": "done"})
}

const maxAISteps = 10

// ---------- Claude (official SDK) ----------

// Models that accept the server-side refusal fallback.
func supportsFallbacks(model string) bool {
	switch model {
	case "claude-opus-5-6", "claude-sonnet-5-6", "claude-opus-5-5", "claude-opus-5", "claude-fable-5-2", "claude-fable-5-1", "claude-sonnet-5-5":
		return true
	}
	return false
}

func (s *Server) chatAnthropic(ctx context.Context, cf aiConf, history []chatMsg, emit func(map[string]any)) error {
	opts := []option.RequestOption{option.WithAPIKey(cf.Key)}
	if cf.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(cf.BaseURL))
	}
	client := anthropic.NewClient(opts...)

	var tools []anthropic.BetaToolUnionParam
	for _, t := range aiTools {
		tp := anthropic.BetaToolParam{
			Name:        t.Name,
			Description: anthropic.String(t.Desc),
			InputSchema: anthropic.BetaToolInputSchemaParam{Properties: t.Props, Required: t.Req},
		}
		tools = append(tools, anthropic.BetaToolUnionParam{OfTool: &tp})
	}
	var msgs []anthropic.BetaMessageParam
	for _, m := range history {
		if strings.TrimSpace(m.Content) == "" {
			continue
		}
		if m.Role == "assistant" {
			msgs = append(msgs, anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{
				Content: []anthropic.BetaContentBlockParamUnion{anthropic.NewBetaTextBlock(m.Content)},
			}})
		} else {
			msgs = append(msgs, anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(m.Content)))
		}
	}

	for step := 0; step < maxAISteps; step++ {
		params := anthropic.BetaMessageNewParams{
			Model:     cf.Model,
			MaxTokens: 16000,
			System:    []anthropic.BetaTextBlockParam{{Text: s.aiSystemPrompt()}},
			Messages:  msgs,
			Tools:     tools,
		}
		if supportsFallbacks(cf.Model) {
			params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
			params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		}
		resp, err := client.Beta.Messages.New(ctx, params)
		if err != nil {
			return friendlyAIError(err)
		}
		if resp.StopReason == anthropic.BetaStopReasonRefusal {
			return errors.New("模型拒绝了这个请求，换个说法试试")
		}
		msgs = append(msgs, resp.ToParam())

		var results []anthropic.BetaContentBlockParamUnion
		for _, block := range resp.Content {
			switch b := block.AsAny().(type) {
			case anthropic.BetaTextBlock:
				if strings.TrimSpace(b.Text) != "" {
					emit(map[string]any{"t": "text", "text": b.Text})
				}
			case anthropic.BetaToolUseBlock:
				emit(map[string]any{"t": "step", "label": aiToolLabel(b.Name), "tool": b.Name})
				res := s.execAITool(ctx, b.Name, json.RawMessage(b.JSON.Input.Raw()), emit)
				results = append(results, anthropic.NewBetaToolResultBlock(b.ID, res, strings.HasPrefix(res, `{"error"`)))
			}
		}
		if resp.StopReason != anthropic.BetaStopReasonToolUse || len(results) == 0 {
			return nil
		}
		msgs = append(msgs, anthropic.NewBetaUserMessage(results...))
	}
	emit(map[string]any{"t": "text", "text": "（步骤太多，先停在这里。可以继续追问。）"})
	return nil
}

func friendlyAIError(err error) error {
	var apierr *anthropic.Error
	if errors.As(err, &apierr) {
		switch apierr.StatusCode {
		case 401:
			return errors.New("API Key 无效（401）")
		case 403:
			return errors.New("没有权限使用该模型（403）")
		case 404:
			return errors.New("模型或接口地址不存在（404），检查模型名称和 Base URL")
		case 429:
			return errors.New("请求太频繁或额度不足（429），稍后再试")
		}
		if apierr.StatusCode >= 500 {
			return fmt.Errorf("AI 服务暂时不可用（%d），稍后再试", apierr.StatusCode)
		}
	}
	msg := err.Error()
	if len(msg) > 400 {
		msg = truncHeadUTF8(msg, 400)
	}
	return errors.New(msg)
}

// ---------- OpenAI official (/v1/responses, supports GPT-6/GPT-5 reasoning + tools) ----------

func (s *Server) chatOpenAIResponses(ctx context.Context, cf aiConf, history []chatMsg, emit func(map[string]any)) error {
	var tools []map[string]any
	for _, t := range aiTools {
		schema := map[string]any{"type": "object", "properties": t.Props}
		if len(t.Req) > 0 {
			schema["required"] = t.Req
		}
		tools = append(tools, map[string]any{
			"type":        "function",
			"name":        t.Name,
			"description": t.Desc,
			"parameters":  schema,
		})
	}
	var input []any
	for _, m := range history {
		if strings.TrimSpace(m.Content) == "" {
			continue
		}
		role := "user"
		if m.Role == "assistant" {
			role = "assistant"
		}
		input = append(input, map[string]any{"role": role, "content": m.Content})
	}
	cl := &http.Client{Timeout: 3 * time.Minute}
	prevID := ""
	for step := 0; step < maxAISteps; step++ {
		payload := map[string]any{
			"model":        cf.Model,
			"instructions": s.aiSystemPrompt(),
			"input":        input,
			"tools":        tools,
		}
		if prevID != "" {
			payload["previous_response_id"] = prevID
		}
		body, _ := json.Marshal(payload)
		req, _ := http.NewRequestWithContext(ctx, "POST", cf.BaseURL+"/responses", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+cf.Key)
		resp, err := cl.Do(req)
		if err != nil {
			return fmt.Errorf("无法连接 %s：%v", cf.BaseURL, err)
		}
		rb, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode != 200 {
			msg := string(rb)
			if len(msg) > 400 {
				msg = truncHeadUTF8(msg, 400)
			}
			return fmt.Errorf("AI 接口返回 %s：%s", resp.Status, msg)
		}
		var rr struct {
			ID     string `json:"id"`
			Output []struct {
				Type      string `json:"type"`
				CallID    string `json:"call_id"`
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
				Content   []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"output"`
		}
		if err := json.Unmarshal(rb, &rr); err != nil {
			return errors.New("AI 接口返回了无法解析的内容")
		}
		prevID = rr.ID
		var nextInput []any
		for _, item := range rr.Output {
			switch item.Type {
			case "message":
				for _, c := range item.Content {
					if strings.TrimSpace(c.Text) != "" {
						emit(map[string]any{"t": "text", "text": c.Text})
					}
				}
			case "function_call":
				emit(map[string]any{"t": "step", "label": aiToolLabel(item.Name), "tool": item.Name})
				args := item.Arguments
				if args == "" {
					args = "{}"
				}
				res := s.execAITool(ctx, item.Name, json.RawMessage(args), emit)
				nextInput = append(nextInput, map[string]any{
					"type":    "function_call_output",
					"call_id": item.CallID,
					"output":  res,
				})
			}
		}
		if len(nextInput) == 0 {
			return nil
		}
		input = nextInput
	}
	emit(map[string]any{"t": "text", "text": "（步骤太多，先停在这里。可以继续追问。）"})
	return nil
}

// ---------- OpenAI-compatible (DeepSeek / Qwen / Kimi / OpenRouter …) ----------

func (s *Server) chatOpenAI(ctx context.Context, cf aiConf, history []chatMsg, emit func(map[string]any)) error {
	var tools []map[string]any
	for _, t := range aiTools {
		schema := map[string]any{"type": "object", "properties": t.Props}
		if len(t.Req) > 0 {
			schema["required"] = t.Req
		}
		tools = append(tools, map[string]any{"type": "function", "function": map[string]any{
			"name": t.Name, "description": t.Desc, "parameters": schema}})
	}
	msgs := []any{map[string]string{"role": "system", "content": s.aiSystemPrompt()}}
	for _, m := range history {
		if strings.TrimSpace(m.Content) != "" {
			role := "user"
			if m.Role == "assistant" {
				role = "assistant"
			}
			msgs = append(msgs, map[string]string{"role": role, "content": m.Content})
		}
	}
	cl := &http.Client{Timeout: 3 * time.Minute}
	noReason := cf.Provider == "openai" && strings.HasPrefix(cf.Model, "gpt-6")
	for step := 0; step < maxAISteps; step++ {
		payload := map[string]any{"model": cf.Model, "messages": msgs, "tools": tools}
		if noReason {
			payload["reasoning_effort"] = "none"
		}
		var rb []byte
		var statusCode int
		var status string
		for attempt := 0; attempt < 2; attempt++ {
			body, _ := json.Marshal(payload)
			req, _ := http.NewRequestWithContext(ctx, "POST", cf.BaseURL+"/chat/completions", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+cf.Key)
			resp, err := cl.Do(req)
			if err != nil {
				return fmt.Errorf("无法连接 %s：%v", cf.BaseURL, err)
			}
			rb, _ = io.ReadAll(io.LimitReader(resp.Body, 8<<20))
			resp.Body.Close()
			statusCode, status = resp.StatusCode, resp.Status
			if statusCode == 400 && !noReason && strings.Contains(string(rb), "reasoning_effort") {
				noReason = true
				payload["reasoning_effort"] = "none"
				continue
			}
			break
		}
		if statusCode != 200 {
			msg := string(rb)
			if len(msg) > 400 {
				msg = truncHeadUTF8(msg, 400)
			}
			return fmt.Errorf("AI 接口返回 %s：%s", status, msg)
		}
		var cr struct {
			Choices []struct {
				Message      json.RawMessage `json:"message"`
				FinishReason string          `json:"finish_reason"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(rb, &cr); err != nil || len(cr.Choices) == 0 {
			return errors.New("AI 接口返回了无法解析的内容")
		}
		var m struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		}
		json.Unmarshal(cr.Choices[0].Message, &m)
		// keep the assistant message as returned (some providers add extra fields such as reasoning_content)
		var raw map[string]any
		json.Unmarshal(cr.Choices[0].Message, &raw)
		delete(raw, "reasoning_content")
		msgs = append(msgs, raw)
		if strings.TrimSpace(m.Content) != "" {
			emit(map[string]any{"t": "text", "text": m.Content})
		}
		if len(m.ToolCalls) == 0 {
			return nil
		}
		for _, tc := range m.ToolCalls {
			emit(map[string]any{"t": "step", "label": aiToolLabel(tc.Function.Name), "tool": tc.Function.Name})
			args := tc.Function.Arguments
			if args == "" {
				args = "{}"
			}
			res := s.execAITool(ctx, tc.Function.Name, json.RawMessage(args), emit)
			msgs = append(msgs, map[string]string{"role": "tool", "tool_call_id": tc.ID, "content": res})
		}
	}
	emit(map[string]any{"t": "text", "text": "（步骤太多，先停在这里。可以继续追问。）"})
	return nil
}

func (s *Server) handleTestAI(w http.ResponseWriter, r *http.Request) {
	cf, err := s.aiConfig()
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	var text string
	collect := func(ev map[string]any) {
		if ev["t"] == "text" {
			text += fmt.Sprint(ev["text"])
		}
	}
	hist := []chatMsg{{Role: "user", Content: "连接测试：请不要调用任何工具，只用一句话回复「连接正常」并说出你是什么模型。"}}
	switch cf.Provider {
	case "anthropic":
		err = s.chatAnthropic(ctx, cf, hist, collect)
	case "openai":
		err = s.chatOpenAIResponses(ctx, cf, hist, collect)
	default:
		err = s.chatOpenAI(ctx, cf, hist, collect)
	}
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"reply": strings.TrimSpace(text), "model": cf.Model, "provider": cf.Provider})
}
