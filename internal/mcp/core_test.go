package mcp

import (
	"context"
	"encoding/json"
	"testing"
)

type recorder struct {
	client string
	tools  []string
}

func (r *recorder) Initialized(name, _, _ string) { r.client = name }
func (r *recorder) Called(tool string)            { r.tools = append(r.tools, tool) }

func TestNegotiateFallsBackToTheNewestVersion(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"2025-03-26": "2025-03-26", "2025-06-18": "2025-06-18", "": SupportedVersions[0], "1999-01-01": SupportedVersions[0]} {
		if got := Negotiate(in); got != want {
			t.Errorf("Negotiate(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCoreAnswersRequestsAndStaysSilentOnNotifications(t *testing.T) {
	t.Parallel()
	c := NewCore(&fakeBackend{}, "test")
	obs := &recorder{}
	if out := c.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`), obs); out != nil {
		t.Fatalf("notification answered: %s", out)
	}
	out := c.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":7,"method":"initialize","params":{"clientInfo":{"name":"x"}}}`), obs)
	var m struct {
		ID     int `json:"id"`
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &m); err != nil || m.ID != 7 || m.Result.ProtocolVersion != SupportedVersions[0] || obs.client != "x" {
		t.Fatalf("initialize = %s (%v) client=%q", out, err, obs.client)
	}
	if out := c.Handle(context.Background(), []byte(`{`), nil); string(out) == "" {
		t.Fatal("parse error not answered")
	}
}
