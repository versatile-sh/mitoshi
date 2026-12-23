package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type runsPRs struct {
	fakePRs
	pull      model.PRBranch
	commit    []model.Run
	commitErr error
	commits   []string
}

func (f *runsPRs) PullRequestBranch(ctx context.Context, repo string, number int) (model.PRBranch, error) {
	return f.pull, f.err
}

func (f *runsPRs) CommitRuns(ctx context.Context, repo, sha string) ([]model.Run, error) {
	f.commits = append(f.commits, sha)
	return f.commit, f.commitErr
}

func listedRun(id int64, sha string, status model.Status, conclusion model.Conclusion) model.Run {
	at := time.Unix(1700000000, 0).Add(time.Duration(id) * time.Minute)
	return model.Run{RunRef: model.RunRef{Repo: "o/r", ID: id, Attempt: 1}, Workflow: "ci", SHA: sha, Branch: "feat", Status: status, Conclusion: conclusion, CreatedAt: at, StartedAt: &at, UpdatedAt: at.Add(90 * time.Second)}
}

func followedRow(id int64, sha string, status model.Status, conclusion model.Conclusion) model.RunSummary {
	return model.RunSummary{RunRef: model.RunRef{Repo: "o/r", ID: id, Attempt: 1}, Workflow: "ci", SHA: sha, Status: status, Conclusion: conclusion, JobsTotal: 28, JobsDone: 28}
}

func prRuns(t *testing.T, s *Server) model.PRRuns {
	t.Helper()
	rec := do(s.Handler(), http.MethodGet, "/api/pr/runs?repo=o/r&number=3", nil)
	var out model.PRRuns
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	return out
}

