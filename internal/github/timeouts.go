package github

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const timeoutCacheLimit = 256

type jobDef = model.WorkflowJob

type timeoutCache struct {
	mu    sync.Mutex
	items map[string][]jobDef
	order []string
}

func newTimeoutCache() *timeoutCache {
	return &timeoutCache{items: make(map[string][]jobDef)}
}

func (c *timeoutCache) get(key string) ([]jobDef, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.items[key]
	return v, ok
}

func (c *timeoutCache) put(key string, v []jobDef) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.items[key]; !ok {
		if len(c.order) >= timeoutCacheLimit {
			delete(c.items, c.order[0])
			c.order = c.order[1:]
		}
		c.order = append(c.order, key)
	}
	c.items[key] = v
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

func (s *source) fetchDefs(ctx context.Context, run model.Run) ([]jobDef, error) {
	raw, err := s.fetchRaw(ctx, run)
	if err != nil {
		return nil, err
	}
	return parseJobDefs(raw), nil
}

func (s *source) fetchRaw(ctx context.Context, run model.Run) (string, error) {
	if run.WorkflowPath == "" || run.SHA == "" {
		return "", errors.New("github: run has no workflow path or sha")
	}
	base, err := repoPath(run.Repo)
	if err != nil {
		return "", err
	}
	p := base + "/contents/" + escapePath(run.WorkflowPath) + "?ref=" + url.QueryEscape(run.SHA)
	var out struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := s.c.GetJSON(ctx, p, &out); err != nil {
		return "", err
	}
	if out.Encoding != "base64" {
		return "", errors.New("github: unsupported content encoding")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.NewReplacer("\n", "", "\r", "").Replace(out.Content))
	if err != nil {
		return "", errors.New("github: decoding workflow content failed")
	}
	return string(raw), nil
}

func (s *source) defs(ctx context.Context, run model.Run) ([]jobDef, error) {
	if run.WorkflowPath == "" || run.SHA == "" {
		return nil, errors.New("github: run has no workflow path or sha")
	}
	key := run.Repo + "\x00" + run.WorkflowPath + "\x00" + run.SHA
	if defs, ok := s.tmo.get(key); ok {
		return defs, nil
	}
	defs, err := s.fetchDefs(ctx, run)
	if err != nil {
		var api *APIError
		if !errors.As(err, &api) || api.Status != 404 {
			return nil, err
		}
		defs = nil
	}
	s.tmo.put(key, defs)
	return defs, nil
}

type noDefsKey struct{}

// WithoutDefs makes GetRun under ctx skip the workflow file fetch that fills job timeouts and needs, for callers that only read job counts.
func WithoutDefs(ctx context.Context) context.Context {
	return context.WithValue(ctx, noDefsKey{}, true)
}

type noJobsKey struct{}

// WithoutJobs makes GetRun under ctx ask GitHub for the run only: one request, and no jobs in the answer.
func WithoutJobs(ctx context.Context) context.Context {
	return context.WithValue(ctx, noJobsKey{}, true)
}

type listedKey struct{}

// WithListed tells GetRun under ctx that run was just listed, so it asks GitHub only for its jobs.
func WithListed(ctx context.Context, run model.Run) context.Context {
	return context.WithValue(ctx, listedKey{}, run)
}

func listedRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, bool) {
	run, ok := ctx.Value(listedKey{}).(model.Run)
	return run, ok && run.Repo == repo && run.ID == id && run.Attempt == attempt && attempt > 0
}

type asListedKey struct{}

// AsListed lets GetRun under ctx take a finished first attempt from the stored list that named it, so that GitHub is asked only for its jobs.
// It is for reports over many runs: the times that the run itself tells can differ by a second.
func AsListed(ctx context.Context) context.Context {
	return context.WithValue(ctx, asListedKey{}, true)
}

func (s *source) runAsListed(ctx context.Context, repo string, id int64, attempt int) (model.Run, bool) {
	if ctx.Value(asListedKey{}) == nil || attempt != 1 {
		return model.Run{}, false
	}
	w, ok := s.c.toldByList(ctx, repo, id)
	run := convertRun(w, s.now())
	run.Repo = repo
	return run, ok
}

