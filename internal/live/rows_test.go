package live

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type heldSource struct {
	*fakeSource
	held     bool
	gone     bool
	attempts []model.Run
	lacks    int
}

func (s *heldSource) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	again := attempt > 0 && attempt <= len(s.attempts)
	if github.HeldOnly(ctx) && ahead.Is(ctx) {
		if !s.held || attempt == s.lacks {
			ahead.Miss(ctx)
			return model.Run{}, ahead.ErrNotHeld
		}
		if again {
			return s.attempts[attempt-1], nil
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.runs[id], nil
	}
	if again {
		s.getN.Add(1)
		return s.attempts[attempt-1], nil
	}
	if s.gone {
		s.getN.Add(1)
		return model.Run{}, errors.New("not found")
	}
	return s.fakeSource.GetRun(ctx, repo, id, attempt)
}

func ranFor(id int64, minutes ...int) model.Run {
	run := completed(id)
	run.CreatedAt = time.Now().Add(-time.Duration(id) * time.Hour).UTC().Truncate(time.Second)
	for i, m := range minutes {
		from := run.CreatedAt.Add(time.Minute)
		to := from.Add(time.Duration(m) * time.Minute)
		labels := []string{"ubuntu-latest"}
		if i%2 == 1 {
			labels = []string{"macos-15"}
		}
		run.Jobs = append(run.Jobs, model.Job{ID: int64(i + 1), Name: "j", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, Labels: labels, StartedAt: &from, CompletedAt: &to})
	}
	return run
}

func startedAgain() []model.Run {
	first := ranFor(1, 3, 4)
	second := first
	began := first.CreatedAt.Add(30 * time.Minute)
	from, to := began.Add(time.Minute), began.Add(6*time.Minute)
	second.Attempt, second.StartedAt, second.CompletedAt, second.Jobs = 2, &began, &to, slices.Clone(first.Jobs)
	second.Jobs[1].ID, second.Jobs[1].StartedAt, second.Jobs[1].CompletedAt = 12, &from, &to
	second.MarkJobs()
	return []model.Run{first, second}
}

func asListed(run model.Run) model.Run {
	run.Jobs = nil
	return run
}

type rowsTest struct {
	src   *heldSource
	cache *memCache
	opt   Options
}

func newRowsTest(runs ...model.Run) *rowsTest {
	x := &rowsTest{src: &heldSource{fakeSource: newFakeSource()}, cache: &memCache{}}
	var list []model.Run
	for _, run := range runs {
		x.src.setRun(run)
		list = append(list, asListed(run))
	}
	x.src.setList(list...)
	x.opt = Options{Repos: []string{repo}, Source: x.src, Engine: flagging(2), Cache: x.cache, OnDemand: func(string) bool { return true }}
	return x
}

func (x *rowsTest) serve(t *testing.T, prices map[string]float64) *Poller {
	t.Helper()
	x.opt.Engine = flagging(2)
	x.opt.Engine.AllAttempts = true
	x.opt.Engine.SetPrices(cost.New(prices))
	p := New(x.opt)
	startPoller(t, p)
	return p
}

func (x *rowsTest) read(t *testing.T, p *Poller) {
	t.Helper()
	if _, ok := p.Refresh(t.Context(), repo); !ok {
		t.Fatal("nothing was read")
	}
	synctest.Wait()
}

func (x *rowsTest) kept(t *testing.T, change func(row map[string]any)) {
	t.Helper()
	e, ok, _ := x.cache.GetCache(t.Context(), kindRuns, repo)
	var rows []map[string]any
	if !ok || json.Unmarshal(e.Body, &rows) != nil || len(rows) == 0 {
		t.Fatalf("no kept rows: %s", e.Body)
	}
	for _, row := range rows {
		change(row)
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	e.Body = raw
	_ = x.cache.PutCache(t.Context(), kindRuns, repo, e)
}

func forget(row map[string]any) {
	delete(row, "billed")
	delete(row, "top_severity")
	row["cost_usd"], row["findings"] = nil, 0
}

func sameRows(t *testing.T, when string, got, want []model.RunSummary) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d rows, want %d", when, len(got), len(want))
	}
	for i := range want {
		g, w := reflect.ValueOf(got[i]), reflect.ValueOf(want[i])
		for f := range g.NumField() {
			if !reflect.DeepEqual(g.Field(f).Interface(), w.Field(f).Interface()) {
				a, _ := json.Marshal(g.Field(f).Interface())
				b, _ := json.Marshal(w.Field(f).Interface())
				t.Errorf("%s: %s of run %d is %s, want %s", when, g.Type().Field(f).Name, want[i].ID, a, b)
			}
		}
	}
}

func pricesOf(rows []model.RunSummary) (out []float64) {
	for _, row := range rows {
		if row.CostUSD == nil {
			out = append(out, -1)
			continue
		}
		out = append(out, *row.CostUSD)
	}
	return out
}

