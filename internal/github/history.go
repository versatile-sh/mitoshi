package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxHistoryRuns = 1000

var _ model.RunHistorySource = (*DiagSource)(nil)

var errEnough = errors.New("github: enough")

// RunsSince lists the runs created at or after since, newest first, a hundred to a request that GitHub answers 304 while nothing changed.
// GitHub counts and lists at most 1000 runs for a created filter.
func (d *DiagSource) RunsSince(ctx context.Context, repo string, since time.Time, limit int) (model.RunHistory, error) {
	base, err := repoPath(repo)
	if err != nil {
		return model.RunHistory{}, err
	}
	limit = min(max(limit, 1), maxHistoryRuns)
	q := url.Values{"per_page": {"100"}, "exclude_pull_requests": {"true"}, "created": {">=" + since.UTC().Format(time.RFC3339)}}
	observed := d.now()
	var out model.RunHistory
	seen := map[int64]bool{}
	err = d.c.GetPages(ctx, base+"/actions/runs?"+q.Encode(), func(body []byte) error {
		var page struct {
			Total int       `json:"total_count"`
			Runs  []wireRun `json:"workflow_runs"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return errors.New("github: decoding runs failed")
		}
		out.Total = page.Total
		for _, w := range page.Runs {
			if seen[w.ID] {
				continue
			}
			seen[w.ID] = true
			r := convertRun(w, observed)
			r.Repo = repo
			out.Runs = append(out.Runs, r)
		}
		if len(out.Runs) >= limit {
			return errEnough
		}
		return nil
	})
	if err != nil && !errors.Is(err, errEnough) {
		return model.RunHistory{}, err
	}
	if n := len(out.Runs); n > 0 && (n < out.Total || out.Total >= maxHistoryRuns) {
		out.From = out.Runs[n-1].CreatedAt
	}
	return out, nil
}

// RunsOn counts the runs created on one UTC day in one request; GitHub stops counting at 1000.
func (d *DiagSource) RunsOn(ctx context.Context, repo string, day time.Time) (int, error) {
	base, err := repoPath(repo)
	if err != nil {
		return 0, err
	}
	first := day.UTC().Truncate(24 * time.Hour)
	q := url.Values{"per_page": {"1"}, "exclude_pull_requests": {"true"}, "created": {first.Format(time.RFC3339) + ".." + first.Add(24*time.Hour-time.Second).Format(time.RFC3339)}}
	var w struct {
		Total int `json:"total_count"`
	}
	if err := d.c.GetJSON(ctx, base+"/actions/runs?"+q.Encode(), &w); err != nil {
		return 0, err
	}
	return w.Total, nil
}
