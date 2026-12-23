package server

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/report"
	"github.com/versatile-sh/mitoshi/internal/tuning"
)

const againRepo = "?repo=" + githubtest.AgainRepo

func serveAgain(t *testing.T) *localServer {
	t.Helper()
	return serveFor(t, githubtest.AgainEnded(t, time.Now().Add(-2*time.Hour)).URL, t.TempDir(), "--repo", githubtest.AgainRepo)
}

func readWhole[T any](t *testing.T, s *localServer, path string, missing func(T) int) (got T) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var now T
		code, body := s.get(t, path, "")
		if err := json.Unmarshal([]byte(body), &now); code != http.StatusOK || err != nil {
			t.Fatalf("%s = %d %v %.300s", path, code, err, body)
		}
		if missing(now) == 0 {
			return now
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s is still being read: %.300s", path, body)
		}
	}
}

func readAttempt(t *testing.T, s *localServer, attempt int) model.RunView {
	t.Helper()
	path := fmt.Sprintf("/api/run%s&id=%d&attempt=%d", againRepo, githubtest.AgainID, attempt)
	return readWhole(t, s, path, func(v model.RunView) int { return 26 - len(v.Jobs) })
}

func totalRow(t *testing.T, s *localServer, path string) func(column string) float64 {
	t.Helper()
	code, body := s.get(t, path, "")
	rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if code != http.StatusOK || err != nil || len(rows) < 2 || rows[1][0] != "total" {
		t.Fatalf("%s = %d %v %.300s", path, code, err, body)
	}
	return func(column string) float64 {
		for i, name := range rows[0] {
			if name == column {
				v, err := strconv.ParseFloat(rows[1][i], 64)
				if err != nil {
					t.Errorf("%s: %s = %q", path, column, rows[1][i])
				}
				return v
			}
		}
		t.Errorf("%s has no column %s", path, column)
		return 0
	}
}

func micros(usd float64) float64 { return math.Round(usd * cost.MicrosPerUnit) }

