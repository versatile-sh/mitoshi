package uireport

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/store"
	"github.com/versatile-sh/mitoshi/internal/uicover"
)

type hub struct {
	model.Source
	sources.DiagSource
	runs  []model.Run
	files map[int64]string
	names map[int64][]string
	hold  chan struct{}
	bad   map[int64]error
	reads atomic.Int32
}

func (h *hub) UIReport(ctx context.Context, run model.Run, _ []string) (model.UIReport, error) {
	h.reads.Add(1)
	if h.hold != nil {
		select {
		case <-h.hold:
		case <-ctx.Done():
			return model.UIReport{}, ctx.Err()
		}
	}
	if h.files[run.ID] == "panic" {
		panic("a broken reader")
	}
	if err := h.bad[run.ID]; err != nil {
		return model.UIReport{}, err
	}
	b := uicover.NewBuilder()
	if err := b.Read(strings.NewReader(h.files[run.ID])); err != nil {
		return model.UIReport{}, err
	}
	return uicover.Report([]*uicover.Artifact{{Name: "browser", Coverage: b.Part(), Notes: b.Notes}}), nil
}

func (h *hub) RunArtifacts(_ context.Context, _ string, id int64) (list []model.Artifact, more bool, err error) {
	names := []string{"browser"}
	if h.names != nil {
		names = h.names[id]
	}
	for _, n := range names {
		list = append(list, model.Artifact{Name: n})
	}
	return list, false, nil
}

func (h *hub) DefaultBranch(context.Context, string) (string, error) { return "main", nil }

func (h *hub) PullOfRun(context.Context, model.Run) (model.RunPull, bool, error) {
	return model.RunPull{Number: 7, Base: "main"}, true, nil
}

func (h *hub) RunsBefore(_ context.Context, run model.Run, branch string) ([]model.Run, error) {
	return slices.DeleteFunc(slices.Clone(h.runs), func(r model.Run) bool {
		return r.Branch != branch || r.Workflow != run.Workflow || !r.CreatedAt.Before(run.CreatedAt)
	}), nil
}

func (h *hub) RunsOf(_ context.Context, _, sha string) ([]model.Run, error) {
	return slices.DeleteFunc(slices.Clone(h.runs), func(r model.Run) bool { return r.SHA != sha }), nil
}

func (h *hub) ChangedFiles(context.Context, string, int) ([]string, bool, error) {
	return nil, true, nil
}

type tests struct{ failed int }

func (t tests) Report(_ context.Context, run model.Run) (model.E2ERunReport, error) {
	return model.E2ERunReport{RunID: run.ID, Runs: []model.E2ERun{
		{Framework: model.E2EPlaywright, Totals: model.E2ETotals{Failed: t.failed}}, {Framework: "go", Totals: model.E2ETotals{Failed: 5}},
	}}, nil
}

func (tests) Globs() []string { return []string{"*browser*"} }

func screen(view string, controls ...string) string {
	var list []string
	for _, c := range controls {
		name, used := strings.CutSuffix(c, "+")
		list = append(list, fmt.Sprintf(`{"role":"button","name":%q,"used":%v}`, name, used))
	}
	return fmt.Sprintf(`{"format":"mitoshi.interface/1","tool":"playwright","title":["x"],"view":%q,"viewport":[1280,720],"elements":[%s]}`, view, strings.Join(list, ","))
}

var noon = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func runOn(id int64, workflow, branch string, hour int) model.Run {
	at := noon.Add(time.Duration(hour) * time.Hour)
	event := "push"
	if branch != "main" {
		event = "pull_request"
	}
	return model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: id, Attempt: 1}, Number: int(id), Workflow: workflow, Event: event, Branch: branch,
		SHA: fmt.Sprint("sha", id), Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: at, StartedAt: &at,
	}
}

func service(t *testing.T, h *hub, failed int) (*Service, model.UIStore) {
	t.Helper()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	return New(Config{Source: h, Store: st, Tests: tests{failed}}), st.(model.UIStore)
}

