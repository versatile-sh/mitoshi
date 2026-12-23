package github

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func checkText(checks []model.Check) []string {
	out := make([]string, 0, len(checks))
	for _, c := range checks {
		out = append(out, strconv.FormatInt(c.ID, 10)+" "+c.Name+" "+string(c.Status)+" "+string(c.Conclusion))
	}
	return out
}

func TestWhatIsKnownOfAJobIsLaidOverItsCheck(t *testing.T) {
	t.Parallel()
	const (
		waits = model.StatusQueued
		runs  = model.StatusInProgress
		over  = model.StatusCompleted
		good  = model.ConclusionSuccess
	)
	check := func(id int64, name string, s model.Status, c model.Conclusion) model.Check {
		return model.Check{ID: id, JobID: id, RunID: 700, Name: name, App: actionsApp, Status: s, Conclusion: c}
	}
	job := func(id int64, name string, s model.Status, c model.Conclusion) model.Job {
		return model.Job{ID: id, Name: name, Status: s, Conclusion: c}
	}
	for name, tc := range map[string]struct {
		held []model.Check
		told []model.Job
		want []string
	}{
		"nothing is known":               {[]model.Check{check(1, "a", runs, "")}, nil, []string{"1 a in_progress "}},
		"a job went on":                  {[]model.Check{check(1, "a", waits, "")}, []model.Job{job(1, "a", runs, "")}, []string{"1 a in_progress "}},
		"a job ended":                    {[]model.Check{check(1, "a", runs, "")}, []model.Job{job(1, "a", over, good)}, []string{"1 a completed success"}},
		"the check is further":           {[]model.Check{check(1, "a", over, good)}, []model.Job{job(1, "a", runs, "")}, []string{"1 a completed success"}},
		"a job that is new":              {[]model.Check{check(1, "a", over, good)}, []model.Job{job(1, "a", over, good), job(2, "b", runs, "")}, []string{"1 a completed success", "2 b in_progress "}},
		"no check is held":               {nil, []model.Job{job(1, "a", waits, "")}, []string{"1 a queued "}},
		"a job runs again":               {[]model.Check{check(1, "a", over, "failure"), check(2, "b", over, good)}, []model.Job{job(9, "a", waits, "")}, []string{"9 a queued ", "2 b completed success"}},
		"a job of the attempt before":    {[]model.Check{check(9, "a", waits, "")}, []model.Job{job(1, "a", over, "failure")}, []string{"9 a queued "}},
		"two jobs with one name":         {[]model.Check{check(1, "a", over, good)}, []model.Job{job(1, "a", over, good), job(2, "a", runs, "")}, []string{"1 a completed success", "2 a in_progress "}},
		"a check with the name of a job": {[]model.Check{{ID: 5, Name: "a", App: "scanner", Status: over, Conclusion: good}}, []model.Job{job(9, "a", runs, "")}, []string{"5 a completed success", "9 a in_progress "}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := checksWith(slices.Clone(tc.held), []model.Run{{RunRef: model.RunRef{ID: 700, Attempt: 1}, Jobs: tc.told}}, clockStart())
			if text := checkText(got); !slices.Equal(text, tc.want) {
				t.Errorf("checks = %q\nwant %q", text, tc.want)
			}
		})
	}
}

func TestACheckKeepsWhatOnlyGitHubKnowsOfIt(t *testing.T) {
	t.Parallel()
	began := clockStart()
	ended := began.Add(90 * time.Second)
	held := []model.Check{{ID: 1, Name: "a", RunID: 700, Status: model.StatusInProgress, AnnotationsCount: 3}}
	jobs := []model.Job{{ID: 1, Name: "a", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, StartedAt: &began, CompletedAt: &ended, URL: "https://github.com/o/r/actions/runs/700/job/1"}}
	got := checksWith(held, []model.Run{{RunRef: model.RunRef{ID: 700}, Jobs: jobs}}, ended.Add(time.Hour))[0]
	want := model.Check{
		ID: 1, Name: "a", App: actionsApp, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, StartedAt: &began, CompletedAt: &ended,
		DurationS: 90, URL: jobs[0].URL, RunID: 700, JobID: 1, AnnotationsCount: 3,
	}
	if got != want {
		t.Fatalf("check = %+v\nwant %+v", got, want)
	}
}

