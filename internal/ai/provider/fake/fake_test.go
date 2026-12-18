package fake

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/provider"
)

func drain(ctx context.Context, t *testing.T, p provider.Provider, req provider.Request) ([]provider.Event, error) {
	t.Helper()
	seq, err := p.Stream(ctx, req)
	if err != nil {
		return nil, err
	}
	var evs []provider.Event
	for ev, err := range seq {
		if err != nil {
			return evs, err
		}
		evs = append(evs, ev)
	}
	return evs, nil
}

func TestScriptedTurnsInOrder(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","required":["n"],"properties":{"n":{"type":"integer"}}}`)
	req := provider.Request{Tools: []provider.Tool{{Name: "t", Schema: schema}}}
	p := New("f", Text("a", "b"), ToolCall("1", "t", `{"n":"bad"}`), ToolCall("2", "t", `{"n":2}`), Refusal("cyber"))
	evs, _ := drain(context.Background(), t, p, req)
	if len(evs) != 3 || evs[0].Text != "a" || evs[2].Stop != provider.StopEndTurn {
		t.Fatalf("turn 1 = %+v", evs)
	}
	evs, _ = drain(context.Background(), t, p, req)
	if evs[0].Kind != provider.EventToolRejected {
		t.Fatalf("invalid scripted call must be rejected: %+v", evs[0])
	}
	evs, _ = drain(context.Background(), t, p, req)
	if evs[0].Kind != provider.EventToolCall {
		t.Fatalf("valid scripted call lost: %+v", evs[0])
	}
	evs, _ = drain(context.Background(), t, p, req)
	if evs[0].Stop != provider.StopRefusal || evs[0].StopCategory != "cyber" {
		t.Fatalf("refusal = %+v", evs[0])
	}
	if _, err := drain(context.Background(), t, p, req); !provider.IsKind(err, provider.ErrInvalidRequest) {
		t.Fatalf("exhausted err = %v", err)
	}
	if len(p.Requests()) != 5 {
		t.Fatalf("requests = %d", len(p.Requests()))
	}
}

func TestErrorsAndSlowStreams(t *testing.T) {
	boom := errors.New("boom")
	if _, err := drain(context.Background(), t, New("f", Fail(boom)), provider.Request{}); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	evs, err := drain(context.Background(), t, New("f", FailAfter(Text("a", "b"), 1, boom)), provider.Request{})
	if !errors.Is(err, boom) || len(evs) != 1 {
		t.Fatalf("evs %d err %v", len(evs), err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err = drain(ctx, t, New("f", Slow(Text("a"), time.Second)), provider.Request{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("slow err = %v", err)
	}
}
