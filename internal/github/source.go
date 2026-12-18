package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

const (
	defaultLimit = 30
	maxLimit     = 100
	maxHistory   = 20
)

type source struct {
	c   *Client
	now func() time.Time
	tmo *timeoutCache
	txt textCache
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

func (s *source) jobs(ctx context.Context, repo string, id int64, attempt int) ([]byte, error) {
	base, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	p := base + "/actions/runs/" + strconv.FormatInt(id, 10) + "/attempts/" + strconv.Itoa(attempt) + "/jobs?per_page=100"
	var all []json.RawMessage
	err = s.c.GetPages(ctx, p, func(body []byte) error {
		var page struct {
			Jobs []json.RawMessage `json:"jobs"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return errors.New("github: decoding jobs failed")
		}
		all = append(all, page.Jobs...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Jobs []json.RawMessage `json:"jobs"`
	}{all})
}

func (s *source) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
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
			return nil, err
		}
		r := convertRun(w, observed)
		r.Repo = run.Repo
		if err := attachJobs(&r, jobs); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}
