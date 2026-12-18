package sampler

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeGetter struct {
	pages map[string]string
	calls []string
	fail  int
}

func (f *fakeGetter) GetJSON(_ context.Context, path string, v any) error {
	f.calls = append(f.calls, path)
	if f.fail > 0 {
		f.fail--
		return errors.New("boom")
	}
	body, ok := f.pages[path]
	if !ok {
		return errors.New("404")
	}
	return decodeInto(body, v)
}

func TestResolveJobIDMatchesRunnerAndStatus(t *testing.T) {
	t.Parallel()
	g := &fakeGetter{pages: map[string]string{
		"/repos/o/r/actions/runs/9/attempts/2/jobs?per_page=100&page=1": `{"jobs":[
			{"id":1,"runner_name":"GitHub Actions 1","status":"in_progress"},
			{"id":2,"runner_name":"GitHub Actions 2","status":"completed"},
			{"id":3,"runner_name":"GitHub Actions 2","status":"in_progress"}]}`,
	}}
	id := ResolveJobID(context.Background(), g, "o/r", "9", "2", "GitHub Actions 2", func(time.Duration) {})
	if id != 3 {
		t.Fatalf("id = %d", id)
	}
}

func TestResolveJobIDRetriesThreeTimesWithBackoffThenGivesUp(t *testing.T) {
	t.Parallel()
	g := &fakeGetter{fail: 10}
	var slept []time.Duration
	id := ResolveJobID(context.Background(), g, "o/r", "9", "", "r", func(d time.Duration) { slept = append(slept, d) })
	if id != 0 || len(g.calls) != 3 || len(slept) != 2 || slept[1] != 2*slept[0] {
		t.Fatalf("id %d calls %d slept %v", id, len(g.calls), slept)
	}
	if !strings.Contains(g.calls[0], "/attempts/1/") {
		t.Fatalf("default attempt: %s", g.calls[0])
	}
}

func TestResolveJobIDRecoversOnSecondTry(t *testing.T) {
	t.Parallel()
	g := &fakeGetter{fail: 1, pages: map[string]string{
		"/repos/o/r/actions/runs/9/attempts/1/jobs?per_page=100&page=1": `{"jobs":[{"id":8,"runner_name":"r","status":"in_progress"}]}`,
	}}
	if id := ResolveJobID(context.Background(), g, "o/r", "9", "1", "r", func(time.Duration) {}); id != 8 {
		t.Fatalf("id = %d", id)
	}
}

func TestResolveJobIDWithoutEnvIsZero(t *testing.T) {
	t.Parallel()
	g := &fakeGetter{}
	if ResolveJobID(context.Background(), g, "", "9", "1", "r", func(time.Duration) {}) != 0 || len(g.calls) != 0 {
		t.Fatal("must not call the API without a repository")
	}
}
