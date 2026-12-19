package sampler

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
)

var params = CheckRunParams{Repo: "o/r", SHA: "abc123", Job: "test", ExternalID: "99/1/7/test"}

func decodeBody(t *testing.T, c call) checkRunBody {
	t.Helper()
	var b checkRunBody
	if err := json.Unmarshal(c.Body, &b); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCheckRunCreatesInProgressRun(t *testing.T) {
	t.Parallel()
	api := &fakeSender{id: 42}
	clk := newClock()
	r := newCheckRun(context.Background(), api, params, clk.now, &bytes.Buffer{})
	if r == nil {
		t.Fatal("not created")
	}
	calls := api.snapshot()
	if len(calls) != 1 || calls[0].Method != "POST" || calls[0].Path != "/repos/o/r/check-runs" {
		t.Fatalf("calls = %+v", calls)
	}
	b := decodeBody(t, calls[0])
	if b.Name != "mitoshi sampler · test" || b.HeadSHA != "abc123" || b.Status != "in_progress" || b.ExternalID != "99/1/7/test" || b.StartedAt == "" {
		t.Fatalf("body = %+v", b)
	}
	if r.id != 42 {
		t.Fatalf("id = %d", r.id)
	}
}

func TestCheckRunPatchCadenceUsesInjectedClock(t *testing.T) {
	t.Parallel()
	api := &fakeSender{id: 42}
	clk := newClock()
	r := newCheckRun(context.Background(), api, params, clk.now, &bytes.Buffer{})
	clk.advance(10 * time.Second)
	r.Push(mk(0, 10, 1<<30))
	if len(r.kick) != 0 {
		t.Fatal("kicked before 30 s")
	}
	clk.advance(25 * time.Second)
	r.Push(mk(1, 20, 2<<30))
	if len(r.kick) != 1 {
		t.Fatal("not kicked after 30 s")
	}
	<-r.kick
	r.flush(context.Background(), false)
	clk.advance(5 * time.Second)
	r.Push(mk(2, 30, 3<<30))
	if len(r.kick) != 0 {
		t.Fatal("kicked again 5 s after a patch")
	}
	calls := api.snapshot()
	if len(calls) != 2 || calls[1].Method != "PATCH" || calls[1].Path != "/repos/o/r/check-runs/42" {
		t.Fatalf("calls = %+v", calls)
	}
	b := decodeBody(t, calls[1])
	if b.Status != "in_progress" || b.Output == nil || !strings.Contains(b.Output.Text, "<!-- va:samples ") || !strings.Contains(b.Output.Summary, "2 samples") {
		t.Fatalf("patch = %+v", b)
	}
	if len(b.Output.Text) > maxTextChars {
		t.Fatalf("text %d chars", len(b.Output.Text))
	}
	got, err := DecodeText(b.Output.Text)
	if err != nil || len(got) != 2 {
		t.Fatalf("decoded %d %v", len(got), err)
	}
}

func TestCheckRunCloseCompletesNeutral(t *testing.T) {
	t.Parallel()
	api := &fakeSender{id: 5}
	clk := newClock()
	relay := NewCheckRunRelay(context.Background(), api, params, clk.now, &bytes.Buffer{})
	relay.Push(mk(0, 10, 1<<30))
	clk.advance(time.Second)
	relay.Close(context.Background())
	calls := api.snapshot()
	last := decodeBody(t, calls[len(calls)-1])
	if last.Status != "completed" || last.Conclusion != "neutral" || last.CompletedAt == "" {
		t.Fatalf("final = %+v", last)
	}
	if calls[len(calls)-1].Method != "PATCH" {
		t.Fatalf("method = %s", calls[len(calls)-1].Method)
	}
}

func TestCheckRunForbiddenFallsBackWithOneWarning(t *testing.T) {
	t.Parallel()
	api := &fakeSender{id: 1, err: func(method, _ string) error {
		if method == "POST" {
			return &github.APIError{Status: 403, Message: "Resource not accessible by integration"}
		}
		return nil
	}}
	var warn bytes.Buffer
	relay := NewCheckRunRelay(context.Background(), api, params, newClock().now, &warn)
	if _, ok := relay.(noneRelay); !ok {
		t.Fatalf("relay = %T", relay)
	}
	relay.Push(mk(0, 1, 1))
	relay.Close(context.Background())
	if n := strings.Count(warn.String(), "::warning::"); n != 1 || !strings.Contains(warn.String(), "checks: write") {
		t.Fatalf("warnings: %q", warn.String())
	}
	if len(api.snapshot()) != 1 {
		t.Fatalf("calls after fallback: %d", len(api.snapshot()))
	}
}

func TestCheckRunPatchForbiddenDisablesFurtherPatches(t *testing.T) {
	t.Parallel()
	api := &fakeSender{id: 3, err: func(method, _ string) error {
		if method == "PATCH" {
			return &github.APIError{Status: 403, Message: "forbidden"}
		}
		return nil
	}}
	var warn bytes.Buffer
	r := newCheckRun(context.Background(), api, params, newClock().now, &warn)
	r.Push(mk(0, 1, 1))
	r.flush(context.Background(), false)
	r.flush(context.Background(), false)
	r.flush(context.Background(), true)
	if n := len(api.snapshot()); n != 2 {
		t.Fatalf("calls = %d", n)
	}
	if strings.Count(warn.String(), "::warning::") != 1 {
		t.Fatalf("warnings: %q", warn.String())
	}
}

func TestShortSummaryNoSamples(t *testing.T) {
	t.Parallel()
	if shortSummary(nil) != "No samples yet." {
		t.Fatal(shortSummary(nil))
	}
}

func TestCheckRunWarnsOnceOnTransientPatchFailure(t *testing.T) {
	t.Parallel()
	api := &fakeSender{id: 42, err: func(method, _ string) error {
		if method == "PATCH" {
			return &github.APIError{Status: 500, Message: "boom"}
		}
		return nil
	}}
	var warn bytes.Buffer
	r := newCheckRun(context.Background(), api, params, newClock().now, &warn)
	r.series.Add(mk(0, 1, 1))
	r.flush(context.Background(), false)
	r.flush(context.Background(), true)
	if strings.Count(warn.String(), "check-run update failed") != 1 {
		t.Fatalf("warnings: %q", warn.String())
	}
}
