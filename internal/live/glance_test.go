package live_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/follow"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/sampler"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	seenRepo = "o/r"
	seenRun  = 77
	workflow = "name: ci\non: push\njobs:\n  test:\n    timeout-minutes: 20\n    runs-on: ubuntu-latest\n    steps:\n      - run: go test ./...\n"
)

var schemes atomic.Int64

type fakeHub struct {
	mu     sync.Mutex
	run    func(now time.Time) model.Run
	asked  map[string]int
	billed int
	status int
	denied string
	takes  time.Duration
	base   string
	began  time.Time
}

func newFakeHub(run func(now time.Time) model.Run) *fakeHub {
	h := &fakeHub{run: run, asked: map[string]int{}, takes: 400 * time.Millisecond, began: time.Now()}
	scheme := fmt.Sprintf("fakehub%d", schemes.Add(1))
	http.DefaultTransport.(*http.Transport).RegisterProtocol(scheme, h)
	h.base = scheme + "://api"
	return h
}

func (h *fakeHub) set(change func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	change()
}

func (h *fakeHub) counts() (asked map[string]int, total, billed int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, n := range h.asked {
		total += n
	}
	return maps.Clone(h.asked), total, h.billed
}

func (h *fakeHub) forget() {
	h.set(func() { h.asked, h.billed = map[string]int{}, 0 })
}

func stamp(at *time.Time) any {
	if at == nil {
		return nil
	}
	return at.UTC().Format(time.RFC3339)
}

func wireRun(run model.Run) map[string]any {
	return map[string]any{
		"id": run.ID, "name": run.Workflow, "path": ".github/workflows/ci.yml", "run_number": 12, "run_attempt": run.Attempt, "event": "push",
		"status": run.Status, "conclusion": run.Conclusion, "display_title": run.Title, "head_branch": "main", "head_sha": "abc", "html_url": "https://github.com/o/r/actions/runs/77",
		"created_at": stamp(&run.CreatedAt), "run_started_at": stamp(&run.CreatedAt), "updated_at": stamp(&run.UpdatedAt), "repository": map[string]any{"full_name": seenRepo},
	}
}

func wireJobs(run model.Run) map[string]any {
	jobs := []map[string]any{}
	for _, j := range run.Jobs {
		steps := []map[string]any{}
		for _, s := range j.Steps {
			steps = append(steps, map[string]any{"number": s.Number, "name": s.Name, "status": s.Status, "conclusion": s.Conclusion, "started_at": stamp(s.StartedAt), "completed_at": stamp(s.CompletedAt)})
		}
		jobs = append(jobs, map[string]any{
			"id": j.ID, "run_id": run.ID, "run_attempt": run.Attempt, "name": j.Name, "status": j.Status, "conclusion": j.Conclusion, "steps": steps,
			"created_at": stamp(&j.CreatedAt), "started_at": stamp(j.StartedAt), "completed_at": stamp(j.CompletedAt),
		})
	}
	return map[string]any{"total_count": len(jobs), "jobs": jobs}
}

func earlier(id int64, now time.Time) model.Run {
	at := now.Add(-24 * time.Hour * time.Duration(80-id))
	end := at.Add(30 * time.Minute)
	return model.Run{
		RunRef: model.RunRef{ID: id, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: at, UpdatedAt: end,
		Jobs: []model.Job{{ID: id * 100, Name: "test", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: at, StartedAt: &at, CompletedAt: &end}},
	}
}

func (h *fakeHub) answer(path string, now time.Time) (kind string, body any) {
	rest := strings.TrimPrefix(path, "/repos/"+seenRepo)
	id := int64(0)
	if n, _ := fmt.Sscanf(rest, "/actions/runs/%d", &id); n == 1 {
		if id != seenRun {
			return "past", wireJobs(earlier(id, h.began))
		}
		run := h.run(now)
		switch {
		case strings.HasSuffix(rest, "/jobs"):
			return "jobs", wireJobs(run)
		case strings.HasSuffix(rest, "/artifacts"):
			return "artifacts", map[string]any{"total_count": 0, "artifacts": []any{}}
		}
		return "run", wireRun(run)
	}
	switch {
	case strings.HasSuffix(rest, "/actions/workflows"):
		return "workflows", map[string]any{"total_count": 1, "workflows": []any{}}
	case strings.HasSuffix(rest, "/runs"):
		list := []any{wireRun(h.run(now))}
		if strings.Contains(rest, "/workflows/") {
			list = nil
		}
		for i := int64(76); i > 72; i-- {
			list = append(list, wireRun(earlier(i, h.began)))
		}
		return "list", map[string]any{"total_count": len(list), "workflow_runs": list}
	case strings.HasPrefix(rest, "/contents/"):
		return "file", map[string]any{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(workflow))}
	case strings.Contains(rest, "/check-runs"):
		return "checks", map[string]any{"total_count": 0, "check_runs": []any{}}
	}
	return "other " + rest, map[string]any{}
}

