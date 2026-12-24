package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAIModels(t *testing.T) {
	keys := []string{}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		key := r.Header.Get("X-Api-Key") + strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		keys = append(keys, key)
		switch {
		case key == "bad":
			w.WriteHeader(401)
			fmt.Fprint(w, `{"error":{"type":"authentication_error","message":"x"}}`)
		case r.URL.Path == "/models":
			fmt.Fprint(w, `{"data":[{"id":"gpt-old","created":1},{"id":"text-embedding-9","created":5},{"id":"gpt-new","created":9},{"id":"gpt-new-tts","created":9},{"id":"other-chat","created":2}]}`)
		case r.URL.Path == "/v1/models" && r.URL.Query().Get("after_id") == "":
			fmt.Fprint(w, `{"data":[{"type":"model","id":"claude-b","display_name":"Claude B","created_at":"2026-01-01T00:00:00Z","deprecated_at":null}],"has_more":true,"first_id":"claude-b","last_id":"claude-b"}`)
		case r.URL.Path == "/v1/models":
			fmt.Fprint(w, `{"data":[{"type":"model","id":"claude-a","display_name":"Claude A","created_at":"2025-01-01T00:00:00Z","deprecated_at":"2026-01-01T00:00:00Z"}],"has_more":false,"first_id":"claude-a","last_id":"claude-a"}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer api.Close()
	s := testServer(t)
	s.st.S.Settings.AIProvider, s.st.S.Settings.AIBaseURL, s.st.S.Settings.AIKey = "openai_compat", api.URL, "saved-secret-key"
	for _, c := range []struct {
		name, provider, url, key string
		code                     int
		want                     string
	}{
		{"claude, two pages", "anthropic", api.URL, "k", 200, `[{"id":"claude-b","name":"Claude B"},{"id":"claude-a","name":"Claude A 即将停用"}]`},
		{"openai", "openai", api.URL, "k", 200, `[{"id":"gpt-new"},{"id":"gpt-old"}]`},
		{"compatible, saved key", "openai_compat", api.URL + "/", "saved-••••••-key", 200, `[{"id":"gpt-new"},{"id":"other-chat"},{"id":"gpt-old"}]`},
		{"wrong key", "anthropic", api.URL, "bad", 400, "401"},
		{"no list", "openai_compat", api.URL + "/nope", "k", 400, "手动填写"},
		{"no key", "openai", api.URL, "", 400, "API Key"},
		{"saved key, other provider", "anthropic", api.URL, "saved-••••••-key", 400, "重新填写"},
		{"saved key, other address", "openai_compat", api.URL + "/x", "saved-••••••-key", 400, "重新填写"},
	} {
		keys = nil
		r := httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"ai_provider":%q,"ai_base_url":%q,"ai_key":%q}`, c.provider, c.url, c.key)))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.handleAIModels(w, r)
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.want) {
			t.Errorf("%s: %d %s", c.name, w.Code, w.Body)
		}
		if strings.HasPrefix(c.name, "saved key") && len(keys) > 0 {
			t.Errorf("%s: the saved key was sent", c.name)
		}
	}
}
