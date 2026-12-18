package github

import (
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

const timeoutCacheLimit = 256

type jobTimeout struct {
	id      string
	name    string
	minutes int
}

type timeoutCache struct {
	mu    sync.Mutex
	items map[string][]jobTimeout
	order []string
}

func newTimeoutCache() *timeoutCache {
	return &timeoutCache{items: make(map[string][]jobTimeout)}
}

func (c *timeoutCache) get(key string) ([]jobTimeout, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.items[key]
	return v, ok
}

func (c *timeoutCache) put(key string, v []jobTimeout) {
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

func (s *source) fetchTimeouts(ctx context.Context, run model.Run) ([]jobTimeout, error) {
	if run.WorkflowPath == "" || run.SHA == "" {
		return nil, errors.New("github: run has no workflow path or sha")
	}
	base, err := repoPath(run.Repo)
	if err != nil {
		return nil, err
	}
	p := base + "/contents/" + escapePath(run.WorkflowPath) + "?ref=" + url.QueryEscape(run.SHA)
	var out struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := s.c.GetJSON(ctx, p, &out); err != nil {
		return nil, err
	}
	if out.Encoding != "base64" {
		return nil, errors.New("github: unsupported content encoding")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.NewReplacer("\n", "", "\r", "").Replace(out.Content))
	if err != nil {
		return nil, errors.New("github: decoding workflow content failed")
	}
	return parseJobTimeouts(string(raw)), nil
}

func (s *source) applyTimeouts(ctx context.Context, r *model.Run) {
	if len(r.Jobs) == 0 || r.WorkflowPath == "" || r.SHA == "" {
		return
	}
	key := r.Repo + "\x00" + r.WorkflowPath + "\x00" + r.SHA
	defs, ok := s.tmo.get(key)
	if !ok {
		var err error
		defs, err = s.fetchTimeouts(ctx, *r)
		if err != nil {
			var api *APIError
			if !errors.As(err, &api) || api.Status != 404 {
				return
			}
			defs = nil
		}
		s.tmo.put(key, defs)
	}
	for i := range r.Jobs {
		if m := matchTimeout(defs, r.Jobs[i].Name); m > 0 {
			r.Jobs[i].TimeoutMinutes = m
		}
	}
}

func matchTimeout(defs []jobTimeout, jobName string) int {
	base := jobName
	if i := strings.Index(jobName, " ("); i > 0 && strings.HasSuffix(jobName, ")") {
		base = jobName[:i]
	}
	for _, d := range defs {
		if d.name == jobName || d.name == base {
			return d.minutes
		}
	}
	for _, d := range defs {
		if d.id == jobName || d.id == base {
			return d.minutes
		}
	}
	best, bestLen := 0, 0
	for _, d := range defs {
		pre, _, ok := strings.Cut(d.name, "${{")
		if !ok || strings.TrimSpace(pre) == "" {
			continue
		}
		if strings.HasPrefix(jobName, pre) && len(pre) > bestLen {
			best, bestLen = d.minutes, len(pre)
		}
	}
	return best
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

func parseJobTimeouts(src string) []jobTimeout {
	var out []jobTimeout
	lines := strings.Split(src, "\n")
	inJobs := false
	jobsIndent, idIndent, keyIndent := -1, -1, -1
	var cur *jobTimeout
	reusable := false
	flush := func() {
		if cur != nil && !reusable && cur.minutes > 0 {
			out = append(out, *cur)
		}
		cur = nil
		reusable = false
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
			cur = &jobTimeout{id: id}
			keyIndent = -1
			continue
		}
		if cur == nil {
			continue
		}
		if keyIndent < 0 {
			keyIndent = ind
		}
		if ind != keyIndent {
			continue
		}
		k, v, ok := strings.Cut(t, ":")
		if !ok {
			continue
		}
		v = yamlScalar(v)
		switch k {
		case "name":
			cur.name = v
		case "uses":
			reusable = true
		case "timeout-minutes":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cur.minutes = n
			}
		}
	}
	flush()
	return out
}