func (h *fakeHub) RoundTrip(req *http.Request) (*http.Response, error) {
	h.mu.Lock()
	takes := h.takes
	h.mu.Unlock()
	select {
	case <-req.Context().Done():
		return nil, req.Context().Err()
	case <-time.After(takes):
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	kind, value := h.answer(req.URL.Path, time.Now())
	h.asked[kind]++
	body, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	status, tag := http.StatusOK, fmt.Sprintf(`"%x"`, sha256.Sum256(body))
	switch {
	case h.status != 0:
		status, body = h.status, []byte(`{"message":"no"}`)
	case h.denied == kind:
		status, body = http.StatusForbidden, []byte(`{"message":"Resource not accessible by personal access token"}`)
	case req.Header.Get("If-None-Match") == tag:
		status, body = http.StatusNotModified, nil
	}
	if status != http.StatusNotModified {
		h.billed++
	}
	head := http.Header{"Etag": {tag}, "Content-Type": {"application/json"}, "X-Ratelimit-Limit": {"5000"}, "X-Ratelimit-Remaining": {fmt.Sprint(5000 - h.billed)}, "X-Ratelimit-Reset": {fmt.Sprint(time.Now().Add(time.Hour).Unix())}}
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1, Header: head, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: req}, nil
}

func busy(began time.Time, lasts time.Duration, jobs, steps int, end model.Conclusion) func(now time.Time) model.Run {
	return func(now time.Time) model.Run {
		run := model.Run{RunRef: model.RunRef{ID: seenRun, Attempt: 1}, Workflow: "ci", Title: "fix: the thing", Status: model.StatusInProgress, CreatedAt: began, UpdatedAt: began}
		for j := range jobs {
			from, took := began.Add(time.Duration(j%7)*time.Second), lasts*time.Duration(j+1)/time.Duration(jobs)
			job := model.Job{ID: int64(j + 1), Name: fmt.Sprintf("test (%d)", j+1), Status: model.StatusInProgress, CreatedAt: began, StartedAt: &from}
			for s := range steps {
				at, till := from.Add(took*time.Duration(s)/time.Duration(steps)), from.Add(took*time.Duration(s+1)/time.Duration(steps))
				step := model.Step{Number: s + 1, Name: fmt.Sprintf("step %d", s+1), Status: model.StatusQueued}
				if !now.Before(at) {
					step.Status, step.StartedAt = model.StatusInProgress, &at
				}
				if !now.Before(till) {
					step.Status, step.Conclusion, step.CompletedAt = model.StatusCompleted, model.ConclusionSuccess, &till
				}
				job.Steps = append(job.Steps, step)
			}
			if till := from.Add(took); !now.Before(till) {
				job.Status, job.Conclusion, job.CompletedAt = model.StatusCompleted, model.ConclusionSuccess, &till
				if j == jobs-1 {
					job.Conclusion = end
				}
			}
			run.Jobs = append(run.Jobs, job)
		}
		if till := began.Add(lasts + 10*time.Second); !now.Before(till) {
			run.Status, run.Conclusion, run.UpdatedAt = model.StatusCompleted, end, till
		}
		return run
	}
}