func (s *source) askDefs(ctx context.Context, run model.Run) func(*model.Run) {
	if ctx.Value(noDefsKey{}) != nil {
		return func(*model.Run) {}
	}
	answer := make(chan []jobDef, 1)
	go func() {
		defs, _ := s.defs(ctx, run)
		answer <- defs
	}()
	return func(r *model.Run) {
		defs := <-answer
		timed := timedDefs(defs)
		for i := range r.Jobs {
			if m := matchTimeout(timed, r.Jobs[i].Name); m > 0 {
				r.Jobs[i].TimeoutMinutes = m
			}
		}
		setNeeds(defs, r.Jobs)
	}
}

func setNeeds(defs []jobDef, jobs []model.Job) {
	own := make([]*jobDef, len(jobs))
	named := map[string][]string{}
	for i, j := range jobs {
		d := model.MatchWorkflowJob(defs, j.Name)
		if d == nil {
			continue
		}
		own[i] = d
		if n := cmp.Or(j.Group, j.Name); !slices.Contains(named[d.ID], n) {
			named[d.ID] = append(named[d.ID], n)
		}
	}
	needs := map[string][]string{}
	for i, d := range own {
		if d == nil || len(d.Needs) == 0 {
			continue
		}
		if _, ok := needs[d.ID]; !ok {
			for _, id := range d.Needs {
				if names := named[id]; len(names) > 0 {
					needs[d.ID] = append(needs[d.ID], names...)
				} else {
					needs[d.ID] = append(needs[d.ID], id)
				}
			}
		}
		jobs[i].Needs = needs[d.ID]
	}
}

func timedDefs(defs []jobDef) []jobDef {
	var out []jobDef
	for _, d := range defs {
		if !d.Reusable && d.TimeoutMinutes > 0 {
			out = append(out, d)
		}
	}
	return out
}

func matchTimeout(defs []jobDef, jobName string) int {
	if d := model.MatchWorkflowJob(defs, jobName); d != nil {
		return d.TimeoutMinutes
	}
	return 0
}

func yamlScalar(v string) string {
	v = strings.TrimSpace(v)
	if i := strings.Index(v, " #"); i >= 0 && (v == "" || (v[0] != '"' && v[0] != '\'')) {
		v = strings.TrimSpace(v[:i])
	}
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}

func lineIndent(l string) (int, string) {
	t := strings.TrimLeft(l, " ")
	return len(l) - len(t), strings.TrimRight(t, " \t\r")
}

func parseJobTimeouts(src string) []jobDef { return timedDefs(parseJobDefs(src)) }

func parseNeedsList(v string) []string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && v[0] == '[' && strings.HasSuffix(v, "]") {
		v = v[1 : len(v)-1]
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = yamlScalar(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseJobDefs(src string) []jobDef {
	var out []jobDef
	lines := strings.Split(src, "\n")
	inJobs := false
	jobsIndent, idIndent, keyIndent := -1, -1, -1
	var cur *jobDef
	inNeeds := false
	flush := func() {
		if cur != nil {
			out = append(out, *cur)
		}
		cur = nil
		inNeeds = false
	}
	for _, l := range lines {
		ind, t := lineIndent(l)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if !inJobs {
			if ind == 0 && t == "jobs:" {
				inJobs, jobsIndent = true, 0
			}
			continue
		}
		if ind <= jobsIndent {
			flush()
			inJobs = ind == 0 && t == "jobs:"
			continue
		}
		if idIndent < 0 {
			idIndent = ind
		}
		if ind == idIndent {
			flush()
			id, _, ok := strings.Cut(t, ":")
			if !ok {
				continue
			}
			id = yamlScalar(id)
			cur = &jobDef{ID: id}
			keyIndent = -1
			continue
		}
		if cur == nil {
			continue
		}
		if keyIndent < 0 {
			keyIndent = ind
		}
		if inNeeds && (ind > keyIndent || strings.HasPrefix(t, "- ")) {
			if item, ok := strings.CutPrefix(t, "- "); ok {
				if n := yamlScalar(item); n != "" {
					cur.Needs = append(cur.Needs, n)
				}
			}
			continue
		}
		if ind != keyIndent {
			continue
		}
		inNeeds = false
		k, v, ok := strings.Cut(t, ":")
		if !ok {
			continue
		}
		raw := v
		v = yamlScalar(v)
		switch k {
		case "name":
			cur.Name = v
		case "uses":
			cur.Reusable = true
		case "needs":
			if strings.TrimSpace(raw) == "" {
				inNeeds = true
			} else {
				cur.Needs = append(cur.Needs, parseNeedsList(yamlScalar(raw))...)
			}
		case "timeout-minutes":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cur.TimeoutMinutes = n
			}
		}
	}
	flush()
	return out
}
