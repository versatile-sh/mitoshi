package tui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/detect"
	"github.com/versatile-sh/versatile-actions/internal/model"
	"github.com/versatile-sh/versatile-actions/internal/view"
)

var fixedNow = time.Date(2026, 12, 18, 16, 0, 0, 0, time.UTC)

func fixtureView(t *testing.T) model.RunView {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "model", "testdata", "vtc-675-attempt1.run.json"))
	if err != nil {
		t.Fatal(err)
	}
	var run model.Run
	if err := json.Unmarshal(raw, &run); err != nil {
		t.Fatal(err)
	}
	now := run.UpdatedAt
	if run.CompletedAt != nil {
		now = *run.CompletedAt
	}
	in := model.Input{Run: run, Now: now, Config: detect.DefaultConfig()}
	a := detect.Analyze(in, detect.All())
	return view.Build(in, a.Findings)
}

func fixtureSummaries() []model.RunSummary {
	mk := func(id int64, wf, title, branch string, st model.Status, c model.Conclusion, ageMin int, dur float64, done, total, findings int, sev string, tr *model.Trend) model.RunSummary {
		return model.RunSummary{
			RunRef:   model.RunRef{Provider: "github", Repo: "versatile-sh/vtc", ID: id, Attempt: 1},
			Workflow: wf, Title: title, Branch: branch, Status: st, Conclusion: c,
			CreatedAt: fixedNow.Add(-time.Duration(ageMin) * time.Minute), DurationS: dur,
			JobsDone: done, JobsTotal: total, Findings: findings, TopSeverity: sev, Trend: tr,
		}
	}
	return []model.RunSummary{
		mk(1, "ci", "fix: Playwright and Jest false passes", "fix/674-playwright", model.StatusInProgress, "", 3, 181, 18, 28, 2, "high", nil),
		mk(2, "ci", "feat: batch scheduler", "main", model.StatusCompleted, model.ConclusionFailure, 40, 2511, 28, 28, 4, "critical", &model.Trend{Verdict: model.TrendWorse, DeltaPct: 22}),
		mk(3, "release", "chore: bump deps", "dependabot/go", model.StatusCompleted, model.ConclusionSuccess, 130, 640, 6, 6, 0, "", &model.Trend{Verdict: model.TrendBetter, DeltaPct: -14}),
		mk(4, "ci", "docs: readme", "docs/readme", model.StatusCompleted, model.ConclusionCancelled, 400, 12, 1, 8, 0, "", nil),
		mk(5, "lint", "style: gofmt", "style/gofmt", model.StatusQueued, "", 1, 0, 0, 2, 0, "", nil),
	}
}

func listState() state {
	s := newState(theme{}, []string{"versatile-sh/vtc"})
	s.now = fixedNow
	s.setRuns("versatile-sh/vtc", fixtureSummaries())
	return s
}

func runState(t *testing.T) state {
	t.Helper()
	s := listState()
	v := fixtureView(t)
	s.openRun(v.Run.RunRef)
	s.setView(v)
	return s
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	want, err := os.ReadFile(path)
	if err != nil {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s; commit it", path)
		return
	}
	if strings.TrimRight(string(want), "\n") != got {
		t.Errorf("%s differs from the render:\n--- want\n%s\n--- got\n%s", path, want, got)
	}
}

func checkBox(t *testing.T, out string, w, h int) {
	t.Helper()
	lines := strings.Split(out, "\n")
	if len(lines) != h {
		t.Errorf("lines = %d, want %d", len(lines), h)
	}
	for i, l := range lines {
		if cols(l) > w {
			t.Errorf("line %d is %d columns, limit %d: %q", i, cols(l), w, l)
		}
	}
}

type fakeHub struct {
	mu     sync.Mutex
	runs   map[string][]model.RunSummary
	view   model.RunView
	subs   []int64
	closed []int64
}

func (f *fakeHub) Runs(repo string) []model.RunSummary {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.runs[repo]
}

func (f *fakeHub) View(_ context.Context, _ string, _ int64, _ int) (model.RunView, error) {
	return f.view, nil
}

func (f *fakeHub) Subscribe(_ string, id int64) (<-chan model.Event, func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.subs = append(f.subs, id)
	ch := make(chan model.Event)
	return ch, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.closed = append(f.closed, id)
	}
}
