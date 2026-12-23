// Package discover turns the repositories a viewer can see on GitHub into the bounded list mitoshi follows.
package discover

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// DefaultMax is the number of discovered repositories followed when Options.Max is zero.
	DefaultMax = 100
	// DefaultTTL is how long one viewer's list is reused when Options.TTL is zero.
	DefaultTTL = 5 * time.Minute
	maxViewers = 256
)

// Repo is one repository a viewer can see.
type Repo struct {
	Name     string
	Archived bool
	Disabled bool
	PushedAt time.Time
}

// ListFunc lists the repositories one viewer can see, most active first, reading at most limit of them; more reports that it stopped early.
type ListFunc func(ctx context.Context, limit int) (repos []Repo, more bool, err error)

// Options configures a Finder.
type Options struct {
	Orgs    []string
	Max     int
	TTL     time.Duration
	Recheck func(error) bool
	Now     func() time.Time
}

// Result is the list of repositories one viewer follows; Pushed maps each lower-cased discovered name to its last push time and Newest is the repository pushed to last, a pin included; Found counts the visible repositories that are not pins, Over those of them beyond the limit, and Capped says some were left out.
type Result struct {
	Repos  []string
	Pushed map[string]time.Time
	Newest string
	Found  int
	Over   int
	Capped bool
}

type entry struct {
	repos []Repo
	more  bool
	exp   time.Time
}

// Owner is one account or organization that owns visible repositories, with how many.
type Owner struct {
	Login string
	Repos int
}

// Owners is the owner breakdown of one viewer's visible repositories; Partial says the list was cut short so counts are lower bounds.
type Owners struct {
	List    []Owner
	Partial bool
}

// Finder lists the repositories of each viewer, caches the answer per viewer and applies the organization filter and the cap.
type Finder struct {
	opt    Options
	stored atomic.Pointer[[]string]

	mu    sync.Mutex
	cache map[string]entry
}

