package api

import (
	"context"
	"math"
	"net/http"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

// PRRuns serves the workflow runs of the branch of a pull request, commit by commit.
func (s *Handlers) PRRuns(w http.ResponseWriter, r *http.Request) {
	repo, number, ok := s.prTarget(w, r)
	if !ok {
		return
	}
	src, _ := s.prSource(repo).(model.PRRunsSource)
	if src == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	branch, err := src.PullRequestBranch(r.Context(), repo, number)
	if err != nil {
		s.log.WarnContext(r.Context(), "pull request runs failed", "repo", repo, "number", number, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "pull request runs unavailable")
		return
	}
	out := model.PRRuns{Branch: branch.Name, Commits: s.byCommit(r.Context(), repo, branch), More: branch.More}
	out.Freshness = freshness(r.Context())
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Handlers) byCommit(ctx context.Context, repo string, b model.PRBranch) []model.PRCommit {
	out := []model.PRCommit{{SHA: b.HeadSHA, Subject: b.Subjects[b.HeadSHA], Head: true, Runs: []model.RunSummary{}}}
	at := map[string]int{b.HeadSHA: 0}
	for _, rs := range s.rowsOf(ctx, repo, b.Runs) {
		i, ok := at[rs.SHA]
		if !ok {
			i = len(out)
			at[rs.SHA] = i
			out = append(out, model.PRCommit{SHA: rs.SHA, Subject: b.Subjects[rs.SHA], Runs: []model.RunSummary{}})
		}
		out[i].Runs = append(out[i].Runs, rs)
	}
	return out
}

func listedRow(run model.Run, now time.Time) model.RunSummary {
	row := model.RunSummary{
		RunRef: run.RunRef, Number: run.Number, Workflow: run.Workflow, Branch: run.Branch, SHA: run.SHA, Event: run.Event,
		Title: run.Title, Actor: run.Actor, URL: run.URL, Status: run.Status, Conclusion: run.Conclusion, CreatedAt: run.CreatedAt,
		DurationS: math.Max(0, detect.RunEnd(run, now).Sub(detect.RunStart(run)).Seconds()),
	}
	if run.Attempt > 1 {
		row.StartedAt = detect.RunStart(run)
	}
	return row
}

// rowsOf turns listed runs into rows; a run that is already followed keeps its own row, with its jobs, unless the listing knows a later state.
func (s *Handlers) rowsOf(ctx context.Context, repo string, runs []model.Run) []model.RunSummary {
	followed := map[int64]model.RunSummary{}
	for _, rs := range s.runs(ctx, repo) {
		if prev, ok := followed[rs.ID]; !ok || rs.Attempt > prev.Attempt {
			followed[rs.ID] = rs
		}
	}
	out := make([]model.RunSummary, 0, len(runs))
	for _, run := range runs {
		rs, ok := followed[run.ID]
		behind := rs.Status != model.StatusCompleted && run.Status == model.StatusCompleted
		if !ok || rs.Attempt < run.Attempt || (rs.Attempt == run.Attempt && behind) {
			rs = listedRow(run, s.now())
		}
		out = append(out, rs)
	}
	return out
}

// tellsNothing is true for a run that no check stands for: only one that waits or did not start is worth a place of its own.
func tellsNothing(run model.Run) bool {
	return run.Status == model.StatusCompleted && run.Conclusion != "startup_failure"
}

// runsOfHead lists the runs of the latest commit: the followed ones, or, when a check names another, all of that commit in one request.
func (s *Handlers) runsOfHead(ctx context.Context, src model.PRSource, pr model.PRSummary, checks []model.Check) []model.RunSummary {
	known := s.runsOfChecks(ctx, pr.Repo, checks)
	missing := slices.ContainsFunc(checks, func(c model.Check) bool {
		return c.RunID != 0 && !slices.ContainsFunc(known, func(rs model.RunSummary) bool { return rs.ID == c.RunID })
	})
	reader, ok := src.(model.PRRunsSource)
	if !missing || !ok {
		return known
	}
	listed, err := reader.CommitRuns(ctx, pr.Repo, pr.HeadSHA)
	if err != nil {
		s.log.WarnContext(ctx, "runs of a commit failed", "repo", pr.Repo, "number", pr.Number, "err", err.Error())
		return known
	}
	named := map[int64]struct{}{}
	for _, c := range checks {
		named[c.RunID] = struct{}{}
	}
	listed = slices.DeleteFunc(listed, func(run model.Run) bool { _, ok := named[run.ID]; return !ok && tellsNothing(run) })
	out := s.rowsOf(ctx, pr.Repo, listed)
	for _, rs := range known {
		if !slices.ContainsFunc(out, func(o model.RunSummary) bool { return o.ID == rs.ID }) {
			out = append(out, rs)
		}
	}
	return out
}