func TestARunIsReadOnceStoredAndCompared(t *testing.T) {
	t.Parallel()
	base, topic := runOn(1, "e2e", "main", 1), runOn(2, "e2e", "topic", 2)
	h := &hub{runs: []model.Run{base, topic}, files: map[int64]string{1: screen("/", "Pay+"), 2: screen("/", "Pay", "Apply", "Send+")}}
	s, st := service(t, h, 0)
	for range 3 {
		got, err := s.Coverage(t.Context(), topic, false)
		if err != nil || got.Change == nil || *got.Change != (model.UIChange{New: 2, Untested: 1, Lost: 1}) || got.Base.RunID != 1 {
			t.Fatalf("coverage = %+v, %v", got, err)
		}
	}
	if got, err := s.Coverage(t.Context(), topic, false); err != nil || len(got.Gaps) != 0 {
		t.Errorf("a failed test of a tool that opens no page leaves gaps: %v, %v", got.Gaps, err)
	}
	if n := h.reads.Load(); n != 2 {
		t.Errorf("%d reads of two runs", n)
	}
	kept, _, err := st.UIRuns(t.Context(), "o/r", model.E2EWindow{})
	if err != nil || len(kept) != 2 || kept[0].RefClass != model.RefPR || kept[1].RefClass != model.RefDefault {
		t.Errorf("stored = %+v, %v", kept, err)
	}
	again := New(Config{Source: &hub{runs: h.runs}, Store: s.cfg.Store, Tests: tests{}})
	if got, err := again.Coverage(t.Context(), topic, false); err != nil || got.Change == nil || got.Change.Untested != 1 {
		t.Errorf("another server on the same store answers %+v, %v", got, err)
	}
	view, ok, err := s.View(t.Context(), topic, "/")
	if !ok || err != nil || len(view.Controls) != 3 || *view.Row.New != 2 {
		t.Errorf("view = %+v, %v", view, err)
	}
	if _, ok, err := s.View(t.Context(), topic, "/nowhere"); ok || err != nil {
		t.Errorf("a view nobody opened: %v, %v", ok, err)
	}
}

func TestOnlyARunWithTheSameArtifactIsReadAsABase(t *testing.T) {
	t.Parallel()
	h := &hub{files: map[int64]string{9: screen("/", "Pay"), 1: screen("/", "Pay")}, names: map[int64][]string{1: {"browser"}, 2: {"dist"}, 3: {"dist"}, 9: {"browser"}}}
	h.runs = []model.Run{runOn(3, "e2e", "main", 3), runOn(2, "e2e", "main", 2), runOn(1, "e2e", "main", 1)}
	s, _ := service(t, h, 0)
	got, err := s.Coverage(t.Context(), runOn(9, "e2e", "topic", 5), false)
	if err != nil || got.Base == nil || got.Base.RunID != 1 {
		t.Fatalf("base = %+v %s, %v", got.Base, got.NoBase, err)
	}
	if n := h.reads.Load(); n != 2 {
		t.Errorf("%d reads: a run without the artifact must not be downloaded", n)
	}
	h.names[1] = []string{"dist"}
	s, _ = service(t, h, 0)
	if got, err = s.Coverage(t.Context(), runOn(9, "e2e", "topic", 5), false); err != nil || got.Base != nil || got.NoBase == "" || got.Change != nil {
		t.Errorf("without a base = %+v, %v", got, err)
	}
}

func TestARunThatGoesOnIsNeitherStoredNorKeptForLong(t *testing.T) {
	t.Parallel()
	open := runOn(2, "e2e", "topic", 2)
	open.Status = model.StatusInProgress
	h := &hub{files: map[int64]string{2: screen("/", "Pay")}}
	s, st := service(t, h, 0)
	now := noon
	s.cfg.Now = func() time.Time { return now }
	s.recent = New(Config{Source: h, Now: func() time.Time { return now }}).recent
	for range 2 {
		if got, err := s.Coverage(t.Context(), open, false); err != nil || !slices.Contains(got.Gaps, model.UIGapRunning) {
			t.Fatalf("coverage = %+v, %v", got, err)
		}
	}
	first := h.reads.Load()
	now = now.Add(2 * liveTTL)
	if _, err := s.Coverage(t.Context(), open, false); err != nil || h.reads.Load() <= first {
		t.Errorf("a page that stays open never sees the next files: %d reads, %v", h.reads.Load(), err)
	}
	if kept, _, _ := st.UIRuns(t.Context(), "o/r", model.E2EWindow{}); len(kept) != 0 {
		t.Errorf("stored = %+v", kept)
	}
}

