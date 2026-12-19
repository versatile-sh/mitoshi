package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/github"
)

const (
	defaultAPIBudget   = 3000
	discoverEvery      = time.Minute
	activeShareDivisor = 10
)

// budgetIntervals stretches the poll intervals so n discovered repositories, each polled about once per interval, stay within perHour REST requests.
// Idle repositories share the budget evenly; running ones may poll ten times as often as that share.
func budgetIntervals(n, perHour int, fast, slow time.Duration) (time.Duration, time.Duration) {
	if n <= 0 || perHour <= 0 {
		return fast, slow
	}
	idle := time.Duration(n) * time.Hour / time.Duration(perHour)
	return max(fast, idle/activeShareDivisor), max(slow, idle)
}

type discovery struct {
	finder *discover.Finder
	list   discover.ListFunc
	key    string
	pins   func() []string
	add    func(string) bool
	push   func(string, time.Time)
	remove func(string) bool
	admit  func(string)
	revoke func(string)
	log    *slog.Logger
	max    int

	mu     sync.Mutex
	have   map[string]string
	capped bool
}

func viewerList(c *github.Client) discover.ListFunc {
	return func(ctx context.Context, limit int) ([]discover.Repo, bool, error) {
		repos, more, err := c.ViewerRepos(ctx, limit)
		out := make([]discover.Repo, len(repos))
		for i, r := range repos {
			out[i] = discover.Repo{Name: r.FullName, Archived: r.Archived, Disabled: r.Disabled, PushedAt: r.PushedAt}
		}
		return out, more, err
	}
}

func notePushes(push func(string, time.Time), res discover.Result) {
	if push == nil {
		return
	}
	for _, name := range res.Repos {
		if at, ok := res.Pushed[strings.ToLower(name)]; ok {
			push(name, at)
		}
	}
}

func (d *discovery) pass(ctx context.Context) {
	pins := d.pins()
	res, err := d.finder.Find(ctx, d.key, pins, d.list)
	if err != nil {
		d.log.Warn("repository discovery failed", "err", err.Error())
	}
	want := make(map[string]string, len(res.Repos))
	for _, r := range res.Repos {
		want[strings.ToLower(r)] = r
	}
	for _, p := range pins {
		delete(want, strings.ToLower(p))
	}
	notePushes(d.push, res)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.have == nil {
		d.have = map[string]string{}
	}
	if err != nil && len(want) == 0 && len(d.have) > 0 {
		return
	}
	for low, name := range want {
		if _, ok := d.have[low]; ok {
			continue
		}
		if d.add(name) {
			d.admit(name)
			d.have[low] = name
		}
	}
	for low, name := range d.have {
		if _, ok := want[low]; ok {
			continue
		}
		d.remove(name)
		d.revoke(name)
		delete(d.have, low)
	}
	if res.Capped && !d.capped {
		d.log.Warn("repository discovery capped", "followed", len(d.have), "max", d.max, "visible", res.Found)
	}
	d.capped = res.Capped
}

func (d *discovery) run(ctx context.Context) {
	d.pass(ctx)
	t := time.NewTicker(discoverEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			d.pass(ctx)
		}
	}
}

func isAuthLost(err error) bool {
	var api *github.APIError
	if errors.As(err, &api) {
		return api.Status == http.StatusUnauthorized || api.Status == http.StatusNotFound
	}
	return false
}
