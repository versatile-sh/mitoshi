package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	defaultDiagTimeout = 10 * time.Second
	diagJobCap         = 12
	diagConcurrency    = 4
	diagMaxAttempts    = 4
	diagKnownHistory   = 10
	diagCacheCap       = 2048
	logSettles         = 2 * time.Minute
	readAgainAfter     = 30 * time.Second
)

type diagSource interface {
	JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error)
	Annotations(ctx context.Context, repo string, jobID int64) ([]model.Annotation, error)
}

type jobDiag struct {
	failures    []model.Failure
	annotations []model.Annotation
	early       bool
}

type runDiag struct {
	*model.Diagnosis
	until time.Time
}

type diagKey struct {
	ref model.RunRef
	rev string
}

type diagCache struct {
	mu    sync.Mutex
	runs  map[diagKey]runDiag
	jobs  map[int64]jobDiag
	known map[model.RunRef][]model.Failure
	runQ  []diagKey
	jobQ  []int64
	knowQ []model.RunRef
}

func evict[K comparable](q []K, limit int, drop func(K)) []K {
	for len(q) > limit {
		drop(q[0])
		q = q[1:]
	}
	return q
}

func (c *diagCache) run(k diagKey, now time.Time) (*model.Diagnosis, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.runs[k]
	return d.Diagnosis, ok && (d.until.IsZero() || now.Before(d.until))
}

func (c *diagCache) putRun(k diagKey, d runDiag) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.runs == nil {
		c.runs = map[diagKey]runDiag{}
	}
	if _, ok := c.runs[k]; !ok {
		c.runQ = append(c.runQ, k)
	}
	c.runs[k] = d
	c.runQ = evict(c.runQ, diagCacheCap, func(o diagKey) { delete(c.runs, o) })
}

func (c *diagCache) job(id int64) (jobDiag, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	j, ok := c.jobs[id]
	return j, ok
}

func (c *diagCache) putJob(id int64, j jobDiag) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.jobs == nil {
		c.jobs = map[int64]jobDiag{}
	}
	if _, ok := c.jobs[id]; !ok {
		c.jobQ = append(c.jobQ, id)
	}
	c.jobs[id] = j
	c.jobQ = evict(c.jobQ, diagCacheCap*diagJobCap, func(o int64) { delete(c.jobs, o) })
}

func (c *diagCache) knownFailures(ref model.RunRef) ([]model.Failure, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f, ok := c.known[ref]
	return f, ok
}

func (c *diagCache) putKnown(ref model.RunRef, f []model.Failure) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.known == nil {
		c.known = map[model.RunRef][]model.Failure{}
	}
	if _, ok := c.known[ref]; !ok {
		c.knowQ = append(c.knowQ, ref)
	}
	c.known[ref] = f
	c.knowQ = evict(c.knowQ, diagCacheCap, func(o model.RunRef) { delete(c.known, o) })
}

func isFailedConclusion(c model.Conclusion) bool {
	return c == model.ConclusionFailure || c == model.ConclusionTimedOut || c == model.ConclusionCancelled
}

func failedCompleted(run model.Run) []model.Job {
	var jobs []model.Job
	for _, j := range run.Jobs {
		if j.Status == model.StatusCompleted && isFailedConclusion(j.Conclusion) {
			jobs = append(jobs, j)
		}
	}
	if len(jobs) > diagJobCap {
		jobs = jobs[:diagJobCap]
	}
	return jobs
}

func revOf(jobs []model.Job) string {
	parts := make([]string, len(jobs))
	for i, j := range jobs {
		parts[i] = fmt.Sprintf("%d:%s", j.ID, j.Conclusion)
	}
	slices.Sort(parts)
	return strings.Join(parts, ",")
}

func (e *Engine) diagTimeout() time.Duration {
	if e.DiagTimeout > 0 {
		return e.DiagTimeout
	}
	return defaultDiagTimeout
}

func within(ctx context.Context, d time.Duration) (own context.Context, late func() bool, done context.CancelFunc) {
	if model.Patient(ctx) {
		return ctx, func() bool { return false }, func() {}
	}
	own, done = context.WithTimeout(ctx, d)
	return own, func() bool { return own.Err() != nil && ctx.Err() == nil }, done
}

func (e *Engine) diagnoseJob(ctx context.Context, src diagSource, repo string, job model.Job) (jobDiag, bool) {
	if j, ok := e.diags.job(job.ID); ok {
		return j, true
	}
	var anns []model.Annotation
	var annErr error
	var wg sync.WaitGroup
	ctx = model.WithEnded(ctx, job.CompletedAt)
	wg.Go(func() { anns, annErr = src.Annotations(ctx, repo, job.ID) })
	jl, logErr := src.JobLog(ctx, repo, job.ID, true)
	wg.Wait()
	in, early := diag.Input{Job: job, Annotations: anns}, false
	switch {
	case annErr != nil:
		return jobDiag{}, false
	case logErr == nil:
		in.Log = jl
	case errors.Is(logErr, model.ErrLogNotReady), errors.Is(logErr, model.ErrLogGone):
		early = job.CompletedAt != nil && e.now().Sub(*job.CompletedAt) < logSettles
	default:
		return jobDiag{}, false
	}
	out := jobDiag{failures: diag.Diagnose(in), annotations: anns, early: early}
	if !early {
		e.diags.putJob(job.ID, out)
	}
	return out, true
}

