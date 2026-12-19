package mcpapi

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/mcp"
)

// SnippetView is one copy-paste client setup snippet.
type SnippetView struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Language string `json:"language"`
	Where    string `json:"where"`
	Text     string `json:"text"`
}

// Snippets returns the stdio setup snippets.
func Snippets() []SnippetView {
	const stdio = "{\n  \"mcpServers\": {\n    \"mitoshi\": {\n      \"command\": \"mitoshi\",\n      \"args\": [\"mcp\"]\n    }\n  }\n}"
	const vscode = "{\n  \"servers\": {\n    \"mitoshi\": {\n      \"type\": \"stdio\",\n      \"command\": \"mitoshi\",\n      \"args\": [\"mcp\"]\n    }\n  }\n}"
	return []SnippetView{
		{ID: "claude-code", Label: "Claude Code", Language: "bash", Where: "Run once in a terminal. Add --scope project to write .mcp.json, or --scope user for all projects", Text: "claude mcp add mitoshi -- mitoshi mcp"},
		{ID: "claude-desktop", Label: "Claude Desktop", Language: "json", Where: "claude_desktop_config.json: ~/Library/Application Support/Claude (macOS), %APPDATA%\\Claude (Windows), ~/.config/Claude (Linux)", Text: stdio},
		{ID: "cursor", Label: "Cursor", Language: "json", Where: ".cursor/mcp.json or ~/.cursor/mcp.json", Text: stdio},
		{ID: "vscode", Label: "VS Code", Language: "json", Where: ".vscode/mcp.json", Text: vscode},
	}
}

// HTTPView describes how a client reaches the HTTP endpoint.
type HTTPView struct {
	URL             string   `json:"url"`
	Auth            string   `json:"auth"`
	SessionHeader   string   `json:"session_header"`
	ProtocolVersion []string `json:"protocol_versions"`
	Team            bool     `json:"-"`
}

// HTTPView describes the HTTP endpoint for the integrations page.
func (s *Handlers) HTTPView(r *http.Request) *HTTPView {
	base, auth := "http://"+r.Host, "bearer"
	if s.opt.Auth != nil {
		if u, err := url.Parse(s.opt.Auth.PublicURL); err == nil && u.Host != "" {
			base = u.Scheme + "://" + u.Host
		}
	}
	return &HTTPView{URL: base + mcpPath, Auth: auth, SessionHeader: mcpSessionHeader, ProtocolVersion: mcp.SupportedVersions, Team: s.opt.Auth != nil}
}

// HTTPSnippets returns the HTTP setup snippets for view.
func HTTPSnippets(v *HTTPView) []SnippetView {
	base := strings.TrimSuffix(v.URL, mcpPath)
	cc := "claude mcp add --transport http mitoshi " + v.URL
	cursor := "{\n  \"mcpServers\": {\n    \"mitoshi\": {\n      \"url\": \"" + v.URL + "\""
	vscode := "{\n  \"servers\": {\n    \"mitoshi\": {\n      \"type\": \"http\",\n      \"url\": \"" + v.URL + "\""
	tokenCmd := "mitoshi token"
	where := "Export MITOSHI_TOKEN=$(mitoshi token)"
	if v.Team {
		tokenCmd = "mitoshi token --server " + base
		where = "Run mitoshi login --server " + base + ", then export MITOSHI_TOKEN=$(" + tokenCmd + ")"
	}
	cc += " --header \"Authorization: Bearer $(" + tokenCmd + ")\""
	hdr := ",\n      \"headers\": { \"Authorization\": \"Bearer ${env:MITOSHI_TOKEN}\" }"
	cursor += hdr
	vscode += hdr
	cursor += "\n    }\n  }\n}"
	vscode += "\n    }\n  }\n}"
	return []SnippetView{
		{ID: "claude-code-http", Label: "Claude Code (HTTP)", Language: "bash", Where: "Run once in a terminal. Add --scope project to write .mcp.json, or --scope user for all projects", Text: cc},
		{ID: "cursor-http", Label: "Cursor (HTTP)", Language: "json", Where: ".cursor/mcp.json. " + where, Text: cursor},
		{ID: "vscode-http", Label: "VS Code (HTTP)", Language: "json", Where: ".vscode/mcp.json. " + where, Text: vscode},
	}
}