func TestACheckThatWaitsHasTakenNoTime(t *testing.T) {
	t.Parallel()
	listed := clockStart()
	now := listed.Add(time.Minute)
	for status, want := range map[string]float64{"queued": 0, "waiting": 0, "pending": 0, "in_progress": 60} {
		check := convertCheck(wireCheck{ID: 1, Name: "a", Status: status, StartedAt: &listed}, now)
		job := checkOf(model.Run{}, model.Job{ID: 1, Name: "a", Status: model.Status(status), StartedAt: &listed}, now)
		if check.DurationS != want || job.DurationS != want {
			t.Errorf("%s: a check took %v s and a job %v s, want %v", status, check.DurationS, job.DurationS, want)
		}
	}
}

func TestThePageOfAPullRequestShowsWhatIsKnownOfItsRuns(t *testing.T) {
	t.Parallel()
	var asked []string
	p := newPRTestSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if r.URL.Path == "/repos/o/r/pulls/7" {
			_, _ = w.Write([]byte(`{"number":7,"title":"feat","state":"open","head":{"ref":"feat","sha":"abc1234"},"base":{"ref":"main"}}`))
			return
		}
		prHandler(t, http.StatusOK).ServeHTTP(w, r)
	}))
	var of []string
	p.c.Knows(func(_ context.Context, repo, sha string) []model.Run {
		of = append(of, repo+"@"+sha)
		return []model.Run{{RunRef: model.RunRef{Repo: "o/r", ID: 700, Attempt: 1}, SHA: sha, Jobs: []model.Job{
			{ID: 13, Name: "build", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure},
			{ID: 16, Name: "test", Status: model.StatusInProgress},
		}}}
	})
	pr, checks, err := p.PullRequestDetail(WithHeld(t.Context()), "o/r", 7)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"16 test in_progress ", "12 lint completed success", "13 build completed failure", "14 deploy queued "}
	if got := checkText(checks); !slices.Equal(got, want) {
		t.Errorf("checks = %q\nwant %q", got, want)
	}
	if !checks[0].Required || pr.Checks.Failure != 1 || pr.Checks.Running != 1 || pr.Checks.Total != 4 {
		t.Errorf("rollup = %+v, required %v", pr.Checks, checks[0].Required)
	}
	if !slices.Equal(of, []string{"o/r@abc1234"}) {
		t.Errorf("asked for what is known of %q", of)
	}
	asked = nil
	if _, _, err := p.PullRequestDetail(WithHeld(t.Context()), "o/r", 7); err != nil || len(asked) != 0 {
		t.Errorf("a second read asked %q, err %v", asked, err)
	}
}

func TestARunThatIsKnownIsListedWithItsCommit(t *testing.T) {
	t.Parallel()
	run := func(id int64, attempt int, branch string, s model.Status) model.Run {
		return model.Run{RunRef: model.RunRef{ID: id, Attempt: attempt}, Branch: branch, Status: s}
	}
	listed := []model.Run{run(1, 1, "feat", model.StatusInProgress), run(2, 1, "feat", model.StatusCompleted), run(3, 2, "feat", model.StatusQueued)}
	known := []model.Run{
		run(1, 1, "feat", model.StatusCompleted), run(2, 2, "feat", model.StatusQueued), run(3, 1, "feat", model.StatusCompleted),
		run(4, 1, "feat", model.StatusQueued), run(5, 1, "v1.0", model.StatusQueued),
	}
	for branch, want := range map[string][]model.Run{
		"feat": {known[0], known[1], listed[2], known[3]},
		"":     {known[0], known[1], listed[2], known[3], known[4]},
	} {
		got := runsWith(slices.Clone(listed), known, branch)
		if !slices.EqualFunc(got, want, func(a, b model.Run) bool { return a.RunRef == b.RunRef && a.Status == b.Status }) {
			t.Errorf("runs of branch %q = %+v\nwant %+v", branch, got, want)
		}
	}
}