func (e *Engine) diagnoseJobs(ctx context.Context, src diagSource, repo string, jobs []model.Job) []jobDiag {
	results := make([]jobDiag, len(jobs))
	oks := make([]bool, len(jobs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, diagConcurrency)
	for i := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			results[i], oks[i] = e.diagnoseJob(ctx, src, repo, jobs[i])
		}(i)
	}
	wg.Wait()
	var kept []jobDiag
	for i, ok := range oks {
		if ok {
			kept = append(kept, results[i])
		}
	}
	return kept
}

func (e *Engine) laterAttempts(ctx context.Context, run model.Run) []model.Run {
	latest, err := e.Source.GetRun(ctx, run.Repo, run.ID, 0)
	if err != nil {
		return nil
	}
	var out []model.Run
	for a := run.Attempt + 1; a <= latest.Attempt && a <= run.Attempt+diagMaxAttempts; a++ {
		if a == latest.Attempt && len(latest.Jobs) > 0 {
			out = append(out, latest)
			continue
		}
		if r, err := e.Source.GetRun(ctx, run.Repo, run.ID, a); err == nil {
			out = append(out, r)
		}
	}
	return out
}

func (e *Engine) flakyInput(run model.Run, history, later []model.Run) diag.FlakyInput {
	in := diag.FlakyInput{Run: run, History: history, Attempts: later, KnownRuns: map[int64][]model.Failure{}}
	for _, r := range later {
		if fs, ok := e.diags.knownFailures(r.RunRef); ok {
			if in.AttemptFailures == nil {
				in.AttemptFailures = map[int][]model.Failure{}
			}
			in.AttemptFailures[r.Attempt] = fs
		}
	}
	seen := 0
	for _, h := range history {
		if seen >= diagKnownHistory {
			break
		}
		if h.Workflow != run.Workflow || h.ID == run.ID {
			continue
		}
		seen++
		if fs, ok := e.diags.knownFailures(h.RunRef); ok {
			in.KnownRuns[h.ID] = append(in.KnownRuns[h.ID], fs...)
		}
	}
	return in
}

func (e *Engine) withQuarantine(ctx context.Context, repo string, d *model.Diagnosis) *model.Diagnosis {
	q, ok := e.Store.(model.QuarantineStore)
	if !ok || d == nil || len(d.Failures) == 0 {
		return d
	}
	entries, err := q.ListQuarantine(ctx, repo)
	if err != nil || len(entries) == 0 {
		return d
	}
	out := *d
	out.Failures = diag.MarkQuarantined(d.Failures, model.ActiveQuarantine(entries, time.Now()))
	return &out
}

type failedJobs struct {
	key    diagKey
	known  *model.Diagnosis
	jobs   []jobDiag
	unread int
	late   bool
	later  []model.Run
}

func (e *Engine) readFailed(ctx context.Context, run model.Run, newest bool) failedJobs {
	src, ok := e.Source.(diagSource)
	if !ok {
		return failedJobs{}
	}
	jobs := failedCompleted(run)
	if len(jobs) == 0 {
		return failedJobs{}
	}
	got := failedJobs{key: diagKey{ref: run.RunRef, rev: revOf(jobs)}}
	if d, ok := e.diags.run(got.key, e.now()); ok {
		got.known = d
		return got
	}
	own, late, done := within(ctx, e.diagTimeout())
	defer done()
	var wg sync.WaitGroup
	if !newest {
		wg.Go(func() { got.later = e.laterAttempts(own, run) })
	}
	read := e.diagnoseJobs(own, src, run.Repo, jobs)
	wg.Wait()
	if own.Err() == nil {
		got.jobs, got.unread = read, len(jobs)-len(read)
	}
	got.late = late()
	return got
}

func (e *Engine) diagnosis(run model.Run, history []model.Run, got failedJobs) *model.Diagnosis {
	if got.known != nil || len(got.jobs) == 0 {
		return got.known
	}
	early := slices.ContainsFunc(got.jobs, func(j jobDiag) bool { return j.early })
	res := &model.Diagnosis{Failures: []model.Failure{}, Annotations: []model.Annotation{}, Delivery: []model.DeliveryIssue{}, Partial: got.unread > 0 || early}
	var failures []model.Failure
	for _, r := range got.jobs {
		failures = append(failures, r.failures...)
		res.Annotations = append(res.Annotations, r.annotations...)
	}
	if len(failures) > 0 {
		in := e.flakyInput(run, history, got.later)
		in.Failures = diag.Refine(diag.RefineInput{Run: run, History: history, Failures: failures})
		res.Failures = diag.Order(run, diag.MarkFlaky(in))
	}
	e.diags.putKnown(run.RunRef, res.Failures)
	switch {
	case early:
	case res.Partial:
		e.diags.putRun(got.key, runDiag{res, e.now().Add(readAgainAfter)})
	default:
		e.diags.putRun(got.key, runDiag{Diagnosis: res})
	}
	return res
}
