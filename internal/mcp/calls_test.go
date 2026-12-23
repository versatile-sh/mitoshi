package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type slowBackend struct {
	fakeBackend
	begun chan context.Context
	end   chan struct{}
	deaf  bool
}

func (s *slowBackend) RunView(ctx context.Context, _ string) (model.RunView, error) {
	s.begun <- ctx
	stopped := ctx.Done()
	if s.deaf {
		stopped = nil
	}
	select {
	case <-s.end:
		return model.RunView{Run: model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 9}}}, nil
	case <-stopped:
		return model.RunView{}, ctx.Err()
	}
}

func slow() *slowBackend {
	return &slowBackend{begun: make(chan context.Context, 2*maxCalls), end: make(chan struct{})}
}

func askRun(id string) string {
	return `{"jsonrpc":"2.0","id":` + id + `,"method":"tools/call","params":{"name":"analyze_run","arguments":{"url":"https://github.com/o/r/actions/runs/9"}}}`
}

func (s *slowBackend) next(t *testing.T) context.Context {
	t.Helper()
	select {
	case ctx := <-s.begun:
		return ctx
	case <-time.After(10 * time.Second):
		t.Fatal("the call did not begin while another one runs")
		return nil
	}
}

func TestAnAnswerThatTakesLongHoldsNobodyUp(t *testing.T) {
	t.Parallel()
	b := slow()
	c := start(t, b)
	c.send(askRun(`1`))
	b.next(t)
	for i, method := range []string{"initialize", "ping", "tools/list"} {
		if m := c.rpc(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q}`, 10+i, method)); m["id"] != float64(10+i) || m["result"] == nil {
			t.Fatalf("%s while a call runs: %v", method, m)
		}
	}
	c.send(askRun(`"second"`))
	b.next(t)
	if m := c.rpc(askRun(`1`)); m["id"] != 1.0 || !strings.Contains(fmt.Sprint(m["error"]), "still running") {
		t.Errorf("the same id again: %v", m)
	}
	close(b.end)
	ids := []string{fmt.Sprint(c.rpc("")["id"]), fmt.Sprint(c.rpc("")["id"])}
	if slices.Sort(ids); !slices.Equal(ids, []string{"1", "second"}) {
		t.Errorf("answers to %q", ids)
	}
}

func TestACancelledCallEndsWithoutAnAnswer(t *testing.T) {
	t.Parallel()
	b := slow()
	c := start(t, b)
	c.send(askRun(`"x"`))
	ctx := b.next(t)
	for _, params := range []string{`7`, `{"requestId":"other"}`, `{"requestId":"x","reason":"the person stopped it"}`} {
		c.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":` + params + `}`)
	}
	select {
	case <-ctx.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the call goes on")
	}
	if m := c.rpc(`{"jsonrpc":"2.0","id":2,"method":"ping"}`); m["id"] != 2.0 {
		t.Errorf("after the cancelled call: %v", m)
	}
}

