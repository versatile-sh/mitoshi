package server

import (
	"encoding/json"
	"testing"
)

func TestMCPSnippetsJSONIsValid(t *testing.T) {
	all := append(mcpSnippets(), mcpHTTPSnippets(&mcpHTTPView{URL: "https://mitoshi.example.com/mcp", Team: true})...)
	roots := map[string]string{
		"claude-desktop": "mcpServers",
		"cursor":         "mcpServers",
		"vscode":         "servers",
		"cursor-http":    "mcpServers",
		"vscode-http":    "servers",
	}
	for _, sn := range all {
		root, ok := roots[sn.ID]
		if !ok {
			continue
		}
		var doc map[string]map[string]any
		if err := json.Unmarshal([]byte(sn.Text), &doc); err != nil {
			t.Fatalf("%s: invalid JSON: %v", sn.ID, err)
		}
		if doc[root]["mitoshi"] == nil {
			t.Fatalf("%s: missing %s.mitoshi", sn.ID, root)
		}
	}
}
