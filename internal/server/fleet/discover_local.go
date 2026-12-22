package fleet

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/github"
)

// DefaultAPIBudget is the REST requests per hour discovery may spend by default.
const DefaultAPIBudget = 3000

const (
	discoverEvery      = time.Minute
	activeShareDivisor = 10
)

// BudgetIntervals stretches the poll intervals so n discovered repositories, each polled about once per interval, stay within perHour REST requests.
// Idle repositories share the budget evenly; running ones may poll ten times as often as that share.
func BudgetIntervals(n, perHour int, fast, slow time.Duration) (time.Duration, time.Duration) {
	if n <= 0 || perHour <= 0 {
		return fast, slow
	}
	idle := time.Duration(n) * time.Hour / time.Duration(perHour)
	return max(fast, idle/activeShareDivisor), max(slow, idle)
}

// LocalDiscovery follows every repository the local GitHub token can see and stops following the ones that disappear.
type LocalDiscovery struct {
	Finder *discover.Finder
	List   discover.ListFunc
	Key    string
	Pins   func() []string
	Add    func(string) bool
	Push   func(string, time.Time)
	Remove func(string) bool
	Admit  func(string)
	Revoke func(string)
	Log    *slog.Logger
	Max    int

	OnDemand bool

	mu     sync.Mutex
	have   map[string]string
	capped bool
	wake   chan struct{}
	once   sync.Once
	listed atomic.Bool
}

func (d *LocalDiscovery) wakeCh() chan struct{} {
	d.once.Do(func() { d.wake = make(chan struct{}, 1) })
	return d.wake
}

// Listing reports whether the first discovery pass has not ended yet.
func (d *LocalDiscovery) Listing() bool { return !d.listed.Load() }

// Kick asks Run for a discovery pass now, so a changed organization scope narrows the followed list without waiting for the next tick.
func (d *LocalDiscovery) Kick() {
	select {
	case d.wakeCh() <- struct{}{}:
	default:
	}
}

// ViewerList lists the repositories the GitHub client's viewer can read.
func ViewerList(c *github.Client) discover.ListFunc {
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

func (d *LocalDiscovery) pass(ctx context.Context) {
	pins := d.Pins()
	res, err := d.Finder.Find(ctx, d.Key, pins, d.List)
	if err != nil {
		d.Log.Warn("repository discovery failed", "err", err.Error())
	}
	want := make(map[string]string, len(res.Repos))
	for _, r := range res.Repos {
		want[strings.ToLower(r)] = r
	}
	for _, p := range pins {
		delete(want, strings.ToLower(p))
	}
	notePushes(d.Push, res)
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
		if d.Add(name) {
			d.Admit(name)
			d.have[low] = name
		}
	}
	for low, name := range d.have {
		if _, ok := want[low]; ok {
			continue
		}
		d.Remove(name)
		d.Revoke(name)
		delete(d.have, low)
	}
	if res.Capped && !d.capped {
		d.Log.Warn("repository discovery capped", "followed", len(d.have), "max", d.Max, "visible", res.Found)
	}
	d.capped = res.Capped
}

// Run discovers once and then every minute until ctx ends; when OnDemand it passes again only on Kick.
func (d *LocalDiscovery) Run(ctx context.Context) {
	d.pass(ctx)
	d.listed.Store(true)
	var tick <-chan time.Time
	if !d.OnDemand {
		t := time.NewTicker(discoverEvery)
		defer t.Stop()
		tick = t.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
			d.pass(ctx)
		case <-d.wakeCh():
			d.pass(ctx)
		}
	}
}

// IsAuthLost reports whether err means the credential no longer reaches the repository.
func IsAuthLost(err error) bool {
	var api *github.APIError
	if errors.As(err, &api) {
		return api.Status == http.StatusUnauthorized || api.Status == http.StatusNotFound
	}
	return false
}
