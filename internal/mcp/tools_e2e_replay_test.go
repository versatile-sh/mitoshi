package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/replay"
)

func (insightBackend) E2EReplay(_ context.Context, _ string, _ int64, _ int, _ string, retry int) (E2EReplay, error) {
	long := strings.Repeat(injected, 100)
	r := replay.Replay{Tool: "playwright", DurationMS: 90_000, Failed: 80, Errors: []string{long, long, long, long}, Pages: []replay.Page{{URL: long}}, Missing: []string{"frames"}}
	for i := range 90 {
		s := replay.Step{Kind: "action", Name: long, Target: long, StartMS: int64(i) * 1000, EndMS: int64(i)*1000 + 500, After: 1}
		if i == 79 {
			s.Error = long
		}
		r.Steps = append(r.Steps, s)
		r.Console = append(r.Console, replay.Line{AtMS: int64(i) * 1000, Level: "error", Text: long, Where: long}, replay.Line{AtMS: int64(i) * 1000, Level: "log", Text: fmt.Sprintf("log %d", i)})
		r.Requests = append(r.Requests, replay.Request{AtMS: int64(i) * 1000, Method: "GET", URL: long, Status: 503}, replay.Request{AtMS: int64(i) * 1000, Method: "GET", URL: "http://a.test/", Status: 200})
	}
	return E2EReplay{Retry: max(retry, 2), Replay: r}, nil
}

type replayDoc struct {
	Retry      int `json:"retry"`
	FailedStep int `json:"failed_step"`
	Steps      []struct {
		Step       int               `json:"step"`
		DurationMS int64             `json:"duration_ms"`
		Failed     bool              `json:"failed"`
		Untrusted  map[string]string `json:"untrusted"`
	} `json:"steps"`
	StepsTotal int `json:"steps_total"`
	Console    []struct {
		AtMS  int64  `json:"at_ms"`
		Level string `json:"level"`
	} `json:"console"`
	FailedRequests []struct {
		AtMS   int64 `json:"at_ms"`
		Status int   `json:"status"`
	} `json:"failed_requests"`
	FailedTotal int      `json:"failed_requests_total"`
	Missing     []string `json:"missing"`
}

func callReplay(t *testing.T, args string) replayDoc {
	t.Helper()
	res, ok := NewCore(insightBackend{newBackend()}, "test").Call(t.Context(), "get_e2e_replay", json.RawMessage(args))
	if !ok || res.IsError {
		t.Fatalf("ok=%v res=%+v", ok, res)
	}
	var doc replayDoc
	if err := json.Unmarshal([]byte(res.Content[0].Text), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestReplayToolEndsAtTheFailureAndKeepsWhatLedToIt(t *testing.T) {
	t.Parallel()
	doc := callReplay(t, `{"repo":"o/r","run_id":1,"test":"0123456789abcdef0123456789abcdef"}`)
	if doc.Retry != 2 || doc.FailedStep != 80 || doc.StepsTotal != 90 || len(doc.Steps) != defaultReplaySteps {
		t.Fatalf("doc = %+v", doc)
	}
	first, last := doc.Steps[0], doc.Steps[len(doc.Steps)-1]
	if first.Step != 61 || last.Step != 80 || !last.Failed || last.DurationMS != 500 || last.Untrusted["error"] == "" {
		t.Errorf("steps %d to %d, last = %+v", first.Step, last.Step, last)
	}
	if first.Untrusted["page"] == "" || last.Untrusted["page"] != "" {
		t.Error("the address of the page is not told once")
	}
	levels := map[string]int{}
	for i, l := range doc.Console {
		levels[l.Level]++
		if l.AtMS > 79_500 || i > 0 && l.AtMS < doc.Console[i-1].AtMS {
			t.Errorf("message %d is at %d ms", i, l.AtMS)
		}
	}
	if levels["error"] != maxReplayProblems || levels["log"] != maxReplayPlain {
		t.Errorf("levels = %v", levels)
	}
	if n := len(doc.FailedRequests); n != maxReplayProblems || doc.FailedRequests[n-1].AtMS != 79_000 || doc.FailedTotal != 90 {
		t.Errorf("%d failed requests of %d, the last at %d ms", n, doc.FailedTotal, doc.FailedRequests[n-1].AtMS)
	}
	if len(doc.Missing) != 1 {
		t.Errorf("missing = %v", doc.Missing)
	}
}

func TestReplayToolReadsTheAttemptThatIsAskedFor(t *testing.T) {
	t.Parallel()
	if doc := callReplay(t, `{"repo":"o/r","run_id":1,"test":"0123456789abcdef0123456789abcdef","retry":5,"limit":3}`); doc.Retry != 5 || len(doc.Steps) != 3 {
		t.Errorf("retry = %d with %d steps", doc.Retry, len(doc.Steps))
	}
}