// New returns a Finder; zero Max and TTL mean the defaults.
func New(opt Options) *Finder {
	if opt.Max <= 0 {
		opt.Max = DefaultMax
	}
	if opt.TTL <= 0 {
		opt.TTL = DefaultTTL
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	return &Finder{opt: opt, cache: map[string]entry{}}
}

// Find returns the pins followed first, then the visible repositories up to the cap, for the viewer named by key.
// The pins are never capped, never filtered and never repeated; a list failure serves the previous answer unless Recheck says the viewer lost access.
func (f *Finder) Find(ctx context.Context, key string, pins []string, list ListFunc) (Result, error) {
	now := f.opt.Now()
	f.mu.Lock()
	e, ok := f.cache[key]
	f.mu.Unlock()
	if ok && now.Before(e.exp) {
		return f.result(e, pins), nil
	}
	repos, more, err := list(ctx, f.opt.Max*2+len(pins))
	if err != nil {
		if f.opt.Recheck != nil && f.opt.Recheck(err) {
			f.Forget(key)
			return f.result(entry{}, pins), err
		}
		if ok {
			return f.result(e, pins), err
		}
		return f.result(entry{}, pins), err
	}
	e = entry{repos: visible(repos), more: more, exp: now.Add(f.opt.TTL)}
	f.mu.Lock()
	if len(f.cache) >= maxViewers {
		clear(f.cache)
	}
	f.cache[key] = e
	f.mu.Unlock()
	return f.result(e, pins), nil
}

// Forget drops the cached answer of one viewer.
func (f *Finder) Forget(key string) {
	f.mu.Lock()
	delete(f.cache, key)
	f.mu.Unlock()
}

// Expire makes the next Find of one viewer ask again; when that fails, the last answer still serves.
func (f *Finder) Expire(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if e, ok := f.cache[key]; ok {
		e.exp = time.Time{}
		f.cache[key] = e
	}
}

func visible(repos []Repo) []Repo {
	out := make([]Repo, 0, len(repos))
	seen := make(map[string]struct{}, len(repos))
	for _, r := range repos {
		low := strings.ToLower(r.Name)
		if r.Archived || r.Disabled {
			continue
		}
		if _, dup := seen[low]; dup {
			continue
		}
		seen[low] = struct{}{}
		out = append(out, r)
	}
	return out
}

// Pinned reports whether the organization filter is fixed by Options.Orgs, which a stored choice cannot override.
func (f *Finder) Pinned() bool { return len(f.opt.Orgs) > 0 }

// SetOrgs sets the stored organization choice; it applies on the next Find without asking GitHub again and is ignored while Pinned. Empty means every owner.
func (f *Finder) SetOrgs(orgs []string) {
	c := slices.Clone(orgs)
	f.stored.Store(&c)
}

// Orgs returns the owners currently kept, empty meaning all of them.
func (f *Finder) Orgs() []string {
	if f.Pinned() {
		return slices.Clone(f.opt.Orgs)
	}
	if p := f.stored.Load(); p != nil {
		return slices.Clone(*p)
	}
	return nil
}

// InScope reports whether a repository named owner/name is kept by the current organization filter.
func (f *Finder) InScope(repo string) bool {
	orgs := f.Orgs()
	if len(orgs) == 0 {
		return true
	}
	owner, _, _ := strings.Cut(repo, "/")
	return slices.ContainsFunc(orgs, func(o string) bool { return strings.EqualFold(o, owner) })
}

// Owners lists the owners of the viewer's visible repositories, from the cached answer when fresh and otherwise through one list call.
func (f *Finder) Owners(ctx context.Context, key string, list ListFunc) (Owners, error) {
	now := f.opt.Now()
	f.mu.Lock()
	e, ok := f.cache[key]
	f.mu.Unlock()
	if !ok || !now.Before(e.exp) {
		repos, more, err := list(ctx, f.opt.Max*2)
		if err != nil {
			if !ok {
				return Owners{}, err
			}
		} else {
			e = entry{repos: visible(repos), more: more, exp: now.Add(f.opt.TTL)}
			f.mu.Lock()
			if len(f.cache) >= maxViewers {
				clear(f.cache)
			}
			f.cache[key] = e
			f.mu.Unlock()
		}
	}
	counts := map[string]*Owner{}
	for _, r := range e.repos {
		owner, _, _ := strings.Cut(r.Name, "/")
		low := strings.ToLower(owner)
		if counts[low] == nil {
			counts[low] = &Owner{Login: owner}
		}
		counts[low].Repos++
	}
	out := make([]Owner, 0, len(counts))
	for _, o := range counts {
		out = append(out, *o)
	}
	slices.SortFunc(out, func(a, b Owner) int {
		if a.Repos != b.Repos {
			return b.Repos - a.Repos
		}
		return strings.Compare(strings.ToLower(a.Login), strings.ToLower(b.Login))
	})
	return Owners{List: out, Partial: e.more}, nil
}

func (f *Finder) result(e entry, pins []string) Result {
	out := Result{Repos: make([]string, 0, len(pins)+f.opt.Max), Pushed: map[string]time.Time{}}
	seen := make(map[string]struct{}, len(pins))
	for _, p := range pins {
		low := strings.ToLower(p)
		if _, dup := seen[low]; !dup {
			seen[low] = struct{}{}
			out.Repos = append(out.Repos, p)
		}
	}
	taken := 0
	var last time.Time
	for _, r := range e.repos {
		low := strings.ToLower(r.Name)
		_, pinned := seen[low]
		if !pinned && !f.InScope(r.Name) {
			continue
		}
		if r.PushedAt.After(last) {
			out.Newest, last = r.Name, r.PushedAt
		}
		if pinned {
			continue
		}
		out.Found++
		if taken < f.opt.Max {
			out.Repos = append(out.Repos, r.Name)
			taken++
			if !r.PushedAt.IsZero() {
				out.Pushed[low] = r.PushedAt
			}
		}
	}
	out.Over = out.Found - taken
	out.Capped = out.Over > 0 || e.more
	return out
}