type looked struct {
	*live.Poller
	hub *fakeHub
	gov *github.Governor
}

func onDemand(t *testing.T, h *fakeHub, tweak ...func(*live.Options)) looked {
	t.Helper()
	client := github.NewClient("tok", h.base)
	gov := github.NewGovernor(50, nil)
	client.SetGovernor(gov)
	src := github.NewSource(client)
	opt := live.Options{Repos: []string{seenRepo}, Source: src, Engine: engine.New(src, sampler.GitHubSamples(client)), Budget: gov, OnDemand: func(string) bool { return true }, ClientCounted: true}
	for _, change := range tweak {
		change(&opt)
	}
	p := live.New(opt)
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); _ = p.Run(ctx) }()
	t.Cleanup(func() { stop(); <-done })
	synctest.Wait()
	return looked{p, h, gov}
}

func follows(t *testing.T, p looked, sent *[]follow.Message) *follow.Service {
	t.Helper()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	s := follow.New(follow.Config{Store: st.(model.FollowStore), Look: p.Glance, Zone: time.UTC, Send: func(_ context.Context, _ string, m follow.Message) error {
		*sent = append(*sent, m)
		return nil
	}})
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); s.Run(ctx) }()
	t.Cleanup(func() { stop(); <-done })
	synctest.Wait()
	return s
}

func openPage(t *testing.T, p looked) (heard *atomic.Int64, seen func() model.RunView, leave func()) {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	if _, err := p.View(github.WithStale(ctx), seenRepo, seenRun, 1); err != nil {
		t.Fatal(err)
	}
	events, cancel := p.Subscribe(seenRepo, seenRun)
	heard = &atomic.Int64{}
	var last atomic.Pointer[model.RunView]
	var all sync.WaitGroup
	all.Go(func() {
		for e := range events {
			if v, ok := e.Data.(model.RunView); ok {
				last.Store(&v)
				heard.Add(1)
			}
		}
	})
	all.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(p.NextLook(seenRepo, seenRun, 1)):
				if v, err := p.RefreshRun(ctx, seenRepo, seenRun, 1); err == nil && v.Run.Status == model.StatusCompleted {
					return
				}
			}
		}
	})
	leave = sync.OnceFunc(func() { stop(); cancel(); all.Wait() })
	t.Cleanup(leave)
	return heard, func() model.RunView {
		if v := last.Load(); v != nil {
			return *v
		}
		return model.RunView{}
	}, leave
}

func person() string { return strings.Repeat("a", 64) }

func costOf(t *testing.T, lasts time.Duration, jobs int, page, followed bool) (asked map[string]int) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		h := newFakeHub(busy(time.Now(), lasts, jobs, 8, model.ConclusionFailure))
		p := onDemand(t, h)
		p.Refresh(t.Context(), seenRepo)
		h.forget()
		if page {
			openPage(t, p)
		}
		var sent []follow.Message
		if followed {
			if _, err := follows(t, p, &sent).Follow(t.Context(), person(), seenRepo, seenRun, []string{"team"}); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(lasts + time.Minute)
		synctest.Wait()
		got, total, billed := h.counts()
		asked = got
		t.Logf("%s of %d jobs, page %v, followed %v: %d requests, %d of them counted by GitHub: %v", lasts, jobs, page, followed, total, billed, asked)
		if followed && (len(sent) != 1 || sent[0].State.Conclusion != model.ConclusionFailure || sent[0].State.SeenEndAt.Sub(sent[0].State.EndedAt) > 16*time.Second) {
			t.Fatalf("told %+v", sent)
		}
	})
	return asked
}

func TestAFollowOfThirtyMinutesAsksForTheRunAlone(t *testing.T) {
	asked := costOf(t, 30*time.Minute, 28, false, true)
	if n := asked["run"] + asked["jobs"]; n > 165 || len(asked) != 2 {
		t.Errorf("asked %v, want at most 165 requests for the run and its jobs and nothing else", asked)
	}
}

