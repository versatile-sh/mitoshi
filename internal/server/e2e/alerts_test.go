package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type inbox struct {
	*httptest.Server
	mu   sync.Mutex
	sent []notify.Payload
}

func newInbox(t *testing.T) *inbox {
	t.Helper()
	b := &inbox{}
	b.Server = httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var p notify.Payload
		if err := json.Unmarshal(body, &p); err != nil {
			t.Errorf("%s: %v", body, err)
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		b.sent = append(b.sent, p)
	}))
	t.Cleanup(b.Close)
	return b
}

func (b *inbox) messages() (runs []int64, all []notify.Payload) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, p := range b.sent {
		runs = append(runs, p.Run.ID)
	}
	return runs, slices.Clone(b.sent)
}

type server struct {
	t     *testing.T
	dsn   string
	inbox *inbox
	on    []string
	clock sync.Mutex
	now   time.Time

	st   model.Store
	n    *notify.Notifier
	s    *Service
	rec  func(run model.Run) model.E2ERecord
	refs *model.BranchBook
}

func newServer(t *testing.T, dsn string, on ...string) *server {
	t.Helper()
	sv := &server{t: t, dsn: dsn, inbox: newInbox(t), on: on, now: time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC), refs: &model.BranchBook{}}
	sv.refs.Set("o/r", "main")
	sv.start()
	t.Cleanup(sv.stop)
	return sv
}

func (sv *server) start() {
	sv.t.Helper()
	var err error
	if sv.st, err = store.Open(sv.dsn); err != nil {
		sv.t.Fatal(err)
	}
	clock := func() time.Time {
		sv.clock.Lock()
		defer sv.clock.Unlock()
		return sv.now
	}
	specs := []notify.Spec{{Type: notify.TypeGeneric, URLEnv: "U", On: sv.on}}
	if sv.n, err = notify.New(context.Background(), specs, notify.Options{Now: clock, Getenv: func(string) string { return sv.inbox.URL }}); err != nil {
		sv.t.Fatal(err)
	}
	cfg := Config{
		Source: &source{rec: func(run model.Run) (model.E2ERecord, error) { return sv.rec(run), nil }}, Store: sv.st, Branches: sv.refs,
		Globs: func() []string { return nil }, MediaDir: sv.t.TempDir(), Now: clock, Alerts: sv.n, PublicURL: "https://mitoshi.example.com/",
	}
	if sv.dsn == "memory" {
		cfg.AlertsSince = sv.now
	}
	sv.s = New(cfg)
}

func (sv *server) setNow(now time.Time) {
	sv.clock.Lock()
	defer sv.clock.Unlock()
	sv.now = now
}

func (sv *server) stop() {
	sv.n.Close()
	sv.s.Close()
	_ = sv.st.Close()
}

func (sv *server) restart() {
	sv.t.Helper()
	sv.stop()
	sv.start()
}

func runOf(id int64) model.Run {
	start := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC).Add(time.Duration(id) * time.Hour)
	end := start.Add(10 * time.Minute)
	return model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: id, Attempt: 1}, Workflow: "e2e", Branch: "main", Event: "push", SHA: fmt.Sprintf("%040d", id),
		Status: model.StatusCompleted, CreatedAt: start, StartedAt: &start, CompletedAt: &end, Jobs: []model.Job{{ID: 1}},
	}
}

func resultsOf(run model.Run, outcomes map[string]model.E2EOutcome) model.E2ERecord {
	flaky := 0
	report := model.E2ERun{Framework: model.E2EPlaywright, Unavailable: []string{}, Projects: []model.E2EProject{{Name: "chromium"}}}
	var details []model.E2ETestRecord
	for _, name := range slices.Sorted(maps.Keys(outcomes)) {
		if outcomes[name] == model.E2EFlaky {
			flaky++
		}
		one := model.E2ETest{ID: fmt.Sprintf("%032x", name), Spec: "tests/" + name + ".spec.ts", Project: "chromium", TitlePath: []string{"shop", name}, Outcome: outcomes[name], Retries: new(int)}
		report.Tests = append(report.Tests, one)
		details = append(details, model.E2ETestRecord{Test: one})
	}
	report.Totals = model.E2ETotals{Tests: len(outcomes), Flaky: &flaky}
	return model.E2ERecord{
		Ref: run.RunRef, Workflow: run.Workflow, Branch: run.Branch, SHA: run.SHA, At: startOf(run),
		Runs: []model.E2ERunRecord{{Run: report, Tests: details}},
	}
}

