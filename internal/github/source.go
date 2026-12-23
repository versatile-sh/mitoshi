package github

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	defaultLimit    = 30
	maxLimit        = 100
	maxHistory      = 20
	earlierAtOnce   = 8
	historyPatience = 20 * time.Second
	countGap        = 5 * time.Minute
)

type source struct {
	c       *Client
	now     func() time.Time
	tmo     *timeoutCache
	txt     textCache
	runners runnerCache
	pages   sync.Map
}

// NewSource returns the model.Source for GitHub backed by c.
func NewSource(c *Client) model.Source { return &source{c: c, now: time.Now, tmo: newTimeoutCache()} }

func (s *source) Provider() string { return "github" }

func repoPath(repo string) (string, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return "", errors.New("github: repo must be owner/name")
	}
	return "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name), nil
}

func (s *source) listRaw(ctx context.Context, repo, workflow string, q url.Values) ([]wireRun, error) {
	base, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	p := base + "/actions/runs"
	if workflow != "" {
		p = base + "/actions/workflows/" + url.PathEscape(workflow) + "/runs"
	}
	var out struct {
		Runs []wireRun `json:"workflow_runs"`
	}
	if err := s.c.GetJSON(ctx, p+"?"+q.Encode(), &out); err != nil {
		return nil, err
	}
	return out.Runs, nil
}

func (s *source) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	limit := opt.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	q := url.Values{"per_page": {strconv.Itoa(limit)}}
	if opt.Branch != "" {
		q.Set("branch", opt.Branch)
	}
	if opt.Status != "" {
		q.Set("status", opt.Status)
	}
	raw, err := s.listRaw(ctx, repo, opt.Workflow, q)
	if err != nil {
		return nil, err
	}
	observed := s.now()
	runs := make([]model.Run, 0, len(raw))
	for _, w := range raw {
		r := convertRun(w, observed)
		r.Repo = repo
		runs = append(runs, r)
	}
	return runs, nil
}

// HasWorkflows reports whether the repository defines any Actions workflow, in one one-item request that GitHub answers 304 while nothing changed.
func (s *source) HasWorkflows(ctx context.Context, repo string) (bool, error) {
	base, err := repoPath(repo)
	if err != nil {
		return false, err
	}
	var out struct {
		Total int `json:"total_count"`
	}
	if err := s.c.GetJSON(ctx, base+"/actions/workflows?per_page=1", &out); err != nil {
		return false, err
	}
	return out.Total > 0, nil
}

// PushedAt reads when the repository last received a push, in one request that GitHub answers 304 while nothing changed.
func (s *source) PushedAt(ctx context.Context, repo string) (time.Time, error) {
	base, err := repoPath(repo)
	if err != nil {
		return time.Time{}, err
	}
	var out struct {
		PushedAt time.Time `json:"pushed_at"`
	}
	if err := s.c.GetJSON(ctx, base, &out); err != nil {
		return time.Time{}, err
	}
	return out.PushedAt, nil
}

func (s *source) total(ctx context.Context, repo string, q url.Values) (int, error) {
	base, err := repoPath(repo)
	if err != nil {
		return 0, err
	}
	q.Set("per_page", "1")
	var out struct {
		Total int `json:"total_count"`
	}
	if err := s.c.GetJSON(ctx, base+"/actions/runs?"+q.Encode(), &out); err != nil {
		return 0, err
	}
	return out.Total, nil
}

// CountRuns reads total_count of the runs created at or after since, plus the failed and timed-out ones, in three one-run requests sent together that GitHub answers 304 while nothing changed.
// GitHub stops counting at 1000 runs for a created filter; the count of a span such as the last 24 hours is kept under the length of the span, which stays while its start moves.
func (s *source) CountRuns(ctx context.Context, repo string, since time.Time) (model.RunCount, error) {
	span := s.c.now().Sub(since).Truncate(countGap)
	return keep(ctx, s.c, kept[model.RunCount]{key: "run-counts|" + strings.ToLower(repo) + "|" + span.String(), repo: repo, every: countGap, ask: func(ctx context.Context) (model.RunCount, error) {
		return s.countRuns(ctx, repo, since)
	}})
}

func (s *source) countRuns(ctx context.Context, repo string, since time.Time) (model.RunCount, error) {
	created := ">=" + since.UTC().Format(time.RFC3339)
	asks := []url.Values{
		{"created": {created}},
		{"created": {created}, "status": {"failure"}},
		{"created": {created}, "status": {"timed_out"}},
	}
	counts, errs := make([]int, len(asks)), make([]error, len(asks))
	var wg sync.WaitGroup
	for i, q := range asks {
		wg.Go(func() { counts[i], errs[i] = s.total(ctx, repo, q) })
	}
	wg.Wait()
	if err := cmp.Or(errs...); err != nil {
		return model.RunCount{}, err
	}
	return model.RunCount{Total: counts[0], Failed: counts[1] + counts[2]}, nil
}

func aborts(ctx context.Context, err error) bool {
	var rl *RateLimitError
	return errors.As(err, &rl) || ctx.Err() != nil
}

