package github

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	pullAgainAfter = 14 * time.Second
	runsAgainAfter = 29 * time.Second
)

var _ model.PRLooker = (*prSource)(nil)

type newsKey struct{}

func withNews(ctx context.Context, age func(held []byte) time.Duration) (context.Context, *atomic.Bool) {
	news := new(atomic.Bool)
	return context.WithValue(RenewAfter(WithLook(ctx), age), newsKey{}, news), news
}

func noteNews(ctx context.Context, found trail.Outcome) {
	if news, ok := ctx.Value(newsKey{}).(*atomic.Bool); ok && found == trail.Changed {
		news.Store(true)
	}
}

// LookAtPull asks for the checks of the latest commit at every look, for the pull request itself every 15 seconds, and for the runs of the commit
// when its checks say more than they do, else every 30 seconds. An answer that did not change costs nothing of the limit of GitHub.
func (p *prSource) LookAtPull(ctx context.Context, repo string, number int) (model.PRLook, error) {
	own, renamed := withNews(ctx, func([]byte) time.Duration { return pullAgainAfter })
	pr, err := p.readPR(own, repo, number)
	if err != nil {
		return model.PRLook{}, err
	}
	of, moved := withNews(ctx, func([]byte) time.Duration { return 0 })
	checks, err := p.checkRuns(of, repo, pr.Head.SHA)
	if err != nil {
		return model.PRLook{}, err
	}
	listed, ended := withNews(ctx, func(held []byte) time.Duration {
		if aheadOf(checks, held) {
			return 0
		}
		return runsAgainAfter
	})
	raw, _, err := p.runsWhere(listed, repo, url.Values{"head_sha": {pr.Head.SHA}})
	if err != nil {
		return model.PRLook{}, err
	}
	out := model.PRLook{
		Changed: renamed.Load() || moved.Load() || ended.Load(),
		GoesOn:  slices.ContainsFunc(checks, func(c model.Check) bool { return c.Status != model.StatusCompleted }),
	}
	for _, w := range raw {
		out.GoesOn = out.GoesOn || model.Status(w.Status) != model.StatusCompleted
		if ended.Load() {
			out.Runs = append(out.Runs, p.convertBranchRun(repo, w))
		}
	}
	return out, nil
}

func aheadOf(checks []model.Check, listed []byte) bool {
	var held struct {
		Runs []wireRun `json:"workflow_runs"`
	}
	if json.Unmarshal(listed, &held) != nil {
		return true
	}
	least, most := map[int64]int{}, map[int64]int{}
	for _, c := range checks {
		if c.RunID == 0 {
			continue
		}
		at := c.Status.Stage()
		if was, ok := least[c.RunID]; !ok || at < was {
			least[c.RunID] = at
		}
		most[c.RunID] = max(most[c.RunID], at)
	}
	over := model.StatusCompleted.Stage()
	for id, all := range least {
		i := slices.IndexFunc(held.Runs, func(w wireRun) bool { return w.ID == id })
		if i < 0 {
			return true
		}
		at := model.Status(held.Runs[i].Status).Stage()
		if (at == over) != (all == over) || at == 0 && most[id] > 0 {
			return true
		}
	}
	return false
}