func rowIDs(rows []model.RunSummary) []int64 {
	out := make([]int64, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

func TestPRRunsGroupsTheBranchByCommitWithTheLatestFirst(t *testing.T) {
	t.Parallel()
	prs := &runsPRs{pull: model.PRBranch{
		Name: "feat", HeadSHA: "head", More: true, Subjects: map[string]string{"b": "second", "a": "first"},
		Runs: []model.Run{listedRun(5, "b", "completed", "failure"), listedRun(4, "a", "completed", "success"), listedRun(3, "b", "completed", "cancelled")},
	}}
	got := prRuns(t, prServer(t, newFakeHub(), prs, Options{}, nil))
	if got.Branch != "feat" || !got.More || len(got.Commits) != 3 {
		t.Fatalf("runs = %+v", got)
	}
	head, second, first := got.Commits[0], got.Commits[1], got.Commits[2]
	if head.SHA != "head" || !head.Head || head.Runs == nil || len(head.Runs) != 0 {
		t.Errorf("latest commit = %+v, want it listed with no run", head)
	}
	if second.SHA != "b" || second.Head || second.Subject != "second" || !slices.Equal(rowIDs(second.Runs), []int64{5, 3}) {
		t.Errorf("second commit = %+v", second)
	}
	if first.SHA != "a" || !slices.Equal(rowIDs(first.Runs), []int64{4}) || first.Runs[0].DurationS != 90 {
		t.Errorf("first commit = %+v", first)
	}
}

func TestPRRunsSaysWhenALaterAttemptBegan(t *testing.T) {
	t.Parallel()
	first, second := listedRun(4, "head", "completed", "success"), listedRun(5, "head", "completed", "success")
	again := second.CreatedAt.Add(time.Hour)
	second.Attempt, second.StartedAt, second.UpdatedAt = 2, &again, again.Add(time.Minute)
	prs := &runsPRs{pull: model.PRBranch{Name: "feat", HeadSHA: "head", Runs: []model.Run{second, first}}}
	rows := prRuns(t, prServer(t, newFakeHub(), prs, Options{}, nil)).Commits[0].Runs
	if !rows[0].StartedAt.Equal(again) || rows[0].DurationS != 60 {
		t.Errorf("the second attempt = %+v, want it to begin at %s", rows[0], again)
	}
	if !rows[1].StartedAt.IsZero() || rows[1].DurationS != 90 {
		t.Errorf("the first attempt = %+v, want no start beside its creation", rows[1])
	}
}

func TestPRRunsKeepsTheFollowedRowUnlessTheListingKnowsMore(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{followedRow(5, "head", "completed", "success"), followedRow(4, "head", "in_progress", "")}
	prs := &runsPRs{pull: model.PRBranch{Name: "feat", HeadSHA: "head", Runs: []model.Run{listedRun(5, "head", "completed", "success"), listedRun(4, "head", "completed", "failure")}}}
	rows := prRuns(t, prServer(t, hub, prs, Options{}, nil)).Commits[0].Runs
	if rows[0].JobsTotal != 28 {
		t.Errorf("followed run lost its jobs: %+v", rows[0])
	}
	if rows[1].Status != "completed" || rows[1].Conclusion != "failure" {
		t.Errorf("run that ended is still shown as %s", rows[1].Status)
	}
}

func TestPRRunsRefusesWhatItCannotRead(t *testing.T) {
	t.Parallel()
	h := prServer(t, newFakeHub(), &runsPRs{fakePRs: fakePRs{err: errors.New("down")}}, Options{}, nil).Handler()
	for target, want := range map[string]int{
		"/api/pr/runs?repo=o/r&number=3":       502,
		"/api/pr/runs?repo=o/r&number=x":       400,
		"/api/pr/runs?repo=o/other&number=3":   404,
		"/api/pr/runs?repo=local/app&number=3": 404,
	} {
		if rec := do(h, http.MethodGet, target, nil); rec.Code != want {
			t.Errorf("%s: %d, want %d", target, rec.Code, want)
		}
	}
	plain := prServer(t, newFakeHub(), &fakePRs{}, Options{}, nil).Handler()
	if rec := do(plain, http.MethodGet, "/api/pr/runs?repo=o/r&number=3", nil); rec.Code != 404 {
		t.Errorf("source that lists no runs: %d, want 404", rec.Code)
	}
	limited := prServer(t, newFakeHub(), &runsPRs{fakePRs: fakePRs{err: limitError{time.Unix(1700000000, 0).Add(12 * time.Second)}}}, Options{}, nil).Handler()
	if rec := do(limited, http.MethodGet, "/api/pr/runs?repo=o/r&number=3", nil); rec.Code != 429 {
		t.Errorf("rate limit: %d, want 429", rec.Code)
	}
}

func TestPRDetailReadsTheRunsItDoesNotFollow(t *testing.T) {
	t.Parallel()
	checks := []model.Check{
		{ID: 1, Name: "test", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, RunID: 11, JobID: 1},
		{ID: 2, Name: "lint", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, RunID: 12, JobID: 2},
	}
	pull := []model.PRSummary{{Repo: "o/r", Number: 3, HeadSHA: "head", Base: "main"}}
	listed := []model.Run{
		listedRun(14, "head", "completed", "startup_failure"), listedRun(13, "head", "completed", "cancelled"),
		listedRun(12, "head", "completed", "success"),
	}
	cases := []struct {
		name     string
		followed []model.RunSummary
		err      error
		reads    int
		want     []int64
	}{
		{"a run is not followed", []model.RunSummary{followedRow(11, "head", "completed", "success")}, nil, 1, []int64{14, 12, 11}},
		{"every run is followed", []model.RunSummary{followedRow(12, "head", "completed", "success"), followedRow(11, "head", "completed", "success")}, nil, 0, []int64{12, 11}},
		{"the runs cannot be read", []model.RunSummary{followedRow(11, "head", "completed", "success")}, errors.New("down"), 1, []int64{11}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			hub := newFakeHub()
			hub.runs["o/r"] = c.followed
			prs := &runsPRs{fakePRs: fakePRs{list: pull, checks: checks}, commit: slices.Clone(listed), commitErr: c.err}
			rec := do(prServer(t, hub, prs, Options{}, nil).Handler(), http.MethodGet, "/api/pr?repo=o/r&number=3", nil)
			var d model.PRDetail
			if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil || rec.Code != 200 {
				t.Fatalf("%d %s", rec.Code, rec.Body.String())
			}
			if len(prs.commits) != c.reads {
				t.Errorf("read the commit %d times, want %d", len(prs.commits), c.reads)
			}
			if got := rowIDs(d.Runs); !slices.Equal(got, c.want) {
				t.Errorf("runs = %v, want %v", got, c.want)
			}
		})
	}
}