func TestAFollowAndAnOpenPageShareOneReading(t *testing.T) {
	const lasts = 10 * time.Minute
	alone, page, both := costOf(t, lasts, 6, false, true), costOf(t, lasts, 6, true, false), costOf(t, lasts, 6, true, true)
	reads := func(asked map[string]int) int { return asked["run"] + asked["jobs"] }
	if n := reads(both); n > max(reads(alone), reads(page))+4 {
		t.Errorf("a followed run on an open page is read %d times, %d and %d times for one of the two", n, reads(alone), reads(page))
	}
	if both["checks"] > page["checks"]+1 || both["list"] > page["list"] {
		t.Errorf("following asks for other things too: %v, the page alone %v", both, page)
	}
}

func TestAnOpenPageShowsWhatTheFollowSees(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newFakeHub(busy(time.Now(), 10*time.Minute, 4, 5, model.ConclusionSuccess))
		p := onDemand(t, h)
		p.Refresh(t.Context(), seenRepo)
		if _, err := p.View(t.Context(), seenRepo, seenRun, 1); err != nil {
			t.Fatal(err)
		}
		events, leave := p.Subscribe(seenRepo, seenRun)
		defer leave()
		var last model.RunView
		var types []string
		var mu sync.Mutex
		go func() {
			for e := range events {
				mu.Lock()
				if v, ok := e.Data.(model.RunView); ok {
					last, types = v, append(types, e.Type)
				}
				mu.Unlock()
			}
		}()
		var sent []follow.Message
		if _, err := follows(t, p, &sent).Follow(t.Context(), person(), seenRepo, seenRun, nil); err != nil {
			t.Fatal(err)
		}
		done := func() int {
			synctest.Wait()
			mu.Lock()
			defer mu.Unlock()
			return len(last.Run.Jobs) - slicesCount(last.Run.Jobs, func(j model.Job) bool { return j.Status != model.StatusCompleted })
		}
		h.forget()
		time.Sleep(5*time.Minute + 20*time.Second)
		if n := done(); n != 2 || last.Run.Jobs[0].TimeoutMinutes != 20 {
			t.Fatalf("half way the page shows %d finished jobs, a limit of %d minutes", n, last.Run.Jobs[0].TimeoutMinutes)
		}
		row := p.Runs(seenRepo)[0]
		if asked, _, _ := h.counts(); row.JobsDone != 2 || asked["checks"] != 0 || asked["list"] != 0 {
			t.Fatalf("the list shows %d finished jobs, asked %v", row.JobsDone, asked)
		}
		time.Sleep(6 * time.Minute)
		if n := done(); n != 4 || last.Run.Status != model.StatusCompleted || types[len(types)-1] != model.EventRunCompleted {
			t.Fatalf("at the end: %d jobs, %s, events %v", n, last.Run.Status, types)
		}
		if row := p.Runs(seenRepo)[0]; row.Status != model.StatusCompleted {
			t.Fatalf("the list still says %s", row.Status)
		}
	})
}

func slicesCount(jobs []model.Job, is func(model.Job) bool) (n int) {
	for _, j := range jobs {
		if is(j) {
			n++
		}
	}
	return n
}

func TestAPageOpenedAfterAFollowShowsTheNewestWithoutARequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newFakeHub(busy(time.Now(), 10*time.Minute, 4, 5, model.ConclusionSuccess))
		p := onDemand(t, h)
		if _, err := p.View(t.Context(), seenRepo, seenRun, 1); err != nil {
			t.Fatal(err)
		}
		var sent []follow.Message
		if _, err := follows(t, p, &sent).Follow(t.Context(), person(), seenRepo, seenRun, nil); err != nil {
			t.Fatal(err)
		}
		time.Sleep(6 * time.Minute)
		h.forget()
		ctx := github.WithStale(t.Context())
		if _, err := p.View(ctx, seenRepo, seenRun, 1); err != nil {
			t.Fatal(err)
		}
		time.Sleep(3 * time.Second)
		v, err := p.View(ctx, seenRepo, seenRun, 1)
		if n := slicesCount(v.Run.Jobs, func(j model.Job) bool { return j.Status == model.StatusCompleted }); err != nil || n != 2 {
			t.Fatalf("%d finished jobs, %v", n, err)
		}
		if asked, _, _ := h.counts(); asked["run"]+asked["jobs"] != 0 {
			t.Fatalf("asked %v for what the follow had read", asked)
		}
	})
}

