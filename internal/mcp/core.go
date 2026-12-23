package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/cli"
)

// Observer learns who connected and which tools they called.
type Observer interface {
	Initialized(name, version, protocol string)
	Called(tool string)
}

// SupportedVersions lists the MCP protocol versions the server speaks, newest first.
var SupportedVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

// Negotiate returns the requested protocol version when supported, else the newest one.
func Negotiate(requested string) string {
	for _, v := range SupportedVersions {
		if v == requested {
			return v
		}
	}
	return SupportedVersions[0]
}

// Core is the transport-free JSON-RPC dispatcher shared by the stdio server and the HTTP endpoint.
type Core struct {
	tools   *toolbox
	version string
}

// NewCore builds a dispatcher whose tools read through b.
func NewCore(b Backend, version string) *Core {
	return &Core{tools: newToolbox(b), version: version}
}

// Tools lists the tools this dispatcher's backend can back, with their annotations.
func (c *Core) Tools() []ToolDef { return c.tools.infos() }

// Call runs one tool in process and returns what the JSON-RPC tools/call returns; false means the tool is unknown or not backed.
func (c *Core) Call(ctx context.Context, name string, args json.RawMessage) (CallResult, bool) {
	return c.tools.call(ctx, name, args)
}

// Handle answers one JSON-RPC message; it returns nil for a notification.
func (c *Core) Handle(ctx context.Context, line []byte, obs Observer) []byte {
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return fail(json.RawMessage("null"), codeParse, "parse error")
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return fail(idOrNull(req.ID), codeInvalidRequest, "invalid request")
	}
	if len(req.ID) == 0 {
		return nil
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
			ClientInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"clientInfo"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if obs != nil {
			obs.Initialized(p.ClientInfo.Name, p.ClientInfo.Version, p.ProtocolVersion)
		}
		return reply(req.ID, map[string]any{
			"protocolVersion": Negotiate(p.ProtocolVersion),
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": serverName, "version": c.version},
			"instructions":    c.tools.instructions(),
		})
	case "ping":
		return reply(req.ID, map[string]any{})
	case "tools/list":
		return reply(req.ID, map[string]any{"tools": c.tools.list()})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.Name == "" {
			return fail(req.ID, codeInvalidParams, "invalid params")
		}
		res, ok := c.tools.call(ctx, p.Name, p.Arguments)
		if !ok {
			return fail(req.ID, codeInvalidParams, c.unknown(p.Name))
		}
		if obs != nil {
			obs.Called(p.Name)
		}
		return reply(req.ID, res)
	}
	return fail(req.ID, codeMethodNotFound, "method not found")
}

func (c *Core) unknown(tool string) string {
	infos := c.tools.infos()
	names := make([]string, len(infos))
	for i, d := range infos {
		names[i] = d.Name
	}
	said := fmt.Sprintf("unknown tool %q", clipText(tool, clipLine))
	if near := cli.Closest(strings.ToLower(tool), names); near != "" {
		said += "; did you mean " + near + "?"
	}
	return said
}

func idOrNull(id json.RawMessage) json.RawMessage {
	if len(id) == 0 {
		return json.RawMessage("null")
	}
	return id
}

func reply(id json.RawMessage, result any) []byte {
	b, err := json.Marshal(response{JSONRPC: "2.0", ID: id, Result: result})
	if err != nil {
		return fail(id, codeInternal, "encode result")
	}
	return b
}

func fail(id json.RawMessage, code int, msg string) []byte {
	b, _ := json.Marshal(response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}})
	return b
}
