package server

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cachelog"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/api"
)

const cacheLog = "2026-12-01T10:00:00.0000000Z Current runner version: '2.321.0'\n" +
	"2026-12-01T10:00:01.0000000Z ##[group]Run actions/cache@v4\n" +
	"2026-12-01T10:00:01.0000000Z   key: npm-abc\n" +
	"2026-12-01T10:00:01.0000000Z   restore-keys: npm-\n" +
	"2026-12-01T10:00:01.0000000Z ##[endgroup]\n" +
	"2026-12-01T10:00:02.0000000Z Cache hit for restore-key: npm-old\n" +
	"2026-12-01T10:00:03.0000000Z Cache Size: ~2 MB (2097152 B)\n" +
	"2026-12-01T10:00:04.5000000Z Cache restored from key: npm-old\n" +
	"2026-12-01T10:00:05.0000000Z ##[group]Run npm ci\n" +
	"2026-12-01T10:00:05.0000000Z ##[endgroup]\n" +
	"2026-12-01T10:01:00.0000000Z Post job cleanup.\n" +
	"2026-12-01T10:01:02.0000000Z Cache saved with key: npm-abc\n"

func cacheView() model.RunView {
	v := diagView("o/r")
	setup := diagStep(1, "Run actions/setup-node@v6", model.ConclusionSuccess)
	v.Run.Jobs = []model.Job{
		{ID: 20, Name: "unit", Status: model.StatusCompleted, Steps: []model.Step{
			diagStep(1, "Set up job", model.ConclusionSuccess), diagStep(2, "Packages", model.ConclusionSuccess),
			diagStep(3, "Install", model.ConclusionSuccess), diagStep(9, "Post Packages", model.ConclusionSuccess),
		}},
		{ID: 21, Name: "docs", Status: model.StatusCompleted, Steps: []model.Step{
			diagStep(1, "Set up job", model.ConclusionSuccess), diagStep(2, "Run actions/checkout@v6", model.ConclusionSuccess),
			diagStep(3, "Spell", model.ConclusionSuccess), diagStep(4, "Post Run actions/checkout@v6", model.ConclusionSuccess),
		}},
		{ID: 22, Name: "old", Status: model.StatusCompleted, Steps: []model.Step{setup}},
		{ID: 23, Name: "now", Status: model.StatusInProgress, Steps: []model.Step{setup}},
		{ID: 24, Name: "refused", Status: model.StatusCompleted, Steps: []model.Step{setup}},
	}
	return v
}

func TestARunSaysWhatEachStepDidWithItsCache(t *testing.T) {
	fake := &fakeDiag{
		logs:   map[int64]string{20: cacheLog},
		logErr: map[int64]error{22: model.ErrLogGone, 24: &github.RateLimitError{Reset: diagNow.Add(20 * time.Minute)}},
	}
	h := diagServer(t, fake, func(s *Server) { s.deps.Hub.(*fakeHub).view = cacheView() })
	var got api.RunCaches
	for range 2 {
		rec := do(h, http.MethodGet, "/api/run/cache?repo=o/r&id=1", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
	}
	states := map[string]string{}
	for _, j := range got.Jobs {
		states[j.Name] = j.State
		if j.Uses == nil || (j.State != api.CachesRead && len(j.Uses) > 0) {
			t.Errorf("%s is %s with %v", j.Name, j.State, j.Uses)
		}
	}
	for name, want := range map[string]string{"unit": api.CachesRead, "docs": api.CachesNone, "old": api.CachesGone, "now": api.CachesRunning, "refused": api.CachesUnread} {
		if states[name] != want {
			t.Errorf("%s is %q, want %q", name, states[name], want)
		}
	}
	if !strings.Contains(got.Reason, "request budget is spent") || got.Pending != 0 {
		t.Errorf("reason %q, pending %d", got.Reason, got.Pending)
	}
	uses := got.Jobs[0].Uses
	if len(uses) != 2 {
		t.Fatalf("uses = %+v", uses)
	}
	if u := uses[0]; u.Step != 2 || u.Result != cachelog.Partial || u.Key != "npm-old" || *u.SizeBytes != 2<<20 || *u.MS != 3500 {
		t.Errorf("restore = %+v", u)
	}
	if u := uses[1]; u.Step != 9 || u.Result != cachelog.Saved || u.Key != "npm-abc" || *u.MS != 2000 {
		t.Errorf("save = %+v", u)
	}
	if n := fake.logCalls.Load(); n != 3 {
		t.Errorf("%d logs were asked for, want one for each of the three jobs that may hold a cache", n)
	}
}

func TestTheLogsOfARunAreAskedForTogether(t *testing.T) {
	logs := &wantedLogs{fakeDiag: &fakeDiag{}}
	h := diagServer(t, nil, func(s *Server) {
		s.deps.Hub.(*fakeHub).view = cacheView()
		s.deps.Source = logs
	})
	do(h, http.MethodGet, "/api/run/cache?repo=o/r&id=1", nil)
	finished := []int64{20, 22, 24}
	if got := logs.asked(); !slices.Equal(got, finished) {
		t.Fatalf("read the logs of %v, want those of the finished jobs that may hold a cache, %v", got, finished)
	}
	for id, want := range logs.wanted {
		if !slices.Equal(want.Jobs, finished) || want.Run.ID != 1 || len(want.Run.Jobs) != 5 {
			t.Errorf("log %d was asked for as one of %v of run %d with %d jobs", id, want.Jobs, want.Run.ID, len(want.Run.Jobs))
		}
	}
}

type wantedLogs struct {
	*fakeDiag
	cut    bool
	mu     sync.Mutex
	wanted map[int64]model.LogsWanted
}

func (l *wantedLogs) JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error) {
	want, _ := model.LogsWantedBy(ctx)
	l.mu.Lock()
	if l.wanted == nil {
		l.wanted = map[int64]model.LogsWanted{}
	}
	l.wanted[jobID] = want
	l.mu.Unlock()
	log, err := l.fakeDiag.JobLog(ctx, repo, jobID, completed)
	log.Truncated = l.cut
	return log, err
}

func (l *wantedLogs) asked() []int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Sorted(maps.Keys(l.wanted))
}

func TestACutLogHasNoCachesBecauseItsLinesHaveNoStep(t *testing.T) {
	h := diagServer(t, nil, func(s *Server) {
		s.deps.Hub.(*fakeHub).view = cacheView()
		s.deps.Source = cutLog{&fakeDiag{}}
	})
	var got api.RunCaches
	if err := json.Unmarshal(do(h, http.MethodGet, "/api/run/cache?repo=o/r&id=1", nil).Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if j := got.Jobs[0]; j.State != api.CachesTooLong || len(j.Uses) != 0 {
		t.Errorf("job = %+v", j)
	}
}

func TestTheCachesOfARunRejectBadInput(t *testing.T) {
	h := diagServer(t, &fakeDiag{}, nil)
	for target, status := range map[string]int{
		"/api/run/cache?repo=o/r":                http.StatusBadRequest,
		"/api/run/cache?repo=o/r&id=-1":          http.StatusBadRequest,
		"/api/run/cache?repo=o/r&id=1&attempt=x": http.StatusBadRequest,
	} {
		if rec := do(h, http.MethodGet, target, nil); rec.Code != status {
			t.Errorf("%s: %d, want %d", target, rec.Code, status)
		}
	}
}

type cutLog struct{ *fakeDiag }

func (cutLog) JobLog(context.Context, string, int64, bool) (model.JobLog, error) {
	return model.JobLog{Text: cacheLog, SkippedLines: 40, Truncated: true}, nil
}