func TestARefreshRightAfterALookReadsTheRunNoSecondTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newFakeHub(busy(time.Now(), 10*time.Minute, 4, 5, model.ConclusionSuccess))
		p := onDemand(t, h)
		if _, err := p.View(t.Context(), seenRepo, seenRun, 1); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		h.forget()
		var all sync.WaitGroup
		var got model.Glimpse
		all.Go(func() { got, _ = p.Glance(t.Context(), seenRepo, seenRun, model.Glimpse{}, 15*time.Second) })
		time.Sleep(100 * time.Millisecond)
		all.Go(func() { _, _ = p.RefreshRun(t.Context(), seenRepo, seenRun, 1) })
		all.Wait()
		if asked, n, _ := h.counts(); asked["jobs"] != 1 || n != 1 {
			t.Fatalf("asked %v, want the jobs once and nothing else", asked)
		}
		if len(got.Run.Jobs) != 4 || got.At.IsZero() {
			t.Fatalf("got %+v", got)
		}
		h.forget()
		time.Sleep(5 * time.Second)
		if _, err := p.RefreshRun(t.Context(), seenRepo, seenRun, 1); err != nil {
			t.Fatal(err)
		}
		if again, err := p.Glance(t.Context(), seenRepo, seenRun, got, 15*time.Second); err != nil || !again.At.After(got.At) {
			t.Fatalf("the look after the refresh: %v, %v", again.At, err)
		}
		if asked, _, _ := h.counts(); asked["jobs"] != 1 {
			t.Fatalf("asked %v, want the jobs once", asked)
		}
	})
}

func TestATimerLeavesWhatGitHubRefusedAloneAndAPersonAsksAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newFakeHub(busy(time.Now(), 40*time.Minute, 4, 5, model.ConclusionSuccess))
		h.denied = "checks"
		p := onDemand(t, h)
		p.Refresh(t.Context(), seenRepo)
		h.forget()
		openPage(t, p)
		time.Sleep(29*time.Minute + 2*time.Second)
		synctest.Wait()
		if asked, _, _ := h.counts(); asked["checks"] > 3 || asked["jobs"] < 170 {
			t.Fatalf("a page open for half an hour asked %v, want the samples it may not read once in ten minutes", asked)
		}
		h.forget()
		for looked := 0; looked == 0; _, looked, _ = h.counts() {
			time.Sleep(time.Second)
		}
		synctest.Wait()
		h.forget()
		for range 2 {
			if _, err := p.RefreshRun(github.WithAsk(t.Context()), seenRepo, seenRun, 1); err != nil {
				t.Fatal(err)
			}
		}
		if asked, _, _ := h.counts(); asked["checks"] != 1 || asked["jobs"] != 0 {
			t.Fatalf("two clicks right after the timer asked %v, want the refused samples once and the jobs of the timer", asked)
		}
	})
}

func TestALookWaitsForTheReadingUnderWay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newFakeHub(busy(time.Now(), 10*time.Minute, 4, 5, model.ConclusionSuccess))
		p := onDemand(t, h)
		var all sync.WaitGroup
		all.Go(func() { _, _ = p.View(t.Context(), seenRepo, seenRun, 1) })
		time.Sleep(100 * time.Millisecond)
		got, err := p.Glance(t.Context(), seenRepo, seenRun, model.Glimpse{}, 15*time.Second)
		if err != nil || len(got.Run.Jobs) != 4 {
			t.Fatalf("got %+v, %v", got, err)
		}
		all.Wait()
		if asked, _, _ := h.counts(); asked["run"] != 1 || asked["jobs"] != 1 {
			t.Fatalf("asked %v, want one reading for the two", asked)
		}
		time.Sleep(time.Minute)
		h.set(func() { h.takes = 10 * time.Second })
		all.Go(func() { _, _ = p.RefreshRun(t.Context(), seenRepo, seenRun, 1) })
		time.Sleep(100 * time.Millisecond)
		ctx, stop := context.WithTimeout(t.Context(), time.Second)
		defer stop()
		if _, err := p.Glance(ctx, seenRepo, seenRun, got, 15*time.Second); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("a look that waits too long: %v", err)
		}
		all.Wait()
	})
}