func TestRowsAreTheSameAfterARestart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		x := newRowsTest(ranFor(1, 3, 4), ranFor(2, 10))
		p := x.serve(t, nil)
		x.read(t, p)
		if _, err := p.View(t.Context(), repo, 1, 1); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		before := p.Runs(repo)
		if got := pricesOf(before); !slices.Equal(got, []float64{0.266, 0.06}) || before[0].Findings != 2 || before[0].TopSeverity != model.SeverityLow {
			t.Fatalf("prices %v, %d findings, the worst %q", got, before[0].Findings, before[0].TopSeverity)
		}
		reads := x.src.getN.Load()
		for range 2 {
			again := x.serve(t, nil)
			sameRows(t, "at the start", again.Runs(repo), before)
			x.read(t, again)
			sameRows(t, "after the next list", again.Runs(repo), before)
		}
		if n := x.src.getN.Load(); n != reads {
			t.Errorf("GitHub was asked for %d runs again", n-reads)
		}
	})
}

func TestRowsArePricedAnewWithoutARequestWhenThePricesChange(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		x := newRowsTest(ranFor(1, 3, 4), ranFor(2, 10))
		p := x.serve(t, nil)
		x.read(t, p)
		ch, stop := p.Subscribe(repo, 0)
		defer stop()
		reads := x.src.getN.Load()
		eng := x.opt.Engine
		eng.SetPrices(cost.New(map[string]float64{"ubuntu-latest": 0.1, "macos-15": 1}))
		eng.Reconfigure(eng.Detectors, eng.Config)
		synctest.Wait()
		if got := pricesOf(p.Runs(repo)); !slices.Equal(got, []float64{4.3, 1}) {
			t.Errorf("after the change: %v", got)
		}
		told := false
		for len(ch) > 0 {
			rows, ok := (<-ch).Data.([]model.RunSummary)
			told = told || ok && slices.Equal(pricesOf(rows), []float64{4.3, 1})
		}
		if !told {
			t.Error("whoever has the list open does not hear of it")
		}
		if got := pricesOf(x.serve(t, map[string]float64{"ubuntu-latest": 0.2}).Runs(repo)); !slices.Equal(got, []float64{0.848, 2}) {
			t.Errorf("after a start with other prices: %v", got)
		}
		if n := x.src.getN.Load(); n != reads {
			t.Errorf("GitHub was asked for %d runs again", n-reads)
		}
	})
}

func TestARowThatLostItsPriceGetsItBackFromWhatIsHeld(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		x := newRowsTest(ranFor(1, 3, 4), ranFor(2, 10))
		p := x.serve(t, nil)
		x.read(t, p)
		if _, err := p.View(t.Context(), repo, 1, 1); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		before, reads := p.Runs(repo), x.src.getN.Load()
		x.kept(t, forget)
		x.src.held = true
		again := x.serve(t, nil)
		synctest.Wait()
		sameRows(t, "without a list or a request", again.Runs(repo), before)
		sameRows(t, "after one more start", x.serve(t, nil).Runs(repo), before)
		if n := x.src.getN.Load(); n != reads {
			t.Errorf("GitHub was asked for %d runs again", n-reads)
		}
	})
}

func TestARowIsCountedOnceMoreWhenNothingOfItsJobsIsHeld(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		x := newRowsTest(ranFor(1, 3, 4), ranFor(2, 10))
		p := x.serve(t, nil)
		x.read(t, p)
		before, reads := p.Runs(repo), x.src.getN.Load()
		x.kept(t, forget)
		again := x.serve(t, nil)
		synctest.Wait()
		if got := pricesOf(again.Runs(repo)); !slices.Equal(got, []float64{-1, -1}) || x.src.getN.Load() != reads {
			t.Fatalf("before anybody asks: %v, %d requests", got, x.src.getN.Load()-reads)
		}
		for range 3 {
			x.read(t, again)
			time.Sleep(time.Minute)
		}
		sameRows(t, "after the next lists", again.Runs(repo), before)
		if n := x.src.getN.Load() - reads; n != 2 {
			t.Errorf("%d requests for two runs", n)
		}
	})
}

func TestARowKeepsItsJobsWhenTheyCannotBeCountedAgain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		x := newRowsTest(ranFor(1, 3, 4))
		p := x.serve(t, nil)
		x.read(t, p)
		reads := x.src.getN.Load()
		x.kept(t, func(row map[string]any) { delete(row, "billed") })
		x.src.gone = true
		again := x.serve(t, nil)
		for range 3 {
			x.read(t, again)
			time.Sleep(time.Minute)
		}
		row := again.Runs(repo)[0]
		if got := pricesOf([]model.RunSummary{row}); !slices.Equal(got, []float64{0.266}) || row.JobsDone != 2 || row.JobsTotal != 2 {
			t.Errorf("price %v, %d of %d jobs", got, row.JobsDone, row.JobsTotal)
		}
		if n := x.src.getN.Load() - reads; n != 1 {
			t.Errorf("%d requests for what GitHub does not have", n)
		}
	})
}

