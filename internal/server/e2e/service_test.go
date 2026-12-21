package e2e

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/store"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

type source struct {
	model.Source
	sources.DiagSource
	calls atomic.Int32
	hold  chan struct{}
	rec   func(run model.Run) (model.E2ERecord, error)
}

func (s *source) E2EReport(_ context.Context, run model.Run, _ []string) (model.E2ERecord, error) {
	s.calls.Add(1)
	if s.hold != nil {
		<-s.hold
	}
	return s.rec(run)
}

func (s *source) OpenArtifact(context.Context, string, int64, int64) (model.ArtifactFile, error) {
	return nil, errors.ErrUnsupported
}

func oneTest(notes ...model.CoverageNote) func(model.Run) (model.E2ERecord, error) {
	return func(run model.Run) (model.E2ERecord, error) {
		t := model.E2ETest{ID: "a", Outcome: model.E2EPassed}
		return model.E2ERecord{Ref: run.RunRef, At: run.CreatedAt, Coverage: notes, Runs: []model.E2ERunRecord{{
			Run: model.E2ERun{Framework: "playwright", Tests: []model.E2ETest{t}}, Tests: []model.E2ETestRecord{{Test: t}},
		}}}, nil
	}
}

func setup(t *testing.T, src *source, now func() time.Time) (*Service, model.E2EStore) {
	t.Helper()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	s := New(Config{Source: src, Store: st, Branches: &model.BranchBook{}, Globs: func() []string { return nil }, MediaDir: t.TempDir(), Now: now})
	t.Cleanup(s.Close)
	return s, st.(model.E2EStore)
}

func run(status model.Status, at time.Time) model.Run {
	return model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 5, Attempt: 1}, Branch: "main", Status: status, CreatedAt: at, Jobs: []model.Job{{ID: 1}}}
}

func TestCompletedRunsAreReadInTheBackground(t *testing.T) {
	t.Parallel()
	src := &source{rec: oneTest()}
	s, st := setup(t, src, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Work(ctx)
	seen := false
	s.Completed(func(model.RunView) { seen = true })(model.RunView{Run: run(model.StatusCompleted, time.Now())})
	for range 500 {
		if runs, _, _ := st.E2ERuns(ctx, "o/r", model.E2EWindow{}); len(runs) == 1 {
			if !seen || runs[0].RefClass != model.RefDefault {
				t.Errorf("base called %v, run %+v", seen, runs[0])
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the completed run was never stored")
}

func TestAnOpenRunIsNeverStoredAndIsReadAgain(t *testing.T) {
	t.Parallel()
	now := time.Now()
	src := &source{rec: oneTest()}
	s, st := setup(t, src, func() time.Time { return now })
	for range 3 {
		if _, err := s.Report(context.Background(), run(model.StatusInProgress, now)); err != nil {
			t.Fatal(err)
		}
		now = now.Add(liveTTL / 2)
	}
	if runs, _, _ := st.E2ERuns(context.Background(), "o/r", model.E2EWindow{}); len(runs) != 0 || src.calls.Load() != 2 {
		t.Errorf("%d stored, %d reads", len(runs), src.calls.Load())
	}
}

func TestAPartlyFailedReadIsTriedAgainForADay(t *testing.T) {
	t.Parallel()
	start := time.Now()
	now := start
	src := &source{rec: oneTest(model.CoverageNote{Reason: model.SkipFailed})}
	s, _ := setup(t, src, func() time.Time { return now })
	for _, step := range []struct {
		after time.Duration
		want  int32
	}{{0, 1}, {time.Minute, 1}, {time.Hour, 2}, {48 * time.Hour, 2}} {
		now = start.Add(step.after)
		if _, err := s.Report(context.Background(), run(model.StatusCompleted, start)); err != nil || src.calls.Load() != step.want {
			t.Errorf("after %s: %d reads, want %d, %v", step.after, src.calls.Load(), step.want, err)
		}
	}
}

func TestASlowReadAnswersNotReadyAndIsShared(t *testing.T) {
	t.Parallel()
	src := &source{rec: oneTest(), hold: make(chan struct{})}
	s, _ := setup(t, src, nil)
	r := run(model.StatusCompleted, time.Now())
	for range 3 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
		if _, err := s.Report(ctx, r); !errors.Is(err, ErrReading) {
			t.Errorf("err = %v", err)
		}
		cancel()
	}
	close(src.hold)
	if rep, err := s.Report(context.Background(), r); err != nil || len(rep.Runs) != 1 || src.calls.Load() != 1 {
		t.Errorf("report %+v, %v, %d reads", rep, err, src.calls.Load())
	}
}

func TestAPanickingDecoderIsAnError(t *testing.T) {
	t.Parallel()
	s, _ := setup(t, &source{rec: func(model.Run) (model.E2ERecord, error) { panic("boom") }}, nil)
	if _, err := s.Report(context.Background(), run(model.StatusCompleted, time.Now())); err == nil {
		t.Error("want an error")
	}
}

func TestMediaCacheStaysUnderItsBudget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	c := newMediaCache(dir)
	c.budget = 25
	for _, key := range []string{"a", "b", "a", "c"} {
		if key == "a" && c.items["a"] != nil {
			f := c.held("a")
			_ = f.Close()
			continue
		}
		if err := c.save(key, strings.NewReader("0123456789"), 10); err != nil {
			t.Fatal(err)
		}
	}
	if c.items["b"] != nil || c.items["a"] == nil || c.items["c"] == nil || c.used != 20 {
		t.Errorf("items %v, used %d", c.items, c.used)
	}
	if err := c.save("d", strings.NewReader("0123456789a"), 10); !errors.Is(err, zipfetch.ErrTooLarge) {
		t.Errorf("err = %v", err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*", "*"))
	if len(files) != 2 {
		t.Errorf("files on disk: %v", files)
	}
	c.close()
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left on disk: %v", left)
	}
}
