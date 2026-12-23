package live

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestAListSaysHowFarBackItGoes(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	every := func(gap time.Duration, n int) (runs []model.Run) {
		for i := range n {
			run := mkRun(int64(n-i), model.StatusCompleted, 0)
			run.CreatedAt = now.Add(-time.Duration(i+1) * gap)
			runs = append(runs, run)
		}
		return runs
	}
	since := now.Add(-24 * time.Hour)
	for name, tc := range map[string]struct {
		runs []model.Run
		told []model.Run
		want bool
	}{
		"a full list goes back further":         {runs: every(time.Hour, 30), want: true},
		"a full list ends within the day":       {runs: every(time.Minute, 30)},
		"there are no more runs than these":     {runs: every(time.Minute, 29), want: true},
		"there is no run":                       {want: true},
		"an old run runs again on a full list":  {runs: every(time.Minute, 30), told: every(48*time.Hour, 1)},
		"an old run runs again on a short list": {runs: every(time.Minute, 20), told: every(48*time.Hour, 1), want: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src := newFakeSource()
			src.setList(tc.runs...)
			p := start(t, src, time.Hour, time.Hour)
			if p.Covers(repo, since) && src.listN.Load() == 0 {
				t.Error("a list that nobody read holds every run")
			}
			waitFor(t, func() bool { s, _ := p.Sync(repo); return s.SyncedAt != nil })
			for _, run := range tc.told {
				run.ID = 1000
				p.hookRun(p.repo(repo), run)
			}
			if got := p.Covers(repo, since); got != tc.want {
				t.Errorf("every run of the day is on the list: %v, want %v", got, tc.want)
			}
			if p.Covers("x/y", since) {
				t.Error("a repository nobody follows is covered")
			}
		})
	}
}
