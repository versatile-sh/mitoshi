package api

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const maxDiagJobs = 12

const diagConcurrency = 4

const maxAttempts = 4

const historyRuns = 20

const deliveryLead = 2 * time.Minute

func (s *Handlers) retryAfter(err error) int {
	var rl httpx.RateLimitError
	if errors.As(err, &rl) {
		if d := rl.RateLimitReset().Sub(s.now()); d > 0 {
			return int(d.Seconds()) + 1
		}
		return 1
	}
	return 0
}

func findJob(run model.Run, id int64) (model.Job, bool) {
	for _, j := range run.Jobs {
		if j.ID == id {
			return j, true
		}
	}
	return model.Job{}, false
}

// Logs serves the log of one job of a run.
func (s *Handlers) Logs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	jobID, err := strconv.ParseInt(q.Get("job"), 10, 64)
	if err != nil || jobID <= 0 {
		httpx.DiagProblem(w, r, http.StatusBadRequest, "bad_request", "Invalid job", "job must be a positive job id", 0)
		return
	}
	step := 0
	if v := q.Get("step"); v != "" {
		if step, err = strconv.Atoi(v); err != nil || step <= 0 {
			httpx.DiagProblem(w, r, http.StatusBadRequest, "bad_request", "Invalid step", "step must be a positive step number", 0)
			return
		}
	}
	v, ok := s.viewWith(w, r, httpx.ProblemFail, rbac.ActionReadRuns, rbac.ActionExport)
	if !ok {
		return
	}
	repo := q.Get("repo")
	job, found := findJob(v.Run, jobID)
	if !found {
		httpx.DiagProblem(w, r, http.StatusNotFound, "not_found", "Job not found", "this run has no such job", 0)
		return
	}
	jl, fromStore := s.storedJobLog(r.Context(), v.Run, job)
	if !fromStore {
		src, ok := s.diagSource(repo)
		if !ok {
			httpx.DiagProblem(w, r, http.StatusNotFound, "not_found", "Logs unavailable", "this source does not serve job logs", 0)
			return
		}
		jl, err = src.JobLog(model.WithEnded(r.Context(), job.CompletedAt), repo, job.ID, job.Status == model.StatusCompleted)
		switch {
		case errors.Is(err, model.ErrLogNotReady):
			httpx.DiagProblem(w, r, http.StatusConflict, "not_ready", "Log not ready", "GitHub serves the log after the job completes; use the step status while it runs", 0)
			return
		case errors.Is(err, model.ErrLogGone):
			httpx.DiagProblem(w, r, http.StatusNotFound, "not_found", "Log not found", "the log expired or was never produced", 0)
			return
		case err != nil:
			s.log.WarnContext(r.Context(), "job log failed", "repo", repo, "job", job.ID, "err", err.Error())
			if ra := s.retryAfter(err); ra > 0 {
				httpx.DiagProblem(w, r, http.StatusTooManyRequests, "rate_limited", "GitHub rate limit", "GitHub's rate limit for this token is reached", ra)
				return
			}
			httpx.DiagProblem(w, r, http.StatusBadGateway, "upstream_unavailable", "Log unavailable", "GitHub did not return the log", 0)
			return
		}
		s.storeLater(r.Context(), v.Run, job, jl)
	}
	body := diag.StripANSI(jl.Text)
	if step > 0 {
		var lines []string
		for _, seg := range diag.Split(jl.Text, jl.SkippedLines, job.Steps) {
			if seg.Step == step {
				lines = seg.Raw
				break
			}
		}
		if lines == nil {
			httpx.DiagProblem(w, r, http.StatusNotFound, "not_found", "Step not in log", "the log has no output for this step", 0)
			return
		}
		body = strings.Join(lines, "\n") + "\n"
	}
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Cache-Control", "private, max-age=300")
	h.Set("X-Log-Skipped-Lines", strconv.Itoa(jl.SkippedLines))
	h.Set("X-Log-Truncated", strconv.FormatBool(jl.Truncated))
	var mod time.Time
	if job.CompletedAt != nil {
		mod = *job.CompletedAt
	}
	http.ServeContent(w, r, "", mod, bytes.NewReader([]byte(body)))
}

type jobDiag struct {
	failures    []model.Failure
	annotations []model.Annotation
	limited     bool
}

func (s *Handlers) diagnoseJob(ctx context.Context, src diagSource, repo string, job model.Job) jobDiag {
	var out jobDiag
	in := diag.Input{Job: job}
	ctx = model.WithEnded(ctx, job.CompletedAt)
	jl, err := src.JobLog(ctx, repo, job.ID, true)
	switch {
	case err == nil:
		in.Log = jl
	case errors.Is(err, model.ErrLogNotReady), errors.Is(err, model.ErrLogGone):
	default:
		s.log.WarnContext(ctx, "diagnosis log failed", "repo", repo, "job", job.ID, "err", err.Error())
		out.limited = out.limited || s.retryAfter(err) > 0
	}
	anns, err := src.Annotations(ctx, repo, job.ID)
	if err != nil {
		s.log.WarnContext(ctx, "diagnosis annotations failed", "repo", repo, "job", job.ID, "err", err.Error())
		out.limited = out.limited || s.retryAfter(err) > 0
	}
	in.Annotations = anns
	out.annotations = anns
	out.failures = diag.Diagnose(in)
	return out
}

