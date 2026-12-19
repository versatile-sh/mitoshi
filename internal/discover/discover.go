// Package discover turns the repositories a viewer can see on GitHub into the bounded list mitoshi follows.
package discover

import (
	"context"
	"slices"
	"strings"
	"sync"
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

// Result is the list of repositories one viewer follows; Pushed maps each lower-cased discovered name to its last push time; Found counts the visible repositories that are not pins and Capped says some were left out.
type Result struct {
	Repos  []string
	Pushed map[string]time.Time
	Found  int
	Capped bool
}

type entry struct {
	names  []string
	pushed map[string]time.Time
	more   bool
	exp    time.Time
}

// Finder lists the repositories of each viewer, caches the answer per viewer and applies the organization filter and the cap.
type Finder struct {
	opt Options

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
	names := f.scope(repos)
	e = entry{names: names, pushed: pushedOf(repos, names), more: more, exp: now.Add(f.opt.TTL)}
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

func (f *Finder) scope(repos []Repo) []string {
	var out []string
	seen := map[string]struct{}{}
	for _, r := range repos {
		low := strings.ToLower(r.Name)
		if r.Archived || r.Disabled || !f.inScope(low) {
			continue
		}
		if _, dup := seen[low]; dup {
			continue
		}
		seen[low] = struct{}{}
		out = append(out, r.Name)
	}
	return out
}

func pushedOf(repos []Repo, names []string) map[string]time.Time {
	kept := make(map[string]struct{}, len(names))
	for _, n := range names {
		kept[strings.ToLower(n)] = struct{}{}
	}
	out := make(map[string]time.Time, len(names))
	for _, r := range repos {
		low := strings.ToLower(r.Name)
		if _, ok := kept[low]; ok && !r.PushedAt.IsZero() {
			out[low] = r.PushedAt
		}
	}
	return out
}

func (f *Finder) inScope(lower string) bool {
	if len(f.opt.Orgs) == 0 {
		return true
	}
	owner, _, _ := strings.Cut(lower, "/")
	return slices.ContainsFunc(f.opt.Orgs, func(o string) bool { return strings.EqualFold(o, owner) })
}

func (f *Finder) result(e entry, pins []string) Result {
	out := Result{Repos: make([]string, 0, len(pins)+f.opt.Max), Pushed: e.pushed}
	seen := make(map[string]struct{}, len(pins))
	for _, p := range pins {
		low := strings.ToLower(p)
		if _, dup := seen[low]; !dup {
			seen[low] = struct{}{}
			out.Repos = append(out.Repos, p)
		}
	}
	taken := 0
	for _, r := range e.names {
		if _, dup := seen[strings.ToLower(r)]; dup {
			continue
		}
		out.Found++
		if taken < f.opt.Max {
			out.Repos = append(out.Repos, r)
			taken++
		}
	}
	out.Capped = out.Found > taken || e.more
	return out
}
