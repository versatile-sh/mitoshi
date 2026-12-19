package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	reportTimeout   = 2 * time.Second
	reportHeartbeat = 30 * time.Second
	maxFieldLen     = 120
)

// Session is a snapshot of one MCP client connection, as reported to the local server.
type Session struct {
	ID            string     `json:"id"`
	ClientName    string     `json:"client_name"`
	ClientVersion string     `json:"client_version"`
	Protocol      string     `json:"protocol"`
	Transport     string     `json:"transport"`
	ConnectedAt   time.Time  `json:"connected_at"`
	LastCallAt    *time.Time `json:"last_call_at,omitempty"`
	LastTool      string     `json:"last_tool,omitempty"`
	Calls         int        `json:"calls"`
	Closed        bool       `json:"closed"`
}

// Reporter receives the snapshots of a session; it must not block the protocol loop for long.
type Reporter interface {
	Report(ctx context.Context, s Session)
}

type tracker struct {
	now func() time.Time
	rep Reporter

	mu        sync.Mutex
	s         Session
	ch        chan Session
	done      chan struct{}
	closeOnce sync.Once
}

func newTracker(now func() time.Time, rep Reporter) *tracker {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	t := &tracker{now: now, rep: rep, s: Session{ID: hex.EncodeToString(b), Transport: "stdio", ConnectedAt: now().UTC()}}
	if rep != nil {
		t.ch = make(chan Session, 8)
		t.done = make(chan struct{})
		go t.pump()
	}
	return t
}

func (t *tracker) pump() {
	defer close(t.done)
	tick := time.NewTicker(reportHeartbeat)
	defer tick.Stop()
	var last Session
	have := false
	send := func(s Session) {
		ctx, cancel := context.WithTimeout(context.Background(), reportTimeout)
		defer cancel()
		t.rep.Report(ctx, s)
	}
	for {
		select {
		case s, ok := <-t.ch:
			if !ok {
				return
			}
			last, have = s, true
			send(s)
		case <-tick.C:
			if have && !last.Closed {
				send(last)
			}
		}
	}
}

func clip(s string) string {
	return textx.Clip(s, maxFieldLen)
}

func (t *tracker) push(s Session) {
	if t.ch == nil {
		return
	}
	select {
	case t.ch <- s:
	default:
	}
}

func (t *tracker) initialized(name, version, protocol string) {
	t.mu.Lock()
	t.s.ClientName, t.s.ClientVersion, t.s.Protocol = clip(name), clip(version), clip(protocol)
	snap := t.s
	t.mu.Unlock()
	t.push(snap)
}

func (t *tracker) called(tool string) {
	at := t.now().UTC()
	t.mu.Lock()
	t.s.Calls++
	t.s.LastTool, t.s.LastCallAt = clip(tool), &at
	snap := t.s
	t.mu.Unlock()
	t.push(snap)
}

func (t *tracker) snapshot() Session {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.s
}

func (t *tracker) close() {
	if t.ch == nil {
		return
	}
	t.closeOnce.Do(func() {
		t.mu.Lock()
		t.s.Closed = true
		snap := t.s
		t.mu.Unlock()
		select {
		case t.ch <- snap:
		case <-time.After(reportTimeout):
		}
		close(t.ch)
		select {
		case <-t.done:
		case <-time.After(2 * reportTimeout):
		}
	})
}