func failedJobs(run model.Run) []model.Job {
	var jobs []model.Job
	for _, j := range run.Jobs {
		if j.Status == model.StatusCompleted && (j.Conclusion == model.ConclusionFailure || j.Conclusion == model.ConclusionTimedOut || j.Conclusion == model.ConclusionCancelled) {
			jobs = append(jobs, j)
		}
	}
	if len(jobs) > maxDiagJobs {
		jobs = jobs[:maxDiagJobs]
	}
	return jobs
}

func (s *Handlers) flakyContext(ctx context.Context, repo string, run model.Run) diag.FlakyInput {
	in := diag.FlakyInput{Run: run}
	if s.deps.Source == nil {
		return in
	}
	if latest, err := s.deps.Source.GetRun(ctx, repo, run.ID, 0); err == nil {
		for a := run.Attempt + 1; a <= latest.Attempt && a <= run.Attempt+maxAttempts; a++ {
			if r, err := s.deps.Source.GetRun(ctx, repo, run.ID, a); err == nil {
				in.Attempts = append(in.Attempts, r)
			}
		}
	}
	if hist, err := s.deps.Source.History(ctx, run, historyRuns); err == nil {
		in.History = hist
	}
	return in
}

func nonNilFailures(f []model.Failure) []model.Failure {
	if f == nil {
		return []model.Failure{}
	}
	return f
}

func nonNilAnnotations(a []model.Annotation) []model.Annotation {
	if a == nil {
		return []model.Annotation{}
	}
	return a
}

// Diagnosis serves the failure diagnosis of a run.
func (s *Handlers) Diagnosis(w http.ResponseWriter, r *http.Request) {
	v, ok := s.viewOfJobs(w, r, httpx.ProblemFail, rbac.ActionReadRuns)
	if !ok {
		return
	}
	repo := r.URL.Query().Get("repo")
	run := v.Run
	res := model.Diagnosis{Failures: []model.Failure{}, Annotations: []model.Annotation{}, Delivery: []model.DeliveryIssue{}}
	src, hasSrc := s.diagSource(repo)
	limited := s.deps.RateRemaining != nil && s.deps.RateRemaining() == 0
	if hasSrc {
		if d := v.Diagnosis; d != nil {
			res.Failures, res.Annotations = nonNilFailures(d.Failures), nonNilAnnotations(d.Annotations)
		} else {
			jobs := failedJobs(run)
			results := make([]jobDiag, len(jobs))
			var wg sync.WaitGroup
			sem := make(chan struct{}, diagConcurrency)
			for i := range jobs {
				wg.Add(1)
				sem <- struct{}{}
				go func(ctx context.Context, i int) {
					defer wg.Done()
					defer func() { <-sem }()
					results[i] = s.diagnoseJob(ctx, src, repo, jobs[i])
				}(r.Context(), i)
			}
			wg.Wait()
			var failures []model.Failure
			for _, jr := range results {
				failures = append(failures, jr.failures...)
				res.Annotations = append(res.Annotations, jr.annotations...)
				limited = limited || jr.limited
			}
			if len(failures) > 0 {
				in := s.flakyContext(r.Context(), repo, run)
				in.Failures = diag.Refine(diag.RefineInput{Run: run, History: in.History, Failures: failures})
				failures = diag.Order(run, diag.MarkFlaky(in))
			}
			if failures != nil {
				res.Failures = failures
			}
		}
		res.Delivery = append(res.Delivery, s.deliveryIssues(r.Context(), src, repo, run)...)
	}
	res.Delivery = append(res.Delivery, diag.Inferred(run, s.suites(r.Context(), src, hasSrc, repo, run), s.now(), limited)...)
	res.Failures = s.markQuarantined(r.Context(), repo, res.Failures)
	res.Freshness = freshness(r.Context())
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (s *Handlers) suites(ctx context.Context, src diagSource, hasSrc bool, repo string, run model.Run) []model.CheckSuite {
	if !hasSrc || run.SHA == "" {
		return nil
	}
	suites, err := src.CheckSuites(ctx, repo, run.SHA)
	if err != nil {
		return nil
	}
	return suites
}

func (s *Handlers) deliveryIssues(ctx context.Context, src diagSource, repo string, run model.Run) []model.DeliveryIssue {
	issues, err := src.Deliveries(ctx, run.CreatedAt.Add(-deliveryLead), s.now())
	if err != nil {
		s.log.WarnContext(ctx, "deliveries failed", "repo", repo, "err", err.Error())
		return nil
	}
	return issues
}
