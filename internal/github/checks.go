package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	requiredTTL   = 5 * time.Minute
	requiredFail  = 30 * time.Second
	requiredCap   = 512
	samplerPrefix = "mitoshi sampler"
)

var (
	shaPattern = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
	jobURL     = regexp.MustCompile(`/actions/runs/(\d+)/job/(\d+)`)
)

type wireCheck struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	Conclusion  string     `json:"conclusion"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
	HTMLURL     string     `json:"html_url"`
	DetailsURL  string     `json:"details_url"`
	App         struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	} `json:"app"`
	Output struct {
		AnnotationsCount int `json:"annotations_count"`
	} `json:"output"`
}

func normalizeCheckStatus(s string) model.Status {
	switch s {
	case "completed":
		return model.StatusCompleted
	case "in_progress":
		return model.StatusInProgress
	case "waiting":
		return model.StatusWaiting
	case "pending":
		return model.StatusPending
	}
	return model.StatusQueued
}

func convertChecks(list []wireCheck, now time.Time) (out []model.Check) {
	for _, w := range list {
		if !strings.HasPrefix(w.Name, samplerPrefix) {
			out = append(out, convertCheck(w, now))
		}
	}
	return out
}

func convertCheck(w wireCheck, now time.Time) model.Check {
	c := model.Check{
		ID: w.ID, Name: w.Name, App: w.App.Name, Status: normalizeCheckStatus(w.Status),
		Conclusion: model.Conclusion(w.Conclusion), StartedAt: w.StartedAt, CompletedAt: w.CompletedAt,
		URL: w.HTMLURL, AnnotationsCount: w.Output.AnnotationsCount,
	}
	if c.App == "" {
		c.App = w.App.Slug
	}
	if c.URL == "" {
		c.URL = w.DetailsURL
	}
	if m := jobURL.FindStringSubmatch(c.URL); m != nil {
		c.RunID, _ = strconv.ParseInt(m[1], 10, 64)
		c.JobID, _ = strconv.ParseInt(m[2], 10, 64)
	}
	c.DurationS = tookS(c.Status, w.StartedAt, w.CompletedAt, now)
	return c
}

func tookS(status model.Status, from, to *time.Time, now time.Time) float64 {
	if from == nil || status.Stage() == 0 {
		return 0
	}
	end := now
	if to != nil {
		end = *to
	}
	return max(end.Sub(*from).Seconds(), 0)
}

func checksPath(repo, sha string) (string, error) {
	if !shaPattern.MatchString(sha) {
		return "", errors.New("github: invalid commit sha")
	}
	root, err := repoPath(repo)
	return root + "/commits/" + url.PathEscape(sha) + "/check-runs?per_page=100", err
}

func (p *prSource) required(ctx context.Context, repo, branch string) []string {
	root, err := repoPath(repo)
	if err != nil || branch == "" {
		return nil
	}
	key := strings.ToLower(repo) + "|" + branch
	if p.failedLately(key) {
		return nil
	}
	names, err := keep(ctx, p.c, kept[[]string]{key: "required|" + key, repo: repo, every: requiredTTL, young: true, ask: func(ctx context.Context) ([]string, error) {
		return p.readRequired(ctx, root, branch)
	}})
	if err != nil {
		if ctx.Err() == nil {
			p.rememberFailure(key)
		}
		return nil
	}
	return names
}

func (p *prSource) readRequired(ctx context.Context, root, branch string) ([]string, error) {
	var doc struct {
		Contexts []string `json:"contexts"`
		Checks   []struct {
			Context string `json:"context"`
		} `json:"checks"`
	}
	err := p.c.GetJSON(ctx, root+"/branches/"+escapePath(branch)+"/protection/required_status_checks", &doc)
	var api *APIError
	switch {
	case errors.As(err, &api) && (api.Status == http.StatusForbidden || api.Status == http.StatusNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	}
	names := append([]string(nil), doc.Contexts...)
	for _, c := range doc.Checks {
		names = append(names, c.Context)
	}
	return names, nil
}

func (p *prSource) failedLately(key string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.now().Before(p.noAnswer[key])
}

func (p *prSource) rememberFailure(key string) {
	now := p.now()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.noAnswer) >= requiredCap {
		clear(p.noAnswer)
	}
	p.noAnswer[key] = now.Add(requiredFail)
}

func (p *prSource) checkRuns(ctx context.Context, repo, sha string) ([]model.Check, error) {
	path, err := checksPath(repo, sha)
	if err != nil {
		return nil, err
	}
	out := []model.Check{}
	now := p.now()
	err = p.c.GetPages(ctx, path, func(body []byte) error {
		var page struct {
			CheckRuns []wireCheck `json:"check_runs"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return errors.New("github: decoding check runs failed")
		}
		out = append(out, convertChecks(page.CheckRuns, now)...)
		return nil
	})
	return out, err
}

func (p *prSource) Checks(ctx context.Context, repo, sha, base string) ([]model.Check, error) {
	out, err := p.checkRuns(ctx, repo, sha)
	if err != nil {
		return nil, err
	}
	out = checksWith(out, p.c.known(ctx, repo, sha), p.now())
	model.MarkRequired(out, p.required(ctx, repo, base))
	return out, nil
}