func TestWebhooksAnswerForALook(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		at := busy(began, 10*time.Minute, 4, 5, model.ConclusionSuccess)
		h := newFakeHub(at)
		p := onDemand(t, h)
		got, err := p.Glance(t.Context(), seenRepo, seenRun, model.Glimpse{}, 15*time.Second)
		if err != nil || got.Pushed {
			t.Fatalf("got %+v, %v", got, err)
		}
		time.Sleep(3 * time.Minute)
		h.forget()
		job := at(time.Now()).Jobs[0]
		ref := model.RunRef{Provider: "github", Repo: seenRepo, ID: seenRun, Attempt: 1}
		p.ApplyHook(github.Hook{Event: "workflow_job", Repo: seenRepo, Ref: ref, Job: &job})
		got, err = p.Glance(t.Context(), seenRepo, seenRun, got, 15*time.Second)
		if err != nil || !got.Pushed || got.Run.Jobs[0].Status != model.StatusCompleted {
			t.Fatalf("got %+v, %v", got, err)
		}
		if _, total, _ := h.counts(); total != 0 {
			t.Fatalf("%d requests for what a webhook told", total)
		}
		time.Sleep(3 * time.Minute)
		var all sync.WaitGroup
		all.Go(func() { got, err = p.Glance(t.Context(), seenRepo, seenRun, got, 15*time.Second) })
		time.Sleep(100 * time.Millisecond)
		over := at(began.Add(20 * time.Minute))
		over.RunRef = ref
		p.ApplyHook(github.Hook{Event: "workflow_run", Repo: seenRepo, Ref: ref, Run: &over})
		all.Wait()
		if asked, _, _ := h.counts(); err != nil || asked["jobs"] != 1 || got.Run.Status != model.StatusCompleted {
			t.Fatalf("a webhook that came during a look: %s, asked %v, %v", got.Run.Status, asked, err)
		}
	})
}

func TestALookFindsANewAttempt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		first, second := busy(began, 2*time.Minute, 2, 2, model.ConclusionFailure), busy(began.Add(10*time.Minute), 10*time.Minute, 3, 2, model.ConclusionSuccess)
		h := newFakeHub(func(now time.Time) model.Run {
			if now.Before(began.Add(10 * time.Minute)) {
				return first(now)
			}
			run := second(now)
			run.Attempt = 2
			return run
		})
		p := onDemand(t, h)
		time.Sleep(5 * time.Minute)
		got, err := p.Glance(t.Context(), seenRepo, seenRun, model.Glimpse{}, time.Minute)
		if err != nil || got.Run.Status != model.StatusCompleted || got.Run.Attempt != 1 {
			t.Fatalf("got %+v, %v", got, err)
		}
		h.forget()
		held := got
		held.Run.Jobs = nil
		time.Sleep(time.Minute)
		if got, err = p.Glance(t.Context(), seenRepo, seenRun, held, time.Minute); err != nil || !got.At.After(held.At) {
			t.Fatalf("got %+v, %v", got, err)
		}
		if asked, _, billed := h.counts(); asked["run"] != 1 || asked["jobs"] != 0 || billed != 0 {
			t.Fatalf("a run that is over asks %v, %d counted; want the run once for nothing", asked, billed)
		}
		time.Sleep(5 * time.Minute)
		if got, err = p.Glance(t.Context(), seenRepo, seenRun, got, time.Minute); err != nil || got.Run.Attempt != 2 || len(got.Run.Jobs) != 3 || got.Run.Status != model.StatusInProgress {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
}

