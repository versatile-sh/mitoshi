package github

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	defaultLimit     = 30
	maxLimit         = 100
	maxHistory       = 20
	jobsPerPage      = 100
	fewerJobsPerPage = 30
)

type source struct {
	c       *Client
	now     func() time.Time
	tmo     *timeoutCache
	txt     textCache
	runners runnerCache
	heavy   sync.Map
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
// GitHub stops counting at 1000 runs for a created filter.
func (s *source) CountRuns(ctx context.Context, repo string, since time.Time) (model.RunCount, error) {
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

type jobsPage struct {
	Total int               `json:"total_count"`
	Jobs  []json.RawMessage `json:"jobs"`
}

// jobs returns every job of an attempt. GitHub gives up on a page that takes it 10 s, as 100 jobs with many steps can;
// such a repository is asked for smaller pages, at once for the runs that follow.
func (s *source) jobs(ctx context.Context, repo string, id int64, attempt int) ([]byte, error) {
	base, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	path := base + "/actions/runs/" + strconv.FormatInt(id, 10) + "/attempts/" + strconv.Itoa(attempt) + "/jobs?per_page="
	var all []json.RawMessage
	_, heavy := s.heavy.Load(repo)
	if !heavy {
		all, err = s.jobPages(ctx, path+strconv.Itoa(jobsPerPage))
	}
	if heavy || gaveUp(err) {
		if all, err = s.smallJobPages(ctx, path+strconv.Itoa(fewerJobsPerPage)); err == nil {
			s.heavy.Store(repo, struct{}{})
		}
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Jobs []json.RawMessage `json:"jobs"`
	}{all})
}

func gaveUp(err error) bool {
	var api *APIError
	return errors.As(err, &api) && (api.Status == http.StatusBadGateway || api.Status == http.StatusGatewayTimeout)
}

func (s *source) jobPages(ctx context.Context, path string) ([]json.RawMessage, error) {
	var all []json.RawMessage
	err := s.c.GetPages(ctx, path, func(body []byte) error {
		var page jobsPage
		if err := json.Unmarshal(body, &page); err != nil {
			return errors.New("github: decoding jobs failed")
		}
		all = append(all, page.Jobs...)
		return nil
	})
	return all, err
}

func (s *source) smallJobPages(ctx context.Context, path string) ([]json.RawMessage, error) {
	var first jobsPage
	if err := s.c.GetJSON(ctx, path, &first); err != nil {
		return nil, err
	}
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	pages := make([][]json.RawMessage, 1+max(0, min((first.Total-1)/fewerJobsPerPage, maxPages)))
	pages[0] = first.Jobs
	var wg sync.WaitGroup
	for i := 1; i < len(pages); i++ {
		wg.Go(func() {
			var page jobsPage
			if err := s.c.GetJSON(ctx, path+"&page="+strconv.Itoa(i+1), &page); err != nil {
				stop(err)
			}
			pages[i] = page.Jobs
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return slices.Concat(pages...), nil
}

func aborts(ctx context.Context, err error) bool {
	var rl *RateLimitError
	return errors.As(err, &rl) || ctx.Err() != nil
}

func (s *source) withJobs(ctx context.Context, run model.Run) (model.Run, error) {
	raw, err := s.jobs(ctx, run.Repo, run.ID, run.Attempt)
	if err != nil {
		return model.Run{}, err
	}
	run.Jobs, run.ObservedAt = nil, s.now()
	if err := attachJobs(&run, raw); err != nil {
		return model.Run{}, err
	}
	s.applyTimeouts(ctx, &run)
	return run, nil
}

func (s *source) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	if run, ok := listedRun(ctx, repo, id, attempt); ok {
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
	jobs, err := s.jobs(ctx, repo, id, w.RunAttempt)
	if err != nil {
		return model.Run{}, err
	}
	r, err := ConvertRun(runRaw, jobs, s.now())
	if err != nil {
		return model.Run{}, err
	}
	r.Repo = repo
	s.applyTimeouts(ctx, &r)
	return r, nil
}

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
	q := url.Values{"per_page": {strconv.Itoa(min(maxLimit, n*2+2))}, "status": {"success"}}
	if run.Branch != "" {
		q.Set("branch", run.Branch)
	}
	raw, err := s.listRaw(ctx, run.Repo, wf, q)
	if err != nil {
		return nil, err
	}
	observed := s.now()
	var out []model.Run
	skipped := 0
	for _, w := range raw {
		if len(out) >= n {
			break
		}
		if w.ID == run.ID || !w.CreatedAt.Before(run.CreatedAt) {
			continue
		}
		attempt := w.RunAttempt
		if attempt == 0 {
			attempt = 1
		}
		jobs, err := s.jobs(ctx, run.Repo, w.ID, attempt)
		if err != nil {
			if aborts(ctx, err) {
				return nil, err
			}
			skipped++
			continue
		}
		r := convertRun(w, observed)
		r.Repo = run.Repo
		if err := attachJobs(&r, jobs); err != nil {
			skipped++
			continue
		}
		out = append(out, r)
	}
	if skipped > 0 {
		return out, &model.PartialError{Reason: strconv.Itoa(skipped) + " earlier runs unavailable"}
	}
	return out, nil
}
