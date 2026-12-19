package srvconfig

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

const aiBlock = `"ai": {
  "enabled": true,
  "providers": [
    {"id": "anthropic", "kind": "anthropic", "locality": "external", "api_key_env": "ANTHROPIC_API_KEY",
     "models": ["claude-opus-5-5", "claude-haiku-5-5"], "fallbacks": "default"},
    {"id": "local", "kind": "openai_compat", "locality": "private", "base_url": "http://vllm.ai.svc:8000/v1", "models": ["m"]}
  ],
  "default": {"provider": "anthropic", "model": "claude-opus-5-5", "effort": "medium", "fast_model": "claude-haiku-5-5"},
  "limits": {"max_tool_calls": 8},
  "budgets": {"user_day_micro_usd": 5000000, "tenant_day_micro_usd": 50000000},
  "prices": {
    "claude-opus-5-5": {"input_micro_usd": 5000000, "output_micro_usd": 25000000},
    "claude-haiku-5-5": {"input_micro_usd": 1000000, "output_micro_usd": 5000000}
  },
  "egress": {"allowed_hosts": ["api.anthropic.com"]}
}`

func withAI(block string) string {
	return strings.Replace(validConfig, `"session_key_env": "MITOSHI_SESSION_KEY"`, `"session_key_env": "MITOSHI_SESSION_KEY", `+block, 1)
}

func TestParseConfigAI(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(strings.NewReader(withAI(aiBlock)))
	if err != nil {
		t.Fatal(err)
	}
	if !c.AI.Enabled || len(c.AI.Providers) != 2 || c.AI.Default.Model != "claude-opus-5-5" {
		t.Fatalf("ai = %+v", c.AI)
	}
}

func TestParseConfigAIRejectsInvalid(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, from, to, want string }{
		{"unknown kind", `"kind": "anthropic"`, `"kind": "gpt-magic"`, `unknown kind "gpt-magic"`},
		{"literal key", `"api_key_env": "ANTHROPIC_API_KEY"`, `"api_key_env": "sk-ant-abc123"`, "never hold the key"},
		{"unknown field", `"fallbacks": "default"`, `"api_key": "x"`, "unknown field"},
		{"default provider missing", `"provider": "anthropic", "model"`, `"provider": "nope", "model"`, "not in ai.providers"},
		{"default model unlisted", `"model": "claude-opus-5-5", "effort"`, `"model": "other", "effort"`, "not listed"},
		{"bad effort", `"effort": "medium"`, `"effort": "turbo"`, "effort must be"},
		{"no budgets", `"budgets": {"user_day_micro_usd": 5000000, "tenant_day_micro_usd": 50000000}`, `"budgets": {}`, "budgets"},
		{"missing price", `"claude-haiku-5-5": {"input_micro_usd": 1000000, "output_micro_usd": 5000000}`, `"x": {"input_micro_usd": 1}`, "needs an entry in ai.prices"},
		{"fake kind", `"kind": "anthropic"`, `"kind": "fake"`, "for tests only"},
		{"external base_url off egress", `"fallbacks": "default"`, `"base_url": "https://proxy.example.com"`, "not in ai.egress.allowed_hosts"},
		{"bad locality", `"locality": "private"`, `"locality": "lan"`, "locality must be"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			block := strings.Replace(aiBlock, tc.from, tc.to, 1)
			if block == aiBlock {
				t.Fatal("replacement did not apply")
			}
			_, err := ParseConfig(strings.NewReader(withAI(block)))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestBuildProvidersNamesMissingKeyVariableOnly(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(strings.NewReader(withAI(aiBlock)))
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	_, err = BuildAIProviders(c.AI, func(string) string { return "" }, slog.New(slog.NewTextHandler(&logs, nil)))
	if err == nil || !strings.Contains(err.Error(), "ANTHROPIC_API_KEY") {
		t.Fatalf("err = %v", err)
	}
	set, err := BuildAIProviders(c.AI, func(string) string { return "sk-ant-secret-value-123456" }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := set.Embedder("local"); !ok {
		t.Fatal("openai_compat provider must embed")
	}
}

func TestServerConfigAIBlockIsStrict(t *testing.T) {
	t.Parallel()
	base := strings.Replace(validConfig, `"session_key_env"`, `"ai": %s, "session_key_env"`, 1)
	for name, ai := range map[string]string{
		"unknown field": `{"enabled":false,"mystery":1}`,
		"disabled+set":  `{"enabled":false,"default":"x"}`,
		"no providers":  `{"enabled":true}`,
		"tenant fields": `{"enabled":true,"providers":[],"classes":["findings"]}`,
	} {
		if _, err := ParseConfig(strings.NewReader(strings.Replace(base, "%s", ai, 1))); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	if _, err := ParseConfig(strings.NewReader(strings.Replace(base, "%s", `{"enabled":false}`, 1))); err != nil {
		t.Fatalf("disabled block: %v", err)
	}
}
