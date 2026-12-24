package main

// Lists the models an API key can use, for the model field on the settings page.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

type aiModel struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

const maxListedModels = 1000

// /models of OpenAI and compatible services also lists models that can't hold a conversation.
var (
	notChatModel    = regexp.MustCompile(`(?i)(embed|rerank|whisper|tts|transcribe|realtime|audio|image|dall-e|moderation|sora|instruct|davinci|babbage)`)
	openAIChatModel = regexp.MustCompile(`^(gpt-|chatgpt-|o\d)`)
)

func listClaudeModels(ctx context.Context, cf aiConf) ([]aiModel, error) {
	opts := []option.RequestOption{option.WithAPIKey(cf.Key)}
	if cf.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(cf.BaseURL))
	}
	client := anthropic.NewClient(opts...)
	out := []aiModel{}
	it := client.Models.ListAutoPaging(ctx, anthropic.ModelListParams{Limit: anthropic.Int(100)})
	for it.Next() && len(out) < maxListedModels { // newest first
		m := it.Current()
		name := m.DisplayName
		if !m.DeprecatedAt.IsZero() {
			name = strings.TrimSpace(name + " 即将停用")
		}
		out = append(out, aiModel{m.ID, name})
	}
	return out, it.Err()
}

type httpStatusError int

func (e httpStatusError) Error() string { return fmt.Sprintf("接口返回 %d", int(e)) }

func listOpenAIModels(ctx context.Context, cf aiConf) ([]aiModel, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", cf.BaseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+cf.Key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, httpStatusError(resp.StatusCode)
	}
	var in struct {
		Data []struct {
			ID      string  `json:"id"`
			Name    string  `json:"name"`
			Created float64 `json:"created"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&in); err != nil {
		return nil, errors.New("接口返回的不是模型列表，请检查 Base URL")
	}
	sort.SliceStable(in.Data, func(i, j int) bool { return in.Data[i].Created > in.Data[j].Created })
	all, chat := []aiModel{}, []aiModel{}
	for _, m := range in.Data {
		if m.ID == "" || len(all) >= maxListedModels {
			continue
		}
		e := aiModel{ID: m.ID}
		if m.Name != m.ID {
			e.Name = m.Name
		}
		all = append(all, e)
		if !notChatModel.MatchString(m.ID) && (cf.Provider != "openai" || openAIChatModel.MatchString(m.ID)) {
			chat = append(chat, e)
		}
	}
	if len(chat) == 0 {
		return all, nil
	}
	return chat, nil
}

func modelListError(err error) error {
	code := 0
	var status httpStatusError
	var apierr *anthropic.Error
	if errors.As(err, &status) {
		code = int(status)
	} else if errors.As(err, &apierr) {
		code = apierr.StatusCode
	}
	switch {
	case code == 401:
		return errors.New("API Key 无效（401），请确认它属于当前选择的接口")
	case code == 403:
		return errors.New("这个 API Key 没有查看模型列表的权限（403）")
	case code == 404 || code == 405:
		return fmt.Errorf("这个接口不提供模型列表（%d），请手动填写模型名称", code)
	case code == 429:
		return errors.New("请求太频繁或额度不足（429），稍后再试")
	case code > 0:
		return fmt.Errorf("获取模型列表失败（%d）", code)
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("连接超时，请检查 Base URL")
	}
	return errors.New(truncHeadUTF8(err.Error(), 300))
}

func aiBaseURL(provider, u string) string {
	u = strings.TrimRight(strings.TrimSpace(u), "/")
	switch {
	case u == "" && provider == "openai":
		return defaultOpenAIBaseURL
	case u == "" && provider == "anthropic":
		return "https://api.anthropic.com"
	}
	return u
}

// handleAIModels works on what is in the form, which may not be saved yet.
func (s *Server) handleAIModels(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Provider string `json:"ai_provider"`
		BaseURL  string `json:"ai_base_url"`
		Key      string `json:"ai_key"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	cf := aiConf{Provider: req.Provider, BaseURL: aiBaseURL(req.Provider, req.BaseURL), Key: strings.TrimSpace(req.Key)}
	if cf.BaseURL == "" {
		writeErr(w, 400, "请先填写 Base URL")
		return
	}
	if strings.Contains(cf.Key, "••") { // the saved key, which must only go where it was saved for
		s.st.mu.Lock()
		c := s.st.S.Settings
		s.st.mu.Unlock()
		saved := c.AIProvider
		if saved == "" {
			saved = "openai"
		}
		if saved != cf.Provider || aiBaseURL(saved, c.AIBaseURL) != cf.BaseURL {
			writeErr(w, 400, "接口或地址已更改，请重新填写对应的 API Key")
			return
		}
		cf.Key = c.AIKey
	}
	if cf.Key == "" {
		writeErr(w, 400, "请先填写 API Key")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	list := listOpenAIModels
	if cf.Provider == "anthropic" {
		list = listClaudeModels
	}
	models, err := list(ctx, cf)
	if err != nil {
		writeErr(w, 400, modelListError(err).Error())
		return
	}
	writeJSON(w, 200, map[string]any{"models": models})
}
