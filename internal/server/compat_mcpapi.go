package server

import (
	"context"
	"encoding/json"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/agent"
	"github.com/versatile-sh/mitoshi/internal/ai/policy"

	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/server/aiapi"
	"github.com/versatile-sh/mitoshi/internal/server/integrations"
	"github.com/versatile-sh/mitoshi/internal/server/mcpapi"
)

const (
	maxMCPClients   = mcpapi.MaxClients
	maxMCPField     = mcpapi.MaxField
	maxMCPRequest   = mcpapi.MaxRequest
	mcpActiveWindow = mcpapi.ActiveWindow
	mcpForgetAfter  = mcpapi.ForgetAfter
	chatSchema      = aiapi.ChatSchema
	chatInlineMax   = aiapi.ChatInlineMax
)

type (
	mcpHTTPView    = mcpapi.HTTPView
	chatToolResult = aiapi.ChatToolResult
	chatRef        = aiapi.ChatRef
	aiPut          = aiapi.AIPut
)

func cleanField(s string) string { return mcpapi.CleanField(s) }

func mcpSnippets() []mcpapi.SnippetView { return mcpapi.Snippets() }

func mcpHTTPSnippets(v *mcpHTTPView) []mcpapi.SnippetView { return mcpapi.HTTPSnippets(v) }

func chatResult(ev agent.Event, input json.RawMessage) chatToolResult {
	return aiapi.ChatResult(ev, input)
}

type mcpRegistry struct{ *mcpapi.Registry }

func newMCPRegistry(now func() time.Time) *mcpRegistry {
	return &mcpRegistry{mcpapi.NewRegistry(now)}
}

func (g *mcpRegistry) put(s mcp.Session) bool { return g.Registry.Put(s) }

func (g *mcpRegistry) list() []mcpapi.ClientView { return g.Registry.List() }

func integrationIdentity(f func(context.Context, string) identityView) func(context.Context, string) integrations.IdentityView {
	if f == nil {
		return nil
	}
	return func(ctx context.Context, repo string) integrations.IdentityView {
		return integrations.IdentityView(f(ctx, repo))
	}
}

func (s *Server) aiStore() policy.Store { return s.aiH.AIStore() }

// StartAssistantSweeper runs the conversation retention sweep until ctx ends; it does nothing while the assistant is off.
func (s *Server) StartAssistantSweeper(ctx context.Context) { s.aiH.StartAssistantSweeper(ctx) }

func refFor(tool string, input json.RawMessage) *chatRef { return aiapi.RefFor(tool, input) }

func usageView(u agent.TurnUsage) map[string]int64 { return aiapi.UsageView(u) }
