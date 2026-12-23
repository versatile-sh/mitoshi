package api

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	failedRunsPerRepo = 50
	failedRunsTotal   = 600
	maxFleetCauses    = 1000
	readRunsMax       = 10
	readableRunsTotal = 1000
)

func (s *Handlers) finishedRuns(repos []string, since, until time.Time, scan Scan, keep func(scanRef) bool) (refs []scanRef, cut map[string]bool) {
	capped := map[string]bool{}
	for _, repo := range repos {
		n := 0
		for _, rs := range inRange(s.deps.Hub.Runs(repo), since, until) {
			ref := scanRef{repo: repo, rs: rs}
			if rs.Status != model.StatusCompleted || !keep(ref) {
				continue
			}
			if n++; n > scan.PerRepo {
				capped[repo] = true
				break
			}
			refs = append(refs, ref)
		}
	}
	refs, cut = shareRefs(refs, scan.Total)
	maps.Copy(cut, capped)
	return refs, cut
}

func (s *Handlers) failedTargets(repos []string, since, until time.Time) ([]scanRef, bool) {
	scan := s.scan.or(Scan{PerRepo: failedRunsPerRepo, Total: failedRunsTotal})
	refs, cut := s.finishedRuns(repos, since, until, scan, func(ref scanRef) bool { return isFailure(ref.rs.Conclusion) })
	slices.SortStableFunc(refs, func(a, b scanRef) int { return b.rs.CreatedAt.Compare(a.rs.CreatedAt) })
	return refs, len(cut) > 0
}

func (s *Handlers) failuresOf(ctx context.Context, refs []scanRef) model.FailuresReport {
	rep := model.FailuresReport{Causes: []model.FailureCause{}, Runs: make([]model.FailedRun, 0, len(refs))}
	rep.Coverage.Failed = len(refs)
	at, reading := map[string]int{}, s.viewLoader.reading()
	for i, o := range s.heldFacts(ctx, refs) {
		run := model.FailedRun{RunRef: refs[i].rs.RunRef, Read: o.val.analysed, Jobs: o.val.jobs, Hits: []model.CauseHit{}}
		if run.Jobs == nil {
			run.Jobs = []model.FailedJob{}
		}
		switch {
		case run.Read:
			rep.Coverage.Read++
		case reading[refKey(refs[i])]:
			rep.Coverage.Reading++
		case o.pending:
			rep.Coverage.Pending++
		}
		for _, c := range o.val.causes {
			if !sharedCause(c.Kind) {
				c.Repo = refs[i].repo
			}
			key := causeKey(c.FailureCause)
			n, known := at[key]
			if !known {
				if len(rep.Causes) == maxFleetCauses {
					rep.Coverage.Truncated = true
					continue
				}
				n = len(rep.Causes)
				at[key] = n
				rep.Causes = append(rep.Causes, c.FailureCause)
			}
			jobs := c.jobs
			if jobs == nil {
				jobs = []string{}
			}
			run.Hits = append(run.Hits, model.CauseHit{Cause: n, Jobs: jobs, Lines: c.lines, Flaky: c.flaky})
		}
		rep.Runs = append(rep.Runs, run)
	}
	return rep
}

func (s *Handlers) fleetWindow(w http.ResponseWriter, r *http.Request) (repos []string, since, until time.Time, ok bool) {
	if !s.requireLinked(w, r) {
		return
	}
	if since, until, ok = timeRange(w, r, s.now()); !ok {
		return
	}
	org, ok := orgParam(w, r)
	if !ok {
		return
	}
	repos, ok = s.readableRepos(w, r, org, rbac.ActionReadRuns, rbac.ActionReadAnalysis)
	return repos, since, until, ok
}

// Failures serves why the failed runs of the window failed, from what was already read; it never calls GitHub.
func (s *Handlers) Failures(w http.ResponseWriter, r *http.Request) {
	repos, since, until, ok := s.fleetWindow(w, r)
	if !ok {
		return
	}
	refs, truncated := s.failedTargets(repos, since, until)
	rep := s.failuresOf(r.Context(), refs)
	rep.Coverage.Truncated = rep.Coverage.Truncated || truncated
	httpx.WriteJSON(w, http.StatusOK, rep)
}

// ReadRuns starts to read the newest finished runs of the window that nobody analysed with the configuration of now, a few at a time.
// With failed=true it reads the failed ones alone, and one that was read before is not read again: a cause does not depend on the configuration.
func (s *Handlers) ReadRuns(w http.ResponseWriter, r *http.Request) {
	repos, since, until, ok := s.fleetWindow(w, r)
	if !ok {
		return
	}
	var refs []scanRef
	failed := r.URL.Query().Get("failed") == "true"
	if failed {
		refs, _ = s.failedTargets(repos, since, until)
	} else {
		refs, _ = s.finishedRuns(repos, since, until, Scan{PerRepo: failedRunsPerRepo, Total: readableRunsTotal}, func(scanRef) bool { return true })
	}
	unread := make([]scanRef, 0, len(refs))
	busy, reading := 0, s.viewLoader.reading()
	for i, o := range s.heldFacts(r.Context(), refs) {
		switch {
		case o.pending, o.val.current(), failed && o.val.analysed:
		case reading[refKey(refs[i])]:
			busy++
		default:
			unread = append(unread, refs[i])
		}
	}
	next, _ := shareRefs(unread, max(0, readRunsMax-busy))
	for _, ref := range next {
		s.viewLoader.start(r.Context(), ref)
	}
	httpx.WriteJSON(w, http.StatusAccepted, model.RunsRead{Started: len(next), Left: len(unread) - len(next)})
}
