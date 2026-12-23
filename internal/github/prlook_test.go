package github

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	lookedPull   = "/repos/o/r/pulls/7"
	lookedChecks = "/repos/o/r/commits/abc1234/check-runs"
	lookedRuns   = "/repos/o/r/actions/runs"
)

func pullAnswer(title, sha string) page {
	return page{body: fmt.Sprintf(`{"number":7,"title":%q,"state":"open","head":{"ref":"feat","sha":%q},"base":{"ref":"main"}}`, title, sha)}
}

func checksAnswer(states ...string) page {
	list := make([]string, len(states))
	for i, s := range states {
		list[i] = fmt.Sprintf(`{"id":%d,"name":"job %d","status":%q,"details_url":"https://github.com/o/r/actions/runs/700/job/%d","app":{"slug":"github-actions"}}`, 11+i, i, s, 11+i)
	}
	return page{body: `{"total_count":1,"check_runs":[` + strings.Join(list, ",") + `]}`}
}

func runsAnswer(state string, attempt int) page {
	return page{body: fmt.Sprintf(`{"total_count":1,"workflow_runs":[{"id":700,"status":%q,"run_attempt":%d,"head_sha":"abc1234","head_branch":"feat"}]}`, state, attempt)}
}

func TestALookAtAPullRequestAsksOnlyForWhatCanHaveChanged(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	src := NewPRSource(gh.client(&memCache{}, clock).Client).(*prSource)
	src.now = clock.now
	all := []string{lookedPull, lookedChecks, lookedRuns}
	for _, step := range []struct {
		name    string
		after   time.Duration
		pull    page
		checks  page
		runs    page
		asks    []string
		changed bool
		goesOn  bool
		read    []string
	}{
		{"the first look", 0, pullAnswer("one", "abc1234"), checksAnswer("queued", "queued"), runsAnswer("queued", 1), all, true, true, []string{"queued 1"}},
		{"nothing changed", 5 * time.Second, page{}, page{}, page{}, []string{lookedChecks}, false, true, nil},
		{"a job started, and so did the run", 5 * time.Second, page{}, checksAnswer("in_progress", "queued"), runsAnswer("in_progress", 1), []string{lookedChecks, lookedRuns}, true, true, []string{"in_progress 1"}},
		{"the pull request is asked for every 15 seconds", 5 * time.Second, pullAnswer("two", "abc1234"), page{}, page{}, []string{lookedPull, lookedChecks}, true, true, nil},
		{"one of two jobs ended", 5 * time.Second, page{}, checksAnswer("completed", "in_progress"), page{}, []string{lookedChecks}, true, true, nil},
		{"both jobs ended, and GitHub does not say it of the run yet", 5 * time.Second, page{}, checksAnswer("completed", "completed"), page{}, []string{lookedChecks, lookedRuns}, true, true, nil},
		{"the run ended", 5 * time.Second, page{}, page{}, runsAnswer("completed", 1), []string{lookedPull, lookedChecks, lookedRuns}, true, false, []string{"completed 1"}},
		{"all of it is over", 5 * time.Second, page{}, page{}, page{}, []string{lookedChecks}, false, false, nil},
		{"the runs are asked for every 30 seconds", 30 * time.Second, page{}, page{}, page{}, all, false, false, nil},
		{"a job runs again", 5 * time.Second, page{}, checksAnswer("queued", "completed"), runsAnswer("queued", 2), []string{lookedChecks, lookedRuns}, true, true, []string{"queued 2"}},
	} {
		clock.add(step.after)
		for path, p := range map[string]page{lookedPull: step.pull, lookedChecks: step.checks, lookedRuns: step.runs} {
			if p.body != "" {
				gh.set(path, p)
			}
		}
		got, err := src.LookAtPull(t.Context(), "o/r", 7)
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if asked := gh.take(); !slices.Equal(asked, step.asks) {
			t.Errorf("%s: asked %q, want %q", step.name, asked, step.asks)
		}
		var read []string
		for _, r := range got.Runs {
			read = append(read, fmt.Sprintf("%s %d", r.Status, r.Attempt))
		}
		if got.Changed != step.changed || got.GoesOn != step.goesOn || !slices.Equal(read, step.read) {
			t.Errorf("%s: changed %v, goes on %v, runs %q; want %v, %v, %q", step.name, got.Changed, got.GoesOn, read, step.changed, step.goesOn, step.read)
		}
	}
}

func TestALookAtAPullRequestFollowsANewCommit(t *testing.T) {
	t.Parallel()
	const next = "/repos/o/r/commits/def5678/check-runs"
	gh, clock := newTellingGitHub(t), newTestClock()
	src := NewPRSource(gh.client(&memCache{}, clock).Client).(*prSource)
	gh.set(lookedPull, pullAnswer("one", "abc1234"))
	gh.set(lookedChecks, checksAnswer("completed"))
	gh.set(lookedRuns, runsAnswer("completed", 1))
	if _, err := src.LookAtPull(t.Context(), "o/r", 7); err != nil {
		t.Fatal(err)
	}
	gh.take()
	gh.set(lookedPull, pullAnswer("one", "def5678"))
	gh.set(next, checksAnswer("queued"))
	clock.add(15 * time.Second)
	got, err := src.LookAtPull(t.Context(), "o/r", 7)
	if err != nil || !got.Changed || !got.GoesOn {
		t.Errorf("the look after a push = %+v, %v", got, err)
	}
	if asked := gh.take(); !slices.Equal(asked, []string{lookedPull, next, lookedRuns}) {
		t.Errorf("asked %q, want the pull request, the checks of its new commit and the runs of it", asked)
	}
}

func TestALookThatGitHubRefusesSaysSo(t *testing.T) {
	t.Parallel()
	for _, refused := range []string{lookedPull, lookedChecks, lookedRuns} {
		gh := newTellingGitHub(t)
		src := NewPRSource(gh.client(&memCache{}, newTestClock()).Client).(*prSource)
		gh.set(lookedPull, pullAnswer("one", "abc1234"))
		gh.set(lookedChecks, checksAnswer("queued"))
		gh.set(lookedRuns, runsAnswer("queued", 1))
		gh.set(refused, page{status: http.StatusBadGateway})
		if got, err := src.LookAtPull(t.Context(), "o/r", 7); err == nil || got.Changed || len(got.Runs) > 0 {
			t.Errorf("without %s the look = %+v, %v; want the error alone", refused, got, err)
		}
	}
	if _, err := NewPRSource(newTellingGitHub(t).client(&memCache{}, newTestClock()).Client).(model.PRLooker).LookAtPull(t.Context(), "../r", 7); err == nil {
		t.Error("a repository that is none was looked at")
	}
}
