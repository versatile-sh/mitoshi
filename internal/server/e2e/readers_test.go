package e2e

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

func toolsOf(runs []model.E2ERun) []string {
	out := []string{}
	for _, r := range runs {
		out = append(out, r.Framework+" by "+r.Readers)
	}
	return out
}

func TestAStoredRunIsReadAgainWithTheReadersInForce(t *testing.T) {
	t.Parallel()
	reads := func(tool string, artifacts int, err error, notes ...model.CoverageNote) func(model.Run) (model.E2ERecord, error) {
		return func(run model.Run) (model.E2ERecord, error) {
			rec, _ := oneTest(notes...)(run)
			if rec.Artifacts = artifacts; tool == "" {
				rec.Runs = nil
			} else {
				rec.Runs[0].Run.Framework = tool
			}
			return rec, err
		}
	}
	before, after, none := []string{"playwright by "}, []string{"rows by 2"}, []string{}
	for name, tc := range map[string]struct {
		next          func(model.Run) (model.E2ERecord, error)
		shown, stored []string
	}{
		"what the new readers find replaces it":   {reads("rows", 1, nil), after, after},
		"nothing stays when nothing is found":     {reads("", 1, nil), none, none},
		"it stays when the artifacts are deleted": {reads("", 0, nil), before, before},
		"it stays when an artifact has expired":   {reads("rows", 1, nil, model.CoverageNote{Reason: model.SkipExpired, Artifact: "old"}), before, before},
		"it stays when GitHub does not answer":    {reads("", 0, errors.New("no answer")), before, before},
		"a file nobody could read is shown and not stored": {
			reads("rows", 1, nil, model.CoverageNote{Reason: model.SkipFailed, Artifact: "broken"}), after, before,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			now, by := time.Now(), ""
			src := &source{rec: oneTest()}
			s, st := setup(t, src, func() time.Time { return now })
			s.cfg.Readers = func() string { return by }
			open := func() []string {
				t.Helper()
				rep, err := s.Report(t.Context(), run(model.StatusCompleted, now))
				if err != nil {
					t.Fatal(err)
				}
				return toolsOf(rep.Runs)
			}
			if got := open(); !slices.Equal(got, before) {
				t.Fatalf("at first: %v", got)
			}
			by, src.rec = "2", tc.next
			for range 2 {
				if got := open(); !slices.Equal(got, tc.shown) || src.calls.Load() != 2 {
					t.Errorf("shown %v after %d reads, want %v after 2", got, src.calls.Load(), tc.shown)
				}
			}
			rep, _, err := st.E2ERun(t.Context(), run(model.StatusCompleted, now).RunRef)
			if got := toolsOf(rep.Runs); err != nil || !slices.Equal(got, tc.stored) {
				t.Errorf("stored %v, want %v, %v", got, tc.stored, err)
			}
			by, src.rec = "3", reads("robot", 1, nil)
			if got := open(); !slices.Equal(got, []string{"robot by 3"}) {
				t.Errorf("with the next readers: %v", got)
			}
		})
	}
}

func TestWhatOtherReadersLeftInMemoryIsForgotten(t *testing.T) {
	t.Parallel()
	now, by := time.Now(), ""
	src := &source{rec: func(run model.Run) (model.E2ERecord, error) {
		return model.E2ERecord{Ref: run.RunRef, At: run.CreatedAt, Artifacts: 1}, nil
	}}
	s, st := setup(t, src, func() time.Time { return now })
	s.cfg.Readers = func() string { return by }
	nothing, rows := src.rec, func(run model.Run) (model.E2ERecord, error) {
		rec, _ := oneTest()(run)
		rec.Artifacts = 1
		return rec, nil
	}
	for i, step := range []struct {
		by     string
		rec    func(model.Run) (model.E2ERecord, error)
		stored int
	}{{"", nothing, 0}, {"1", rows, 1}, {"", nothing, 0}, {"1", rows, 1}} {
		by, src.rec = step.by, step.rec
		if _, err := s.Report(t.Context(), run(model.StatusCompleted, now)); err != nil {
			t.Fatal(err)
		}
		if runs, _, err := st.E2ERuns(t.Context(), "o/r", model.E2EWindow{}); err != nil || len(runs) != step.stored {
			t.Errorf("after step %d: %d stored, want %d, %v", i, len(runs), step.stored, err)
		}
	}
}

func TestReadingARunAgainTellsNobody(t *testing.T) {
	t.Parallel()
	sv := newServer(t, "file:"+t.TempDir(), notify.EventBrokenTest)
	for i, o := range []model.E2EOutcome{model.E2EPassed, model.E2EFailed, model.E2EPassed} {
		sv.finish(runOf(int64(i+1)), map[string]model.E2EOutcome{"pay": o})
	}
	sv.s.cfg.Readers = func() string { return "2" }
	sv.rec = func(run model.Run) model.E2ERecord {
		rec := resultsOf(run, map[string]model.E2EOutcome{"pay": model.E2EFailed})
		rec.Artifacts = 1
		return rec
	}
	if _, err := sv.s.load(context.Background(), runOf(3)); err != nil {
		t.Fatal(err)
	}
	rep, _, err := sv.st.(model.E2EStore).E2ERun(t.Context(), runOf(3).RunRef)
	if err != nil || rep.Runs[0].Tests[0].Outcome != model.E2EFailed || rep.Runs[0].Readers != "2" {
		t.Fatalf("not read again: %+v, %v", rep.Runs, err)
	}
	sv.n.Close()
	if told, _ := sv.inbox.messages(); len(told) != 0 {
		t.Errorf("told after runs %v", told)
	}
}
