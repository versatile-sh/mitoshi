package mcpapi

import (
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/mcp"
)

// ClientView is one MCP client as the integrations page shows it.
type ClientView struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Version     string     `json:"version"`
	Protocol    string     `json:"protocol"`
	Transport   string     `json:"transport"`
	ConnectedAt time.Time  `json:"connected_at"`
	LastCallAt  *time.Time `json:"last_call_at"`
	LastTool    string     `json:"last_tool"`
	Calls       int        `json:"calls"`
	Active      bool       `json:"active"`
}

type mcpEntry struct {
	s    mcp.Session
	seen time.Time
}

// Registry keeps the MCP clients seen recently, bounded in size and age.
type Registry struct {
	now func() time.Time
	mu  sync.Mutex
	m   map[string]mcpEntry
}

// NewRegistry returns an empty client registry.
func NewRegistry(now func() time.Time) *Registry {
	return &Registry{now: now, m: map[string]mcpEntry{}}
}

// CleanField strips control characters from a client-supplied field and caps its length.
func CleanField(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	if len(s) > MaxField {
		s = strings.ToValidUTF8(s[:MaxField], "")
	}
	return s
}

// Put records a client session and reports whether it was accepted.
func (g *Registry) Put(s mcp.Session) bool {
	s.ID, s.ClientName, s.ClientVersion = CleanField(s.ID), CleanField(s.ClientName), CleanField(s.ClientVersion)
	s.Protocol, s.LastTool = CleanField(s.Protocol), CleanField(s.LastTool)
	if s.Transport != "http" {
		s.Transport = "stdio"
	}
	if s.ID == "" || s.Calls < 0 {
		return false
	}
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	for id, e := range g.m {
		if now.Sub(e.seen) > ForgetAfter {
			delete(g.m, id)
		}
	}
	if _, known := g.m[s.ID]; !known && len(g.m) >= MaxClients {
		return false
	}
	g.m[s.ID] = mcpEntry{s: s, seen: now}
	return true
}

// List returns the known clients, active ones first.
func (g *Registry) List() []ClientView {
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]ClientView, 0, len(g.m))
	for _, e := range g.m {
		s := e.s
		out = append(out, ClientView{
			ID: s.ID, Name: s.ClientName, Version: s.ClientVersion, Protocol: s.Protocol, Transport: s.Transport,
			ConnectedAt: s.ConnectedAt, LastCallAt: s.LastCallAt, LastTool: s.LastTool, Calls: s.Calls,
			Active: !s.Closed && now.Sub(e.seen) <= ActiveWindow,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Active != out[j].Active {
			return out[i].Active
		}
		return out[i].ConnectedAt.After(out[j].ConnectedAt)
	})
	return out
}

// MaxClients caps the clients the registry remembers.
const MaxClients = 64

// ActiveWindow is how long a silent client still counts as active.
const ActiveWindow = 90 * time.Second

// ForgetAfter is how long a silent client stays in the registry.
const ForgetAfter = 24 * time.Hour

const maxMCPBody = 4 << 10

// MaxField caps the length of a client-supplied text field.
const MaxField = 120
