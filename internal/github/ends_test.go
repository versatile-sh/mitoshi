package github

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

func TestAnAnswerWithoutStepsIsToldOfACommitOnlyWhenAJobEndsOrARunBegins(t *testing.T) {
	t.Parallel()
	const (
		shows   = "/api/pr"
		without = "/api/pr/e2e"
		checks  = lookedChecks + "?per_page=100"
		runs    = lookedRuns + "?head_sha=abc1234&per_page=100"
	)
	check := func(id, run int, state, conclusion string) string {
		return fmt.Sprintf(`{"id":%d,"name":"job","status":%q,"conclusion":%q,"details_url":"https://github.com/o/r/actions/runs/%d/job/%d","app":{"slug":"github-actions"}}`, id, state, conclusion, run, id)
	}
	of := func(checks ...string) string { return `{"check_runs":[` + strings.Join(checks, ",") + "]}" }
	run := func(id, attempt int, state, conclusion, updated string) string {
		return fmt.Sprintf(`{"id":%d,"run_attempt":%d,"status":%q,"conclusion":%q,"updated_at":"2026-12-22T10:00:%sZ"}`, id, attempt, state, conclusion, updated)
	}
	ofRuns := func(runs ...string) string { return `{"workflow_runs":[` + strings.Join(runs, ",") + "]}" }
	goes, waits := check(1, 700, "in_progress", ""), check(2, 700, "queued", "")
	jobs, goesOn := of(goes, waits), ofRuns(run(700, 1, "in_progress", "", "01"))
	for name, tc := range map[string]struct {
		list, before, after string
		told                []string
	}{
		"the same checks":           {checks, jobs, jobs, nil},
		"a job starts":              {checks, jobs, of(goes, check(2, 700, "in_progress", "")), []string{shows}},
		"a job ends":                {checks, jobs, of(check(1, 700, "completed", "success"), waits), []string{shows, without}},
		"a run has its first job":   {checks, jobs, of(goes, waits, check(3, 701, "queued", "")), []string{shows, without}},
		"checks nobody can read":    {checks, jobs, `{"check_runs":7}`, []string{shows, without}},
		"the same runs":             {runs, goesOn, goesOn, nil},
		"a run has another time":    {runs, goesOn, ofRuns(run(700, 1, "in_progress", "", "09")), []string{shows}},
		"a run ends":                {runs, goesOn, ofRuns(run(700, 1, "completed", "success", "09")), []string{shows, without}},
		"a run begins":              {runs, goesOn, ofRuns(run(700, 1, "in_progress", "", "01"), run(701, 1, "queued", "", "09")), []string{shows, without}},
		"a run is started again":    {runs, goesOn, ofRuns(run(700, 2, "queued", "", "09")), []string{shows, without}},
		"runs that nobody can read": {runs, goesOn, `{"workflow_runs":7}`, []string{shows, without}},
	} {
		for _, way := range []string{"by a look", "behind the answers"} {
			t.Run(name+", seen "+way, func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					var says atomic.Value
					says.Store(tc.before)
					c := NewClient("tok", "https://github.test")
					c.hc.Transport = repliesWith(func(*http.Request) (int, string) { return http.StatusOK, says.Load().(string) })
					board := trail.New(time.Now)
					c.OnChecked(board.Checked)
					read := func() {
						for path, mode := range map[string]context.Context{shows: t.Context(), without: model.WithoutSteps(t.Context())} {
							ctx, open := board.Open(WithStale(mode), "", path)
							_, _, _ = c.getBody(ctx, tc.list)
							open.Close()
						}
					}
					read()
					sub := board.Subscribe("")
					defer sub.Close()
					says.Store(tc.after)
					time.Sleep(time.Minute)
					if way == "by a look" {
						_, _, _ = c.getBody(Waiting(t.Context()), tc.list)
					} else {
						read()
					}
					synctest.Wait()
					var told []string
					for _, ev := range sub.Take() {
						if ev.Changed {
							told = append(told, ev.Path)
						}
					}
					slices.Sort(told)
					if !slices.Equal(told, tc.told) {
						t.Errorf("told to read again: %q, want %q", told, tc.told)
					}
				})
			})
		}
	}
}