func (sv *server) finish(run model.Run, outcomes map[string]model.E2EOutcome) {
	sv.t.Helper()
	sv.setNow(later(sv.now, endOf(run).Add(time.Minute)))
	sv.rec = func(run model.Run) model.E2ERecord { return resultsOf(run, outcomes) }
	if _, err := sv.s.load(context.Background(), run); err != nil {
		sv.t.Fatal(err)
	}
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

var sequence = []model.E2EOutcome{model.E2EPassed, model.E2EFailed, model.E2EFailed, model.E2EFailed, model.E2EPassed, model.E2EFailed, model.E2EFailed}

func TestABrokenTestIsToldOnceAlsoWithARestart(t *testing.T) {
	t.Parallel()
	for restartAfter := range len(sequence) {
		t.Run(fmt.Sprintf("restart after run %d", restartAfter), func(t *testing.T) {
			t.Parallel()
			sv := newServer(t, "file:"+t.TempDir(), notify.EventBrokenTest)
			for i, o := range sequence {
				sv.finish(runOf(int64(i+1)), map[string]model.E2EOutcome{"pay": o, "search": model.E2EPassed})
				if restartAfter > 0 && i+1 <= restartAfter {
					sv.restart()
				}
			}
			sv.n.Close()
			got, all := sv.inbox.messages()
			if !slices.Equal(got, []int64{3, 7}) {
				t.Fatalf("told after runs %v, want 3 and 7", got)
			}
			first := all[0]
			if b := first.BrokenTests; first.Event != notify.EventBrokenTest || b.Total != 1 || b.Tests[0].Title != "shop › pay" || b.Tests[0].FailingSince.ID != 2 ||
				b.Tests[0].URL != "https://mitoshi.example.com/#/tests/results/o/r/test/"+b.Tests[0].ID {
				t.Errorf("message = %+v", first)
			}
		})
	}
}

func TestAStoreThatForgetsNeverRepeatsAnAlert(t *testing.T) {
	t.Parallel()
	for name, reread := range map[string][]int64{"nothing read again": nil, "newest first": {4, 3, 2, 1}, "oldest first": {1, 2, 3, 4}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sv := newServer(t, "memory", notify.EventBrokenTest)
			for id := int64(1); id <= 4; id++ {
				sv.finish(runOf(id), map[string]model.E2EOutcome{"pay": sequence[id-1]})
			}
			sv.setNow(sv.now.Add(time.Minute))
			sv.restart()
			for _, id := range reread {
				sv.finish(runOf(id), map[string]model.E2EOutcome{"pay": sequence[id-1]})
			}
			for id := int64(5); id <= 7; id++ {
				sv.finish(runOf(id), map[string]model.E2EOutcome{"pay": sequence[id-1]})
			}
			sv.n.Close()
			if got, _ := sv.inbox.messages(); !slices.Equal(got, []int64{3, 7}) {
				t.Errorf("told after runs %v, want 3 and 7", got)
			}
		})
	}
}

func TestOneMessageListsTheTestsOfARun(t *testing.T) {
	t.Parallel()
	sv := newServer(t, "memory", notify.EventBrokenTest)
	all := func(o model.E2EOutcome) map[string]model.E2EOutcome {
		out := map[string]model.E2EOutcome{}
		for i := range 13 {
			out[fmt.Sprintf("t%02d", i)] = o
		}
		return out
	}
	sv.finish(runOf(1), all(model.E2EPassed))
	sv.finish(runOf(2), all(model.E2EFailed))
	sv.finish(runOf(3), all(model.E2EFailed))
	sv.n.Close()
	if _, all := sv.inbox.messages(); len(all) != 1 || all[0].BrokenTests.Total != 13 || len(all[0].BrokenTests.Tests) != 10 {
		t.Errorf("sent = %+v", all)
	}
}

