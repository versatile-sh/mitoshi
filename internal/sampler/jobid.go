package sampler

import (
	"context"
	"fmt"
	"time"
)

// JSONGetter is the read side of the GitHub client the sampler needs.
type JSONGetter interface {
	GetJSON(ctx context.Context, path string, v any) error
}

type jobsPage struct {
	Jobs []struct {
		ID         int64  `json:"id"`
		RunnerName string `json:"runner_name"`
		Status     string `json:"status"`
	} `json:"jobs"`
}

const (
	jobIDAttempts = 3
	jobPages      = 5
)

// ResolveJobID finds the numeric id of the in-progress job on runner in the run attempt; it returns 0 after three failed tries.
func ResolveJobID(ctx context.Context, api JSONGetter, repo, runID, attempt, runner string, sleep func(time.Duration)) int64 {
	if repo == "" || runID == "" || runner == "" {
		return 0
	}
	if attempt == "" {
		attempt = "1"
	}
	delay := 500 * time.Millisecond
	for i := 0; i < jobIDAttempts; i++ {
		if id, ok := findJob(ctx, api, repo, runID, attempt, runner); ok {
			return id
		}
		if i < jobIDAttempts-1 {
			sleep(delay)
			delay *= 2
		}
	}
	return 0
}

func findJob(ctx context.Context, api JSONGetter, repo, runID, attempt, runner string) (int64, bool) {
	for page := 1; page <= jobPages; page++ {
		var out jobsPage
		path := fmt.Sprintf("/repos/%s/actions/runs/%s/attempts/%s/jobs?per_page=100&page=%d", repo, runID, attempt, page)
		if err := api.GetJSON(ctx, path, &out); err != nil {
			return 0, false
		}
		for _, j := range out.Jobs {
			if j.RunnerName == runner && j.Status == "in_progress" {
				return j.ID, true
			}
		}
		if len(out.Jobs) < 100 {
			return 0, false
		}
	}
	return 0, false
}
