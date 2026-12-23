package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/outbound"
)

type httpReporter struct {
	endpoint string
	token    func() string
	client   *http.Client
}

// NewHTTPReporter returns a Reporter that POSTs each snapshot to endpoint/api/mcp/report with the bearer token token returns.
// It is best effort: a missing token or an unreachable server drops the snapshot silently.
func NewHTTPReporter(endpoint string, token func() string, client *http.Client) Reporter {
	if client == nil {
		client = &http.Client{CheckRedirect: outbound.NoRedirect}
	}
	return &httpReporter{endpoint: strings.TrimRight(endpoint, "/"), token: token, client: client}
}

func (h *httpReporter) Report(ctx context.Context, s Session) {
	tok := h.token()
	if tok == "" {
		return
	}
	body, err := json.Marshal(s)
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.endpoint+"/api/mcp/report", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.client.Do(req)
	if err != nil {
		return
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<12))
}

// ToolInfo is the name and one-line description of one MCP tool.
type ToolInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Tools lists the tools the server exposes, in the order tools/list returns them.
func Tools() []ToolInfo {
	all := registered()
	out := make([]ToolInfo, len(all))
	for i, e := range all {
		out[i] = ToolInfo{Name: e.info.Name, Description: e.info.Description}
	}
	return out
}
