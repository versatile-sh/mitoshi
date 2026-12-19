package mcpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"time"

	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

type sessions struct {
	now   func() time.Time
	store state.MCPSessions
	log   *slog.Logger
}

func newSessions(store state.MCPSessions, now func() time.Time, log *slog.Logger) *sessions {
	if store == nil {
		store = state.NewMemoryMCP()
	}
	return &sessions{now: now, store: store, log: log}
}

func (g *sessions) ctx(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(parent), core.StateTimeout)
}

func (g *sessions) open(parent context.Context, owner, client, version, protocol string) (string, bool) {
	ctx, cancel := g.ctx(parent)
	defer cancel()
	now := g.now()
	id := httpx.RandomToken(24)
	ok, err := g.store.Open(ctx, state.MCPSession{ID: id, Owner: owner, Client: client, Version: version, Protocol: protocol, ConnectedAt: now.UTC(), Seen: now}, maxMCPSessions, mcpSessionIdle)
	if err != nil {
		g.log.Warn("mcp session not stored", "err", err.Error())
		return "", false
	}
	return id, ok
}

func (g *sessions) touch(parent context.Context, id, owner string, tools []string) (mcp.Session, bool) {
	ctx, cancel := g.ctx(parent)
	defer cancel()
	s, ok, err := g.store.Touch(ctx, id, owner, tools, g.now(), mcpSessionIdle)
	if err != nil {
		g.log.Warn("mcp session not read", "err", err.Error())
		return mcp.Session{}, false
	}
	return snapshot(s, false), ok
}

func (g *sessions) close(parent context.Context, id, owner string) (mcp.Session, bool) {
	ctx, cancel := g.ctx(parent)
	defer cancel()
	s, ok, err := g.store.Close(ctx, id, owner)
	if err != nil {
		g.log.Warn("mcp session not closed", "err", err.Error())
		return mcp.Session{}, false
	}
	return snapshot(s, true), ok
}

func snapshot(s state.MCPSession, closed bool) mcp.Session {
	sum := sha256.Sum256([]byte(s.ID))
	return mcp.Session{
		ID: "http-" + hex.EncodeToString(sum[:6]), ClientName: s.Client, ClientVersion: s.Version, Protocol: s.Protocol,
		Transport: "http", ConnectedAt: s.ConnectedAt, LastCallAt: s.LastCallAt, LastTool: s.LastTool, Calls: s.Calls, Closed: closed,
	}
}
