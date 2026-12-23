package github

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const actionsApp = "GitHub Actions"

// Knows registers fn, which returns what is known of the runs of one commit without asking GitHub: what webhooks and open pages told.
// The checks and runs of a pull request are given with it laid over what is held of them.
func (c *Client) Knows(fn func(ctx context.Context, repo, sha string) []model.Run) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.knows = fn
}

func (c *Client) known(ctx context.Context, repo, sha string) []model.Run {
	c.mu.Lock()
	fn := c.knows
	c.mu.Unlock()
	if fn == nil {
		return nil
	}
	return fn(ctx, repo, sha)
}

func checksWith(checks []model.Check, known []model.Run, now time.Time) []model.Check {
	for _, run := range known {
		at, own := map[int64]int{}, map[int64]bool{}
		for i, c := range checks {
			at[c.ID] = i
		}
		for _, j := range run.Jobs {
			own[j.ID] = true
		}
		for _, j := range run.Jobs {
			told := checkOf(run, j, now)
			if i, ok := at[j.ID]; ok {
				if told.Status.Stage() > checks[i].Status.Stage() {
					told.AnnotationsCount = checks[i].AnnotationsCount
					checks[i] = told
				}
				continue
			}
			i, newer := sameNamed(checks, told, own)
			switch {
			case newer:
			case i >= 0:
				checks[i] = told
			default:
				checks = append(checks, told)
			}
		}
	}
	return checks
}

func sameNamed(checks []model.Check, told model.Check, own map[int64]bool) (older int, newer bool) {
	older = -1
	for i, c := range checks {
		if c.RunID != told.RunID || c.Name != told.Name || own[c.ID] {
			continue
		}
		if c.ID > told.ID {
			return -1, true
		}
		older = i
	}
	return older, false
}

func checkOf(run model.Run, j model.Job, now time.Time) model.Check {
	return model.Check{
		ID: j.ID, Name: j.Name, App: actionsApp, Status: normalizeCheckStatus(string(j.Status)), Conclusion: j.Conclusion,
		StartedAt: j.StartedAt, CompletedAt: j.CompletedAt, DurationS: tookS(j.Status, j.StartedAt, j.CompletedAt, now), URL: j.URL, RunID: run.ID, JobID: j.ID,
	}
}

func runsWith(listed, known []model.Run, branch string) []model.Run {
	for _, run := range known {
		if branch != "" && run.Branch != branch {
			continue
		}
		i := slices.IndexFunc(listed, func(r model.Run) bool { return r.ID == run.ID })
		switch {
		case i < 0:
			listed = append(listed, run)
		case run.Attempt > listed[i].Attempt, run.Attempt == listed[i].Attempt && run.Status.Stage() > listed[i].Status.Stage():
			listed[i] = run
		}
	}
	return listed
}

func contextKey(repo string, number int) string {
	return "pull-context|" + strings.ToLower(repo) + "#" + strconv.Itoa(number)
}

func contextsGroup(repo string) string { return "pull-contexts|" + strings.ToLower(repo) }

func pullsGroup(repo string) string { return "pulls|" + strings.ToLower(repo) }

func openPullsKey(repo string) string { return "open-pulls|" + strings.ToLower(repo) }

func pullCountsKey(repo string) string { return "pull-counts|" + strings.ToLower(repo) }