func TestEveryPageCountsAJobAsOftenAsItRan(t *testing.T) {
	t.Parallel()
	s := serveAgain(t)
	type figures map[string]float64
	both := figures{}
	for attempt := 1; attempt <= 2; attempt++ {
		v := readAttempt(t, s, attempt)
		both["jobs"] += float64(len(v.Ran()))
		both["seconds"] += v.Analysis.Totals.RunnerS
		both["minutes"] += float64(v.Analysis.Totals.BilledMin["linux"])
	}
	rows := readWhole(t, s, "/api/runs"+againRepo, func(rows []model.RunSummary) int {
		if len(rows) == 1 && rows[0].CostUSD != nil {
			return 0
		}
		return 1
	})
	home := readWhole(t, s, "/api/overview", func(o model.Overview) int {
		if o.Summary.CostUSD == nil {
			return 1
		}
		return o.Pending
	})
	spent := readWhole(t, s, "/api/cost"+againRepo, func(r cost.Response) int { return r.Coverage.Pending + 1 - r.Coverage.RunsAnalysed })
	window := readWhole(t, s, "/api/cost/window"+againRepo, func(w cost.Window) int { return w.Coverage.Pending + w.Reads.Pending + 1 - w.Coverage.RunsAnalysed })
	stats := readWhole(t, s, "/api/stats"+againRepo, func(r model.StatsReport) int { return r.Coverage.Pending + 1 - r.Coverage.RunsAnalysed })
	waits := readWhole(t, s, "/api/queue"+againRepo, func(r model.QueueReport) int {
		return r.Coverage.Pending + r.Reads.Pending + 1 - r.Coverage.RunsAnalysed
	})
	change := readWhole(t, s, "/api/tuning"+againRepo, func(r tuning.Report) int { return r.Coverage.Pending + r.Reads.Pending + 1 - r.Coverage.RunsAnalysed })
	sizes := readWhole(t, s, "/api/tuning/runners"+againRepo, func(r tuning.RunnerReport) int {
		return r.Coverage.Pending + r.Reads.Pending + 1 - r.Coverage.RunsAnalysed
	})
	spentCSV, windowCSV := totalRow(t, s, "/api/cost"+againRepo+"&format=csv"), totalRow(t, s, "/api/cost/window"+againRepo+"&format=csv")

	jobs, runners, queued, machines := figures{}, figures{}, figures{}, figures{}
	for _, j := range stats.Jobs {
		jobs["jobs"] += float64(j.Runs)
		jobs["minutes"] += float64(j.BilledMin)
	}
	for _, r := range stats.Runners {
		runners["jobs"] += float64(r.Jobs)
		runners["seconds"] += r.RunnerS
		runners["minutes"] += float64(r.BilledMin)
		runners["micros"] += micros(*r.CostUSD)
	}
	for _, l := range waits.Labels {
		queued["jobs"] += float64(l.Jobs)
	}
	for _, m := range sizes.Jobs {
		machines["seconds"] += m.RunnerS
	}
	want := figures{"jobs": 28, "seconds": 887, "minutes": 30, "micros": 180_000}
	for page, told := range map[string]figures{
		"the pages of both attempts": both,
		"the row of the run":         {"micros": micros(*rows[0].CostUSD)},
		"Home":                       {"micros": micros(*home.Summary.CostUSD)},
		"Cost":                       {"jobs": float64(spent.Totals.Jobs), "minutes": float64(spent.Totals.BillableMinutes), "micros": float64(spent.Totals.CostMicros)},
		"Cost as CSV":                {"jobs": spentCSV("jobs"), "minutes": spentCSV("billable_minutes"), "micros": micros(spentCSV("cost_usd"))},
		"Cost by day":                {"minutes": float64(window.Minutes), "micros": float64(window.TotalMicros)},
		"Cost by day as CSV":         {"minutes": windowCSV("billed_minutes"), "micros": micros(windowCSV("cost_usd"))},
		"the jobs in numbers":        jobs,
		"the runners in numbers":     runners,
		"Queue":                      queued,
		"What to change":             {"jobs": float64(change.Map.Jobs), "seconds": change.Map.RunnerS, "micros": float64(change.Map.CostMicros)},
		"Runners":                    machines,
	} {
		for what, got := range told {
			if got != want[what] {
				t.Errorf("%s: %v %s, want %v", page, got, what, want[what])
			}
		}
	}
	if again := window.Lost.Reruns; again.Runs != 1 || again.Jobs != 2 || again.Micros != 12_000 {
		t.Errorf("Cost says of the jobs that ran again: %+v", again)
	}
	for _, l := range change.Losses {
		if l.Kind == tuning.LossRetries && (l.Jobs != 2 || l.RunnerS != 41 || l.CostMicros != 12_000) {
			t.Errorf("What to change says of the jobs that ran again: %+v", l)
		}
	}
}

func TestTheSecondAttemptSpeaksOfTheJobsThatRanInIt(t *testing.T) {
	t.Parallel()
	s := serveAgain(t)
	v := readAttempt(t, s, 2)
	sum := v.Analysis.Totals
	if len(v.Ran()) != 2 || v.ElapsedS != 72 || sum.WallS != 72 || sum.RunnerS != 41 || sum.BilledMin["linux"] != 2 || len(sum.CriticalPath) != 2 {
		t.Errorf("%d jobs ran in %v s, %+v; want 2 jobs in 72 s, 41 s of machines, 2 minutes", len(v.Ran()), v.ElapsedS, sum)
	}
	if sum.CostUSD == nil || *sum.CostUSD != 0.01 || sum.EarlierUSD == nil || *sum.EarlierUSD != 0.168 {
		t.Errorf("the attempt costs %v after %v", sum.CostUSD, sum.EarlierUSD)
	}
	if text := report.Markdown(v); !strings.Contains(text, "machine time 41s · cost $0.01") {
		t.Errorf("the comment says %.200s", text)
	}
	plan := readWhole(t, s, fmt.Sprintf("/api/run/graph%s&id=%d&attempt=2", againRepo, githubtest.AgainID), func(g model.Graph) int { return 26 - len(g.Nodes) })
	kept := 0
	for _, n := range plan.Nodes {
		if n.Kept {
			kept++
		}
	}
	if kept != 24 {
		t.Errorf("the graph marks %d jobs as those of an earlier attempt, want 24", kept)
	}
}