func TestAnAttemptOpenByItsNumberSaysNothingOfANewerOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newFakeHub(busy(time.Now().Add(-time.Hour), 2*time.Minute, 2, 2, model.ConclusionFailure))
		p := onDemand(t, h)
		if _, err := p.View(t.Context(), seenRepo, seenRun, 1); err != nil {
			t.Fatal(err)
		}
		h.forget()
		got, err := p.Glance(t.Context(), seenRepo, seenRun, model.Glimpse{}, model.AnyAge)
		if _, total, _ := h.counts(); err != nil || total != 0 || got.Run.Status != model.StatusCompleted || len(got.Run.Jobs) != 2 {
			t.Fatalf("what is known: %+v, %v, %d requests", got, err, total)
		}
		if got, err = p.Glance(t.Context(), seenRepo, seenRun, model.Glimpse{}, time.Minute); err != nil || got.Run.Status != model.StatusCompleted {
			t.Fatalf("got %+v, %v", got, err)
		}
		if asked, _, _ := h.counts(); asked["run"] != 1 {
			t.Fatalf("asked %v, want the latest attempt looked for", asked)
		}
	})
}

func TestARunThatWaitsIsAskedForItself(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		going := busy(began, 10*time.Minute, 2, 2, model.ConclusionSuccess)
		h := newFakeHub(func(now time.Time) model.Run {
			run := going(now)
			if now.Sub(began) < 3*time.Minute {
				run.Status = "waiting"
				for i := range run.Jobs {
					run.Jobs[i].Status, run.Jobs[i].Steps = "waiting", nil
				}
			}
			return run
		})
		p := onDemand(t, h)
		got, err := p.Glance(t.Context(), seenRepo, seenRun, model.Glimpse{}, 15*time.Second)
		if err != nil || got.Run.Status != "waiting" {
			t.Fatalf("got %+v, %v", got, err)
		}
		time.Sleep(time.Minute)
		h.forget()
		if got, err = p.Glance(t.Context(), seenRepo, seenRun, got, 15*time.Second); err != nil || got.Run.Status != "waiting" {
			t.Fatalf("got %+v, %v", got, err)
		}
		if asked, _, billed := h.counts(); asked["run"] != 1 || asked["jobs"] != 1 || billed != 0 {
			t.Fatalf("asked %v, %d of them counted", asked, billed)
		}
		time.Sleep(3 * time.Minute)
		if got, err = p.Glance(t.Context(), seenRepo, seenRun, got, 15*time.Second); err != nil || got.Run.Status != model.StatusInProgress || got.Run.Jobs[0].Status != model.StatusInProgress {
			t.Fatalf("got %+v, %v", got, err)
		}
		h.forget()
		time.Sleep(time.Minute)
		if _, err = p.Glance(t.Context(), seenRepo, seenRun, got, 15*time.Second); err != nil {
			t.Fatal(err)
		}
		if asked, total, _ := h.counts(); total != 1 || asked["jobs"] != 1 {
			t.Fatalf("a run whose jobs run asks %v, want the jobs only", asked)
		}
	})
}

func TestALookThatFailsKeepsWhatIsKnown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newFakeHub(busy(time.Now(), 10*time.Minute, 2, 2, model.ConclusionSuccess))
		p := onDemand(t, h)
		got, err := p.Glance(t.Context(), seenRepo, seenRun, model.Glimpse{}, 15*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		h.set(func() { h.status = http.StatusNotFound })
		again, err := p.Glance(t.Context(), seenRepo, seenRun, got, 15*time.Second)
		var api *github.APIError
		if !errors.As(err, &api) || api.Status != http.StatusNotFound || !again.At.Equal(got.At) || len(again.Run.Jobs) != 2 {
			t.Fatalf("got %+v, %v", again, err)
		}
		if _, err := p.Glance(t.Context(), "x/other", 1, model.Glimpse{}, 0); !errors.Is(err, live.ErrNotFollowed) {
			t.Fatalf("a repository that is not read: %v", err)
		}
	})
}