func (s *source) withJobs(ctx context.Context, run model.Run) (model.Run, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	setDefs := s.askDefs(ctx, run)
	raw, err := s.jobs(ctx, run.Repo, run.WorkflowPath, run.ID, run.Attempt)
	if err != nil {
		return model.Run{}, err
	}
	run.Jobs, run.ObservedAt = nil, s.now()
	if err := attachJobs(&run, raw); err != nil {
		return model.Run{}, err
	}
	setDefs(&run)
	return run, nil
}

func (s *source) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	run, listed := listedRun(ctx, repo, id, attempt)
	if !listed {
		run, listed = s.runAsListed(ctx, repo, id, attempt)
	}
	if listed {
		return s.withJobs(ctx, run)
	}
	base, err := repoPath(repo)
	if err != nil {
		return model.Run{}, err
	}
	p := base + "/actions/runs/" + strconv.FormatInt(id, 10)
	if attempt > 0 {
		p += "/attempts/" + strconv.Itoa(attempt)
	}
	var runRaw json.RawMessage
	if err := s.c.GetJSON(ctx, p, &runRaw); err != nil {
		return model.Run{}, err
	}
	var w wireRun
	if err := json.Unmarshal(runRaw, &w); err != nil {
		return model.Run{}, errors.New("github: decoding run failed")
	}
	if w.RunAttempt == 0 {
		w.RunAttempt = 1
	}
	if ctx.Value(noJobsKey{}) != nil {
		run := convertRun(w, s.now())
		run.Repo = repo
		return run, nil
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	setDefs := s.askDefs(ctx, model.Run{RunRef: model.RunRef{Repo: repo}, WorkflowPath: w.workflowPath(), SHA: w.HeadSHA})
	jobs, err := s.jobs(ctx, repo, w.workflowPath(), id, w.RunAttempt)
	if err != nil {
		return model.Run{}, err
	}
	r, err := ConvertRun(runRaw, jobs, s.now())
	if err != nil {
		return model.Run{}, err
	}
	r.Repo = repo
	setDefs(&r)
	return r, nil
}

// History reads the jobs of up to n earlier green runs of the workflow of run on its branch, a few runs at a time.
// It starts no other run after historyPatience, unless ctx is patient: a PartialError then says how many it read.
func (s *source) History(ctx context.Context, run model.Run, n int) ([]model.Run, error) {
	if n <= 0 {
		return nil, nil
	}
	if n > maxHistory {
		n = maxHistory
	}
	wf := workflowFile(run.WorkflowPath)
	if run.WorkflowPath == "" || wf == "." {
		return nil, errors.New("github: run has no workflow path")
	}
	ctx = quietAfter(ctx, run)
	q := url.Values{"per_page": {strconv.Itoa(min(maxLimit, n*2+2))}, "status": {"success"}}
	if run.Branch != "" {
		q.Set("branch", run.Branch)
	}
	raw, err := s.listRaw(ctx, run.Repo, wf, q)
	if err != nil {
		return nil, err
	}
	raw = slices.DeleteFunc(raw, func(w wireRun) bool { return w.ID == run.ID || !w.CreatedAt.Before(run.CreatedAt) })
	want, late := min(n, len(raw)), (<-chan time.Time)(nil)
	if !model.Patient(ctx) {
		late = time.After(historyPatience)
	}
	out, skipped := make([]model.Run, 0, want), 0
	for len(out) < n && len(raw) > 0 {
		select {
		case <-late:
			return out, &model.PartialError{Reason: fmt.Sprintf("%d of %d earlier runs read in %d s", len(out), want, int(historyPatience.Seconds())), Late: true}
		default:
		}
		batch := raw[:min(s.earlierAtOnce(run), n-len(out), len(raw))]
		raw = raw[len(batch):]
		runs, errs := s.earlierRuns(ctx, run, batch)
		for i, err := range errs {
			switch {
			case err == nil:
				out = append(out, runs[i])
			case aborts(ctx, err):
				return nil, err
			default:
				skipped++
			}
		}
	}
	if skipped > 0 {
		return out, &model.PartialError{Reason: strconv.Itoa(skipped) + " earlier runs unavailable"}
	}
	return out, nil
}

func (s *source) earlierAtOnce(run model.Run) int {
	if s.knownPages(workflowKey(run.Repo, run.WorkflowPath)) > 1 {
		return 1
	}
	return earlierAtOnce
}

func (s *source) earlierRuns(ctx context.Context, run model.Run, raw []wireRun) ([]model.Run, []error) {
	runs, errs := make([]model.Run, len(raw)), make([]error, len(raw))
	observed := s.now()
	var wg sync.WaitGroup
	for i, w := range raw {
		wg.Go(func() {
			jobs, err := s.jobs(ctx, run.Repo, run.WorkflowPath, w.ID, max(w.RunAttempt, 1))
			if err != nil {
				errs[i] = err
				return
			}
			runs[i] = convertRun(w, observed)
			runs[i].Repo = run.Repo
			errs[i] = attachJobs(&runs[i], jobs)
		})
	}
	wg.Wait()
	return runs, errs
}
