package server

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type timedBrowser struct{ *fakeBrowser }

func (timedBrowser) E2EReport(_ context.Context, run model.Run, _ []string) (model.E2ERecord, error) {
	r := model.E2ERunRecord{Run: model.E2ERun{
		Framework: "playwright", Source: model.E2ESourcePlaywrightBlob, Unavailable: []string{}, Specs: []model.E2ESpec{}, Tests: []model.E2ETest{},
		Shards: &model.E2EShards{Total: 2, Reported: []int{1, 2}, Missing: []int{}},
	}}
	for i, took := range []int64{100_000, 80_000, 60_000} {
		slot, shard, titles := 0, 1+i/2, []string{"Pay", fmt.Sprint(i)}
		at := diagNow.Add(-time.Hour).Add(time.Minute + time.Duration(i%2)*100*time.Second)
		test := model.E2ETest{Spec: fmt.Sprintf("e2e/%d.spec.ts", i), Project: "chromium", TitlePath: titles, Outcome: model.E2EPassed, DurationMS: &took}
		test.ID = e2ereport.TestID("playwright", "chromium", test.Spec, titles)
		r.Run.Tests = append(r.Run.Tests, test)
		r.Tests = append(r.Tests, model.E2ETestRecord{Test: test, Attempts: []model.E2EAttempt{{
			Status: "passed", StartedAt: &at, DurationMS: &took, Parallel: &slot, Shard: shard, Machine: fmt.Sprintf("blob-%d", shard), Errors: []model.E2EError{}, Steps: []model.E2EStep{}, Media: []model.E2EMedia{},
		}}})
	}
	return model.E2ERecord{Ref: run.RunRef, Workflow: run.Workflow, SHA: run.SHA, At: run.CreatedAt, Coverage: []model.CoverageNote{}, Runs: []model.E2ERunRecord{r}}, nil
}

func TestTheTimelineSaysWhatMoreMachinesWouldChange(t *testing.T) {
	t.Parallel()
	timeline := func(status model.Status, stored bool) model.E2ETimeline {
		hub := newFakeHub()
		hub.view = diagView("o/r")
		hub.view.Run.Status = status
		for i, took := range []time.Duration{250 * time.Second, 130 * time.Second} {
			from := diagNow.Add(-time.Hour)
			to := from.Add(took)
			hub.view.Run.Jobs = append(hub.view.Run.Jobs, model.Job{ID: int64(20 + i), Name: fmt.Sprintf("browser (%d/2)", i+1), StartedAt: &from, CompletedAt: &to})
		}
		srv := newTestServer(t, hub, nil, Options{})
		srv.deps.Source, srv.deps.Branches = timedBrowser{newBrowserFake(t)}, &model.BranchBook{}
		if stored {
			_, use := withMemory(t)
			use(srv)
		}
		srv.resyncAPI()
		return browserJSON[model.E2ETimeline](t, srv.Handler(), "/api/run/e2e/timeline?repo=o/r&id=1")
	}
	for _, stored := range []bool{false, true} {
		got := timeline(model.StatusCompleted, stored).Machines
		if len(got) != 1 || got[0].Forecast == nil {
			t.Fatalf("stored %t: machines = %+v", stored, got)
		}
		if f := got[0].Forecast; f.Machines != 2 || f.DurationMS != 250_000 || f.Best != 3 || f.Choices[2].DurationMS != 170_000 || f.Limit.Spec != "e2e/0.spec.ts" {
			t.Errorf("stored %t: forecast = %+v", stored, f)
		}
	}
	if got := timeline(model.StatusInProgress, false).Machines; got == nil || len(got) != 0 {
		t.Errorf("a run that is still going has no forecast: %+v", got)
	}
}