func TestAnIdIsFreeAgainAfterItsCallWasCancelled(t *testing.T) {
	t.Parallel()
	b, out := slow(), &bytes.Buffer{}
	b.deaf = true
	in, say := io.Pipe()
	ended := make(chan error, 1)
	go func() { ended <- serve(context.Background(), in, out, b, "test") }()
	for _, line := range []string{askRun(`"x"`), `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"x"}}`, askRun(`"x"`)} {
		if _, err := io.WriteString(say, line+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	b.next(t)
	b.next(t)
	close(b.end)
	_ = say.Close()
	if err := <-ended; err != nil || strings.Count(out.String(), "\n") != 1 {
		t.Errorf("%v, want one answer for two calls of which one was cancelled:\n%s", err, out)
	}
}

func TestTooManyCallsAreRefused(t *testing.T) {
	t.Parallel()
	b := slow()
	c := start(t, b)
	for i := range maxCalls {
		c.send(askRun(fmt.Sprint(i)))
		b.next(t)
	}
	if m := c.rpc(askRun(`99`)); m["id"] != 99.0 || !strings.Contains(fmt.Sprint(m["error"]), "too many calls are running") {
		t.Errorf("call %d: %v", maxCalls+1, m)
	}
	close(b.end)
	for range maxCalls {
		if m := c.rpc(""); m["result"] == nil {
			t.Fatalf("an open call: %v", m)
		}
	}
}

func TestTheEndOfTheInputWaitsForTheAnswers(t *testing.T) {
	t.Parallel()
	b, out := slow(), &bytes.Buffer{}
	ended := make(chan error, 1)
	go func() {
		ended <- serve(context.Background(), strings.NewReader(askRun(`1`)+"\n"+askRun(`2`)), out, b, "test")
	}()
	b.next(t)
	b.next(t)
	select {
	case err := <-ended:
		t.Fatalf("it ended with %v before the answers", err)
	case <-time.After(20 * time.Millisecond):
	}
	close(b.end)
	if err := <-ended; err != nil || strings.Count(out.String(), "\n") != 2 {
		t.Errorf("%v, answers:\n%s", err, out)
	}
}

type tornPipe struct{}

func (tornPipe) Write([]byte) (int, error) { return 0, errors.New("nobody reads") }

func TestAnAnswerThatNobodyReadsEndsTheServer(t *testing.T) {
	t.Parallel()
	b := slow()
	close(b.end)
	if err := serve(context.Background(), strings.NewReader(askRun(`1`)), tornPipe{}, b, "test"); err == nil || err.Error() != "nobody reads" {
		t.Errorf("error = %v", err)
	}
}

func TestACallThatEndsAfterTheSessionIsNotReported(t *testing.T) {
	t.Parallel()
	tr := newTracker(time.Now, nopReporter{})
	tr.called("get_run")
	tr.close()
	tr.called("get_run")
	tr.initialized("late", "1", "1")
}

type gitHubLog struct {
	mu    sync.Mutex
	paths []string
}

func (l *gitHubLog) take() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := l.paths
	l.paths = nil
	return out
}

func startLogged(t *testing.T) (*client, *gitHubLog) {
	t.Helper()
	t.Setenv("MITOSHI_TOKEN", "test-token")
	l, inner := &gitHubLog{}, githubtest.Serve(t).Config.Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.paths = append(l.paths, strings.TrimPrefix(r.URL.Path, "/repos/"+githubtest.Repo))
		l.mu.Unlock()
		inner.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return start(t, &githubBackend{apiURL: srv.URL, dir: githubtest.Clone(t)}), l
}

func TestTheFirstAnswersAskGitHubNothing(t *testing.T) {
	c, log := startLogged(t)
	for i, method := range []string{"initialize", "tools/list", "ping"} {
		if m := c.rpc(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q}`, i, method)); m["result"] == nil {
			t.Fatalf("%s: %v", method, m)
		}
	}
	if asked := log.take(); len(asked) > 0 {
		t.Errorf("GitHub was asked for %q", asked)
	}
}

type lateBackend struct {
	fakeBackend
	view model.RunView
}

func (b lateBackend) RunDiagnosis(context.Context, string) (model.RunView, error) { return b.view, nil }

func TestADiagnosisThatIsNotWholeSaysSo(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		view model.RunView
		says bool
	}{
		"whole":                {model.RunView{Diagnosis: &model.Diagnosis{}}, false},
		"nothing failed":       {model.RunView{}, false},
		"the logs came late":   {model.RunView{Late: true}, true},
		"a log is not written": {model.RunView{Diagnosis: &model.Diagnosis{Partial: true}}, true},
	} {
		got, err := getDiagnosis(t.Context(), lateBackend{view: tc.view}, json.RawMessage(`{"url":"`+githubtest.RunURL+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		if text, _ := got.(map[string]any)["incomplete"].(string); strings.Contains(text, "Ask again") != tc.says {
			t.Errorf("%s: %q", name, text)
		}
	}
}

func TestADiagnosisReadsOnlyWhatTellsWhy(t *testing.T) {
	const file = "/contents/.github/workflows/ci.yml"
	for name, tc := range map[string]struct {
		url  string
		want []string
	}{
		"passed": {"https://github.com/o/calc/actions/runs/70", []string{"/actions/runs/70", "/actions/runs/70/attempts/1/jobs", file}},
		"failed": {githubtest.RunURL, []string{
			"/actions/jobs/710/logs", "/actions/runs", "/actions/runs/70/attempts/1/jobs", "/actions/runs/71", "/actions/runs/71/attempts/1/jobs", "/check-runs/710/annotations", file,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			c, log := startLogged(t)
			out, isErr := c.call(1, "get_diagnosis", `{"url":"`+tc.url+`"}`)
			if raw, _ := json.Marshal(out); isErr || strings.Contains(string(raw), githubtest.FailedFor) != (name == "failed") {
				t.Fatalf("%s", raw)
			}
			asked := log.take()
			if slices.Sort(asked); !slices.Equal(asked, tc.want) {
				t.Errorf("it asks for %q, want %q", asked, tc.want)
			}
		})
	}
}
