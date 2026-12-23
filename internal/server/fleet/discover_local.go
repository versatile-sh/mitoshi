package fleet

import (
	"context"
	"errors"
	"net/http"
	"slices"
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
	discoverAgain      = 2 * time.Second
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
	Told   func(discover.Result, error)

	OnDemand bool

	mu     sync.Mutex
	have   map[string]string
	owner  string
	over   int
	next   chan struct{}
	wake   chan struct{}
	once   sync.Once
	listed atomic.Bool
	missed atomic.Bool
}

func (d *LocalDiscovery) wakeCh() chan struct{} {
	d.once.Do(func() { d.wake = make(chan struct{}, 1) })
	return d.wake
}

// Listing reports whether the first discovery pass has not ended yet. A list that could not be read then, as without a network, is read
// again for the next page that asks.
func (d *LocalDiscovery) Listing() bool {
	if d.missed.CompareAndSwap(true, false) {
		d.listed.Store(false)
		d.Kick()
	}
	return !d.listed.Load()
}

// Owner is who owns the repository that was pushed to last when the list was first read. It stays the same as long as something of that
// owner is listed, so that a page never changes under the person who reads it.
func (d *LocalDiscovery) Owner() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.owner
}

// Kick asks Run for a discovery pass now, so a changed organization scope narrows the followed list without waiting for the next tick.
func (d *LocalDiscovery) Kick() {
	select {
	case d.wakeCh() <- struct{}{}:
	default:
	}
}

// Over is how many repositories the token can read beyond the limit; they are not followed, because their last push is older.
func (d *LocalDiscovery) Over() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.over
}

func (d *LocalDiscovery) nextPass(begins bool) chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.next == nil {
		d.next = make(chan struct{})
	}
	ended := d.next
	if begins {
		d.next = nil
	}
	return ended
}

// Again asks GitHub for the list now, however new the last one is, and returns when it was read or ctx ends: what a person who presses
// refresh wants.
func (d *LocalDiscovery) Again(ctx context.Context) {
	d.Finder.Expire(d.Key)
	ended := d.nextPass(false)
	d.Kick()
	select {
	case <-ended:
	case <-ctx.Done():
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

func lists(repos []string, owner string) bool {
	return slices.ContainsFunc(repos, func(repo string) bool {
		of, _, _ := strings.Cut(repo, "/")
		return strings.EqualFold(of, owner)
	})
}

func (d *LocalDiscovery) pass(ctx context.Context) error {
	pins := d.Pins()
	res, err := d.Finder.Find(ctx, d.Key, pins, d.List)
	if d.Told != nil {
		d.Told(res, err)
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
		return err
	}
	d.over = res.Over
	if !lists(res.Repos, d.owner) {
		d.owner, _, _ = strings.Cut(res.Newest, "/")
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
	return err
}

// Run discovers once and then every minute until ctx ends; when OnDemand it passes again only on Kick.
func (d *LocalDiscovery) Run(ctx context.Context) {
	known := false
	var tick <-chan time.Time
	if !d.OnDemand {
		t := time.NewTicker(discoverEvery)
		defer t.Stop()
		tick = t.C
	}
	for {
		ended := d.nextPass(true)
		err := d.pass(ctx)
		known = known || err == nil
		switch {
		case known:
			d.missed.Store(false)
		case !isRefused(err):
			time.AfterFunc(discoverAgain, func() { d.missed.Store(true) })
		}
		d.listed.Store(true)
		close(ended)
		select {
		case <-ctx.Done():
			return
		case <-tick:
		case <-d.wakeCh():
		}
	}
}

func isRefused(err error) bool {
	var api *github.APIError
	return errors.As(err, &api) && api.Status == http.StatusUnauthorized
}

// IsAuthLost reports whether err means the credential no longer reaches the repository.
func IsAuthLost(err error) bool {
	var api *github.APIError
	if errors.As(err, &api) {
		return api.Status == http.StatusUnauthorized || api.Status == http.StatusNotFound
	}
	return false
}