func TestOnlyTheDefaultBranchAndTestsOutOfQuarantineAlert(t *testing.T) {
	t.Parallel()
	sv := newServer(t, "memory", notify.EventBrokenTest)
	if _, err := sv.st.(model.QuarantineStore).PutQuarantine(context.Background(), model.QuarantineEntry{Repo: "o/r", Suite: "tests/known.spec.ts", Name: "shop › known", Actor: "alice", At: sv.now}); err != nil {
		t.Fatal(err)
	}
	for id, o := range sequence[:3] {
		sv.finish(runOf(int64(id+1)), map[string]model.E2EOutcome{"known": o})
		branch := runOf(int64(id + 101))
		branch.Branch = "topic"
		branch.CreatedAt, branch.StartedAt, branch.CompletedAt = runOf(int64(id+1)).CreatedAt, runOf(int64(id+1)).StartedAt, runOf(int64(id+1)).CompletedAt
		sv.finish(branch, map[string]model.E2EOutcome{"pay": o})
	}
	sv.n.Close()
	if got, _ := sv.inbox.messages(); len(got) != 0 {
		t.Errorf("told after runs %v", got)
	}
}

func TestAFlakyTestInQuarantineDoesNotRaiseTheRate(t *testing.T) {
	t.Parallel()
	sv := newServer(t, "memory", "flaky_rate:20")
	until := sv.now.Add(-time.Hour)
	for _, e := range []model.QuarantineEntry{
		{Repo: "o/r", Suite: "tests/known.spec.ts", Name: "shop › known", Actor: "alice", At: sv.now},
		{Repo: "o/r", Suite: "tests/over.spec.ts", Name: "shop › over", Actor: "alice", At: sv.now, Until: &until},
	} {
		if _, err := sv.st.(model.QuarantineStore).PutQuarantine(context.Background(), e); err != nil {
			t.Fatal(err)
		}
	}
	for id := int64(1); id <= 60; id++ {
		known, over := model.E2EFlaky, model.E2EPassed
		if id > 40 {
			over = model.E2EFlaky
		}
		sv.finish(runOf(id), map[string]model.E2EOutcome{"known": known, "over": over})
	}
	sv.n.Close()
	got, all := sv.inbox.messages()
	if !slices.Equal(got, []int64{51}) {
		t.Fatalf("told after runs %v", got)
	}
	if r := all[0].FlakyRate; r.Runs != 50 || r.FlakyRuns != 11 || r.Total != 1 || !strings.HasSuffix(r.Tests[0].Title, "over") {
		t.Errorf("rate = %+v", r)
	}
}

func TestARunThatIsReadLateRaisesNothing(t *testing.T) {
	t.Parallel()
	for late, want := range map[time.Duration]int{6 * time.Hour: 1, 6*time.Hour + time.Second: 0} {
		sv := newServer(t, "file:"+t.TempDir(), notify.EventBrokenTest)
		sv.setNow(endOf(runOf(3)).Add(late))
		for id := int64(1); id <= 3; id++ {
			sv.finish(runOf(id), map[string]model.E2EOutcome{"pay": sequence[id-1]})
		}
		sv.n.Close()
		if got, _ := sv.inbox.messages(); len(got) != want {
			t.Errorf("read %s after its end: told after runs %v", late, got)
		}
	}
}

func TestTheFlakyRateIsToldWhenItGoesAboveTheNumber(t *testing.T) {
	t.Parallel()
	sv := newServer(t, "file:"+t.TempDir(), "flaky_rate:20")
	flakyAt := func(id int64) bool { return id > 30 && id <= 45 || id > 120 && id%2 == 0 }
	for id := int64(1); id <= 150; id++ {
		o := model.E2EPassed
		if flakyAt(id) {
			o = model.E2EFlaky
		}
		sv.finish(runOf(id), map[string]model.E2EOutcome{"pay": o, "search": model.E2EPassed})
		if id%40 == 0 {
			sv.restart()
		}
	}
	sv.n.Close()
	got, all := sv.inbox.messages()
	if !slices.Equal(got, []int64{38, 142}) {
		t.Fatalf("told after runs %v", got)
	}
	r := all[0].FlakyRate
	if r.Runs != 38 || r.FlakyRuns != 8 || r.Percent != 21.1 || r.Above != 20 || r.Total != 1 || r.Tests[0].FlakyRuns != 8 || !strings.HasSuffix(r.Tests[0].Title, "pay") {
		t.Errorf("rate = %+v", r)
	}
}