func TestAnEndedRunIsNeverPricedByTheJobsOfBefore(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ended := ranFor(1, 3, 30)
		going := ended
		going.Status, going.Conclusion = model.StatusInProgress, ""
		going.Jobs = slices.Clone(ended.Jobs)
		going.Jobs[1].Status, going.Jobs[1].Conclusion, going.Jobs[1].CompletedAt = model.StatusInProgress, "", nil
		x := newRowsTest(going)
		p := x.serve(t, nil)
		x.read(t, p)
		if row := p.Runs(repo)[0]; row.JobsDone != 1 || row.JobsTotal != 2 || row.CostUSD == nil {
			t.Fatalf("while it goes on: %+v", row)
		}
		x.src.setList(asListed(ended))
		x.src.setRun(ended)
		x.src.gone = true
		again := x.serve(t, nil)
		if row := again.Runs(repo)[0]; row.Status != model.StatusInProgress || row.CostUSD == nil || row.JobsTotal != 2 {
			t.Fatalf("at the start: %+v", row)
		}
		x.read(t, again)
		if row := again.Runs(repo)[0]; row.Status != model.StatusCompleted || row.CostUSD != nil {
			t.Errorf("the ended run says %v dollars and %d of %d jobs", pricesOf([]model.RunSummary{row}), row.JobsDone, row.JobsTotal)
		}
		x.src.gone = false
		time.Sleep(failedRecount + time.Minute)
		x.read(t, again)
		if got := pricesOf(again.Runs(repo)); !slices.Equal(got, []float64{1.878}) {
			t.Errorf("once its jobs were read: %v", got)
		}
	})
}

func TestARunThatWasStartedAgainKeepsWhatAllItsAttemptsCost(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		attempts := startedAgain()
		x := newRowsTest(attempts[1])
		x.src.attempts = attempts
		p := x.serve(t, nil)
		x.read(t, p)
		before, reads := p.Runs(repo), x.src.getN.Load()
		if got := pricesOf(before); !slices.Equal(got, []float64{0.576}) || before[0].JobsTotal != 1 || reads != 2 {
			t.Fatalf("price %v of %d jobs after %d requests", got, before[0].JobsTotal, reads)
		}
		again := x.serve(t, nil)
		sameRows(t, "at the start", again.Runs(repo), before)
		x.read(t, again)
		sameRows(t, "after the next list", again.Runs(repo), before)
		if got := pricesOf(x.serve(t, map[string]float64{"ubuntu-latest": 0.2, "macos-15": 1}).Runs(repo)); !slices.Equal(got, []float64{9.6}) {
			t.Errorf("with other prices: %v", got)
		}
		told := x.serve(t, nil)
		r := told.repo(repo)
		r.mu.Lock()
		rows := told.applyLocked(r, attempts[1])
		r.mu.Unlock()
		sameRows(t, "after an event that knows only its own attempt", rows, before)

		written := func(row map[string]any) {
			forget(row)
			delete(row, "billed_before")
			row["jobs_total"], row["jobs_done"] = 2, 2
		}
		x.kept(t, written)
		x.src.held = true
		updated := x.serve(t, nil)
		synctest.Wait()
		sameRows(t, "of a row that counted the jobs of both attempts", updated.Runs(repo), before)
		if n := x.src.getN.Load(); n != reads {
			t.Errorf("GitHub was asked for %d attempts again", n-reads)
		}

		x.kept(t, written)
		x.src.lacks = 1
		partly := x.serve(t, nil)
		synctest.Wait()
		if got := pricesOf(partly.Runs(repo)); !slices.Equal(got, []float64{-1}) {
			t.Errorf("without its first attempt it says %v", got)
		}
		x.read(t, partly)
		sameRows(t, "once the first attempt was read", partly.Runs(repo), before)
		if n := x.src.getN.Load() - reads; n != 2 {
			t.Errorf("%d requests for two attempts", n)
		}
	})
}

func TestAWebhookLeavesARowItsPriceAndFindings(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		x := newRowsTest(ranFor(1, 3, 4))
		p := x.serve(t, nil)
		x.read(t, p)
		if _, err := p.View(t.Context(), repo, 1, 1); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		before := p.Runs(repo)
		again := x.serve(t, nil)
		r := again.repo(repo)
		r.mu.Lock()
		rows := again.applyLocked(r, asListed(ranFor(1)))
		r.mu.Unlock()
		sameRows(t, "after an event without the jobs", rows, before)
	})
}

var _ rowPricer = (*engine.Engine)(nil)