func TestWhatCouldNotBeReadIsNotStored(t *testing.T) {
	t.Parallel()
	whole := screen("/", "Pay")
	h := &hub{files: map[int64]string{1: whole + "\n" + whole[:40], 2: "", 3: "panic", 4: whole}, bad: map[int64]error{4: errors.New("down")}}
	s, st := service(t, h, 2)
	got, err := s.Coverage(t.Context(), runOn(1, "e2e", "main", 1), false)
	if err != nil || !slices.Equal(got.Gaps, []string{model.SkipFailed, model.UIGapFailed}) {
		t.Errorf("gaps = %+v, %v", got.Gaps, err)
	}
	if got, err := s.Coverage(t.Context(), runOn(2, "e2e", "main", 2), false); err != nil || got.Total != nil {
		t.Errorf("a run without files = %+v, %v", got, err)
	}
	for _, id := range []int64{3, 4} {
		if _, err := s.Coverage(t.Context(), runOn(id, "e2e", "main", 3), false); err == nil || errors.Is(err, ErrReading) {
			t.Errorf("run %d: %v", id, err)
		}
	}
	if kept, _, _ := st.UIRuns(t.Context(), "o/r", model.E2EWindow{}); len(kept) != 0 {
		t.Errorf("stored = %+v", kept)
	}
}

func TestASlowReadAnswersNotReadyAndGoesOn(t *testing.T) {
	t.Parallel()
	h := &hub{files: map[int64]string{1: screen("/", "Pay")}, hold: make(chan struct{})}
	s, _ := service(t, h, 0)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := s.Coverage(ctx, runOn(1, "e2e", "main", 1), false); !errors.Is(err, ErrReading) {
		t.Fatalf("err = %v", err)
	}
	close(h.hold)
	if got, err := s.Coverage(t.Context(), runOn(1, "e2e", "main", 1), false); err != nil || got.Total == nil || h.reads.Load() != 1 {
		t.Errorf("coverage = %+v, %v after %d reads", got, err, h.reads.Load())
	}
}

var pulled = model.PRSummary{Repo: "o/r", Number: 7, HeadSHA: "head"}

func hubOfPull() *hub {
	h := &hub{runs: []model.Run{runOn(1, "e2e", "main", 1), runOn(2, "e2e", "topic", 2), runOn(3, "e2e", "topic", 3), runOn(4, "lint", "topic", 3)}}
	for i := range h.runs[1:] {
		h.runs[i+1].SHA = pulled.HeadSHA
	}
	h.files = map[int64]string{1: screen("/", "Pay+"), 2: screen("/", "Old"), 3: screen("/", "Pay+", "Apply")}
	return h
}

func TestAPullRequestShowsWhatEachWorkflowChanged(t *testing.T) {
	t.Parallel()
	s, _ := service(t, hubOfPull(), 0)
	got, err := s.Pull(t.Context(), pulled)
	if err != nil || len(got.Runs) != 1 || got.Runs[0].RunID != 3 || got.Runs[0].Change.Untested != 1 || got.Reading != 0 {
		t.Fatalf("pull = %+v, %v", got, err)
	}
}

func TestAPullRequestCountsTheRunsThatAreStillRead(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := hubOfPull()
		h.hold = make(chan struct{})
		defer close(h.hold)
		s, _ := service(t, h, 0)
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()
		if got, err := s.Pull(ctx, pulled); err != nil || got.Reading != 2 || len(got.Runs) != 0 {
			t.Errorf("pull = %+v, %v", got, err)
		}
	})
}

func TestASourceWithoutSuchFilesAnswersNothing(t *testing.T) {
	t.Parallel()
	type plain struct {
		model.Source
		sources.DiagSource
	}
	s := New(Config{Source: plain{}})
	if got, err := s.Access(t.Context(), runOn(1, "e2e", "main", 1), false); err != nil || got.Total != nil {
		t.Errorf("access = %+v, %v", got, err)
	}
	if runs, more, err := s.Runs(t.Context(), "o/r", model.E2EWindow{}); runs != nil || more || err != nil || s.Stored() {
		t.Errorf("runs = %v, %v, %v", runs, more, err)
	}
	s.Keep(t.Context(), runOn(1, "e2e", "main", 1))
}
