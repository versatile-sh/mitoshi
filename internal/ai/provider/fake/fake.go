// Package fake is a scripted provider for tests: text, tool calls, refusals, slow streams and errors, with no network.
package fake

import (
	"context"
	"encoding/json"
	"errors"
	"iter"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/provider"
)

// Kind is the registry name of this adapter.
const Kind = "fake"

// Register adds the adapter to the provider registry; a configured fake has an empty script and fails every turn.
func Register() {
	provider.Register(Kind, func(e provider.Entry, _ provider.Deps) (provider.Provider, error) {
		return New(e.ID), nil
	})
}

// Turn is the scripted answer to one Stream call.
type Turn struct {
	Events []provider.Event
	Delay  time.Duration
	Err    error
	ErrAt  int
}

// Provider replays its turns in order and records every request it receives.
type Provider struct {
	id    string
	mu    sync.Mutex
	turns []Turn
	next  int
	reqs  []provider.Request
}

// New returns a Provider that serves turns in order.
func New(id string, turns ...Turn) *Provider { return &Provider{id: id, turns: turns} }

// ID implements provider.Provider.
func (p *Provider) ID() string { return p.id }

// Capabilities implements provider.Provider.
func (p *Provider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Kind: Kind, Locality: provider.Private, Tools: true, Streaming: true}
}

// Requests returns a copy of the requests seen so far.
func (p *Provider) Requests() []provider.Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]provider.Request(nil), p.reqs...)
}

// Stream implements provider.Provider; Delay waits before each event and honours cancellation.
func (p *Provider) Stream(ctx context.Context, req provider.Request) (iter.Seq2[provider.Event, error], error) {
	p.mu.Lock()
	p.reqs = append(p.reqs, req)
	if p.next >= len(p.turns) {
		p.mu.Unlock()
		return nil, &provider.Error{Provider: p.id, Kind: provider.ErrInvalidRequest, Message: "script exhausted"}
	}
	turn := p.turns[p.next]
	p.next++
	p.mu.Unlock()
	if turn.Err != nil && turn.ErrAt < 0 {
		return nil, turn.Err
	}
	return func(yield func(provider.Event, error) bool) {
		for i, ev := range turn.Events {
			if turn.Err != nil && turn.ErrAt == i {
				yield(provider.Event{}, turn.Err)
				return
			}
			if turn.Delay > 0 {
				select {
				case <-ctx.Done():
					yield(provider.Event{}, ctx.Err())
					return
				case <-time.After(turn.Delay):
				}
			} else if ctx.Err() != nil {
				yield(provider.Event{}, ctx.Err())
				return
			}
			if ev.Kind == provider.EventToolCall {
				ev = provider.ValidateCall(req.Tools, ev.Call)
			}
			if !yield(ev, nil) {
				return
			}
		}
		if turn.Err != nil && turn.ErrAt >= len(turn.Events) {
			yield(provider.Event{}, turn.Err)
		}
	}, nil
}

// Text scripts a turn that streams the parts and ends normally.
func Text(parts ...string) Turn {
	var evs []provider.Event
	for _, s := range parts {
		evs = append(evs, provider.Event{Kind: provider.EventText, Text: s})
	}
	return Turn{Events: append(evs, provider.Event{Kind: provider.EventStop, Stop: provider.StopEndTurn})}
}

// ToolCall scripts a turn that asks for one tool; the input is validated against the request's tool schema.
func ToolCall(id, name, input string) Turn {
	return Turn{Events: []provider.Event{
		{Kind: provider.EventToolCall, Call: provider.ToolCall{ID: id, Name: name, Input: json.RawMessage(input)}},
		{Kind: provider.EventStop, Stop: provider.StopToolUse},
	}}
}

// Refusal scripts a turn that ends with a refusal in the category.
func Refusal(category string) Turn {
	return Turn{Events: []provider.Event{{Kind: provider.EventStop, Stop: provider.StopRefusal, StopCategory: category}}}
}

// Slow returns t with a delay before every event.
func Slow(t Turn, d time.Duration) Turn { t.Delay = d; return t }

// Fail scripts a turn that errors before any event, as an HTTP status would.
func Fail(err error) Turn {
	if err == nil {
		err = errors.New("fake failure")
	}
	return Turn{Err: err, ErrAt: -1}
}

// FailAfter scripts a turn that yields n events and then errors.
func FailAfter(t Turn, n int, err error) Turn { t.Err = err; t.ErrAt = n; return t }
