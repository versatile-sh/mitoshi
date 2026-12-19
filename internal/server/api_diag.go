package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxDiagJobs     = 12
	diagConcurrency = 4
	maxAttempts     = 4
	historyRuns     = 20
	deliveryLead    = 2 * time.Minute
)

type diagSource interface {
	JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error)
	Annotations(ctx context.Context, repo string, jobID int64) ([]model.Annotation, error)
	CheckSuites(ctx context.Context, repo, sha string) ([]model.CheckSuite, error)
	Deliveries(ctx context.Context, from, to time.Time) ([]model.DeliveryIssue, error)
}

type rateLimited interface{ RateLimitReset() time.Time }

func (s *Server) diagSource(repo string) (diagSource, bool) {
	src := s.deps.Source
	if m, ok := src.(sourceMux); ok {
		src = m.pick(repo)
	}
	d, ok := src.(diagSource)
	return d, ok
}

func requestID(w http.ResponseWriter, r *http.Request) string {
	if id := w.Header().Get("X-Request-Id"); id != "" {
		return id
	}
	id := r.Header.Get("X-Request-Id")
	if id == "" || len(id) > 64 || strings.ContainsAny(id, "\r\n ") {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		id = hex.EncodeToString(b)
	}
	w.Header().Set("X-Request-Id", id)
	return id
}

func diagProblem(w http.ResponseWriter, r *http.Request, status int, code, title, detail string, retryAfter int) {
	p := model.NewProblem(status, code, detail, r.URL.Path, requestID(w, r))
	p.Title = title
	if retryAfter > 0 {
		p.RetryAfterS = retryAfter
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	}
	w.Header().Set("Content-Type", problemType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}

func (s *Server) retryAfter(err error) int {
	var rl rateLimited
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

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	jobID, err := strconv.ParseInt(q.Get("job"), 10, 64)
	if err != nil || jobID <= 0 {
		diagProblem(w, r, http.StatusBadRequest, "bad_request", "Invalid job", "job must be a positive job id", 0)
		return
	}
	step := 0
	if v := q.Get("step"); v != "" {
		if step, err = strconv.Atoi(v); err != nil || step <= 0 {
			diagProblem(w, r, http.StatusBadRequest, "bad_request", "Invalid step", "step must be a positive step number", 0)
			return
		}
	}
	v, ok := s.viewWith(w, r, problemFail, ActionReadRuns, ActionExport)
	if !ok {
		return
	}
	repo := q.Get("repo")
	job, found := findJob(v.Run, jobID)
	if !found {
		diagProblem(w, r, http.StatusNotFound, "not_found", "Job not found", "this run has no such job", 0)
		return
	}
	jl, fromStore := s.storedJobLog(r.Context(), v.Run, job)
	if !fromStore {
		src, ok := s.diagSource(repo)
		if !ok {
			diagProblem(w, r, http.StatusNotFound, "not_found", "Logs unavailable", "this source does not serve job logs", 0)
			return
		}
		jl, err = src.JobLog(r.Context(), repo, job.ID, job.Status == model.StatusCompleted)
		switch {
		case errors.Is(err, model.ErrLogNotReady):
			diagProblem(w, r, http.StatusConflict, "not_ready", "Log not ready", "GitHub serves the log after the job completes; use the step status while it runs", 0)
			return
		case errors.Is(err, model.ErrLogGone):
			diagProblem(w, r, http.StatusNotFound, "not_found", "Log not found", "the log expired or was never produced", 0)
			return
		case err != nil:
			s.log.WarnContext(r.Context(), "job log failed", "repo", repo, "job", job.ID, "err", err.Error())
			if ra := s.retryAfter(err); ra > 0 {
				diagProblem(w, r, http.StatusTooManyRequests, "rate_limited", "GitHub rate limit", "the GitHub API budget is exhausted", ra)
				return
			}
			diagProblem(w, r, http.StatusBadGateway, "upstream_unavailable", "Log unavailable", "GitHub did not return the log", 0)
			return
		}
		s.deps.Platform.StoreLater(v.Run, job, jl)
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
			diagProblem(w, r, http.StatusNotFound, "not_found", "Step not in log", "the log has no output for this step", 0)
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

func (s *Server) diagnoseJob(ctx context.Context, src diagSource, repo string, job model.Job) jobDiag {
	var out jobDiag
	in := diag.Input{Job: job}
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

func (s *Server) flakyContext(ctx context.Context, repo string, run model.Run) diag.FlakyInput {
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

func (s *Server) handleDiagnosis(w http.ResponseWriter, r *http.Request) {
	v, ok := s.viewWith(w, r, problemFail, ActionReadRuns)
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
				failures = diag.MarkFlaky(in)
			}
			if failures != nil {
				res.Failures = failures
			}
		}
		res.Delivery = append(res.Delivery, s.deliveryIssues(r.Context(), src, repo, run)...)
	}
	res.Delivery = append(res.Delivery, diag.Inferred(run, s.suites(r.Context(), src, hasSrc, repo, run), s.now(), limited)...)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) suites(ctx context.Context, src diagSource, hasSrc bool, repo string, run model.Run) []model.CheckSuite {
	if !hasSrc || run.SHA == "" {
		return nil
	}
	suites, err := src.CheckSuites(ctx, repo, run.SHA)
	if err != nil {
		return nil
	}
	return suites
}

func (s *Server) deliveryIssues(ctx context.Context, src diagSource, repo string, run model.Run) []model.DeliveryIssue {
	issues, err := src.Deliveries(ctx, run.CreatedAt.Add(-deliveryLead), s.now())
	if err != nil {
		s.log.WarnContext(ctx, "deliveries failed", "repo", repo, "err", err.Error())
		return nil
	}
	return issues
}
