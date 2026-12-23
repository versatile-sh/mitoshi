package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/intake"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/vtcrun"
)

// RunVerifier checks a GitHub Actions job token and returns the run it was issued for.
type RunVerifier = intake.RunVerifier

const (
	timingsRuns     = 20
	vtcShardSetsTop = 10
	maxStepName     = 128
)

func summarizeVTC(runs []runTests) model.VTCSummary {
	sum := model.VTCSummary{Shards: []model.VTCShardSet{}}
	for _, rt := range runs {
		if len(rt.Tests.VTC) == 0 {
			continue
		}
		sum.Runs++
		walls := map[string][]int64{}
		for _, r := range rt.Tests.VTC {
			sum.Records++
			sum.CacheUnits += r.CacheUnits
			sum.CacheHits += r.CacheHits
			sum.SavedMS += r.CacheSavedMS
			sum.CPUMS += r.CPUMS
			sum.PeakRSSKiB = max(sum.PeakRSSKiB, r.PeakRSSKiB)
			if r.ShardOf > 0 {
				walls[r.Task] = append(walls[r.Task], r.WallMS)
			}
		}
		for task, w := range walls {
			if len(w) < 2 {
				continue
			}
			var total, top int64
			for _, v := range w {
				total += v
				top = max(top, v)
			}
			set := model.VTCShardSet{Repo: rt.Run.Repo, RunID: rt.Run.ID, Task: task, Shards: len(w), MaxMS: top, MeanMS: total / int64(len(w))}
			if set.MeanMS > 0 {
				set.Balance = float64(top) / float64(set.MeanMS)
			}
			sum.Shards = append(sum.Shards, set)
		}
	}
	if sum.CacheUnits > 0 {
		sum.HitRate = float64(sum.CacheHits) / float64(sum.CacheUnits)
	}
	slices.SortFunc(sum.Shards, func(a, b model.VTCShardSet) int {
		return cmp.Or(cmp.Compare(b.Balance, a.Balance), cmp.Compare(b.RunID, a.RunID), strings.Compare(a.Task, b.Task))
	})
	if len(sum.Shards) > vtcShardSetsTop {
		sum.Shards = sum.Shards[:vtcShardSetsTop]
	}
	return sum
}

func (s *Handlers) timingTargets(ctx context.Context, repo, branch string) []scanRef {
	var refs []scanRef
	for _, rs := range s.runs(ctx, repo) {
		if rs.Status != model.StatusCompleted || (branch != "" && rs.Branch != branch) {
			continue
		}
		refs = append(refs, scanRef{repo: repo, rs: rs})
	}
	slices.SortFunc(refs, func(a, b scanRef) int { return b.rs.CreatedAt.Compare(a.rs.CreatedAt) })
	if len(refs) > timingsRuns {
		refs = refs[:timingsRuns]
	}
	return refs
}

func (s *Handlers) vtcRecords(ctx context.Context, refs []scanRef) []model.VTCRun {
	runs, _ := s.scanTests(ctx, refs, nil)
	var out []model.VTCRun
	for _, rt := range runs {
		out = append(out, rt.Tests.VTC...)
	}
	return out
}

func (s *Handlers) timingsAccess(w http.ResponseWriter, r *http.Request, repo string) bool {
	if s.opt.Auth != nil && s.oidc != nil {
		if _, live := s.live(r); !live {
			if tok := httpx.Bearer(r); tok != "" {
				return s.timingsOIDC(w, r, repo, tok)
			}
		}
	}
	if !s.requireLinked(w, r) {
		return false
	}
	if !s.CanDo(r, repo, rbac.ActionReadRuns) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return false
	}
	return true
}

func (s *Handlers) timingsOIDC(w http.ResponseWriter, r *http.Request, repo, tok string) bool {
	c, err := s.oidc.VerifyRun(r.Context(), tok)
	if err != nil {
		s.G.Denied(r, "anonymous", "timings.denied", "", "reason=invalid_oidc_token")
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "invalid token")
		return false
	}
	actor := "github-actions/" + c.Repository
	if !strings.EqualFold(c.Repository, repo) || !httpx.ValidRepo(repo) || !s.repos.Allows(repo) {
		s.G.Denied(r, actor, "timings.denied", repo, "reason=repository_mismatch")
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return false
	}
	if !s.timings.Allow(strings.ToLower(c.Repository)) {
		w.Header().Set("Retry-After", "1")
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return false
	}
	s.G.Audit(r.Context(), actor, "timings.oidc", repo, "run="+strconv.FormatInt(c.ID, 10))
	return true
}

// TestTimings serves the vtc timing file built from the vtc run records of the last completed runs of one repository (repo, required) and branch.
// step keeps one vtc task; the permission is that of the runs list.
func (s *Handlers) TestTimings(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo, branch, step := q.Get("repo"), q.Get("branch"), q.Get("step")
	if repo == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "repo is required")
		return
	}
	if len(branch) > maxStepName || len(step) > maxStepName {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "branch and step must be at most 128 characters")
		return
	}
	if !s.timingsAccess(w, r, repo) {
		return
	}
	actx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	records := s.vtcRecords(actx, s.timingTargets(actx, repo, branch))
	body := vtcrun.Timings(records, step)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Timing-Records", strconv.Itoa(len(records)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func testMatches(c model.TestCase, want string) bool {
	return c.Name == want || c.Suite == want || c.Suite+"."+c.Name == want || c.Suite+" "+c.Name == want
}

func narrowTests(runs []runTests, want string) []runTests {
	if want == "" {
		return runs
	}
	out := make([]runTests, len(runs))
	for i, rt := range runs {
		rt.Tests.Cases = slices.DeleteFunc(slices.Clone(rt.Tests.Cases), func(c model.TestCase) bool { return !testMatches(c, want) })
		out[i] = rt
	}
	return out
}
