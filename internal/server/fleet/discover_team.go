package fleet

import (
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	DiscoveryOff      = "off"
	DiscoveryGitHub   = "github"
	DiscoveryRBACOnly = "rbac-only"
)

const (
	teamGrace      = 30 * time.Minute
	teamSweepEvery = time.Minute

	TeamFast = 3 * time.Second
	TeamSlow = 15 * time.Second
)

// TeamDiscovery finds the repositories each signed-in person can read on GitHub with their own token.
// Finder is shared with local mode; Follow starts polling a repository; discovery never leaves the repos allowlist.
type TeamDiscovery struct {
	Finder *discover.Finder
	List   func(token string) discover.ListFunc
	Follow func(repo string) bool
	Push   func(repo string, at time.Time)

	Unfollow func(repo string) bool
	Grace    time.Duration
	Now      func() time.Time

	mu        sync.Mutex
	followed  map[string]string
	lastSeen  map[string]time.Time
	lastSweep time.Time
}

func (d *TeamDiscovery) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d *TeamDiscovery) note(repo string, added bool) {
	low := strings.ToLower(repo)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.followed == nil {
		d.followed, d.lastSeen = map[string]string{}, map[string]time.Time{}
	}
	if _, ok := d.followed[low]; !ok && !added {
		return
	}
	d.followed[low] = repo
	d.lastSeen[low] = d.now()
}

// Sweep stops following the discovered repositories no signed-in viewer has seen for the grace period; configured repositories were never added by discovery and stay.
func (d *TeamDiscovery) Sweep() {
	if d.Unfollow == nil {
		return
	}
	grace := d.Grace
	if grace <= 0 {
		grace = teamGrace
	}
	now := d.now()
	d.mu.Lock()
	if now.Sub(d.lastSweep) < teamSweepEvery {
		d.mu.Unlock()
		return
	}
	d.lastSweep = now
	var gone []string
	for low, at := range d.lastSeen {
		if now.Sub(at) >= grace {
			gone = append(gone, d.followed[low])
			delete(d.followed, low)
			delete(d.lastSeen, low)
		}
	}
	d.mu.Unlock()
	for _, repo := range gone {
		d.Unfollow(repo)
	}
}

// Rescope stops following at once the discovered repositories the organization scope no longer keeps.
func (d *TeamDiscovery) Rescope() {
	if d.Unfollow == nil {
		return
	}
	d.mu.Lock()
	var gone []string
	for low, repo := range d.followed {
		if !d.Finder.InScope(repo) {
			gone = append(gone, repo)
			delete(d.followed, low)
			delete(d.lastSeen, low)
		}
	}
	d.mu.Unlock()
	for _, repo := range gone {
		d.Unfollow(repo)
	}
}

// Resolver answers, for one session, how repositories are discovered and which discovered ones to add to a list.
type Resolver struct {
	Discover *TeamDiscovery
	Live     func(*http.Request) (*auth.Session, bool)
	Scope    httpx.Allowlist
	Log      *slog.Logger
}

// Mode reports how repositories are discovered for sess: off, rbac-only or github.
func (v *Resolver) Mode(sess *auth.Session) string {
	switch {
	case v.Discover == nil:
		return DiscoveryOff
	case sess == nil || sess.Token() == "":
		return DiscoveryRBACOnly
	}
	return DiscoveryGitHub
}

func discoveryKey(sess *auth.Session) string { return "team:" + strings.ToLower(sess.Login()) }

func (d *TeamDiscovery) follow(repos []string) {
	for _, repo := range repos {
		d.note(repo, d.Follow != nil && d.Follow(repo))
	}
	d.Sweep()
}

// DiscoveredFor lists the repositories sess can read inside the allowlist and org, following the new ones unless the request reads ahead.
func (v *Resolver) DiscoveredFor(r *http.Request, sess *auth.Session, org string) []string {
	d := v.Discover
	if d == nil {
		return nil
	}
	found := slices.DeleteFunc(rbac.OpenedRepos(sess.Grants()), func(repo string) bool { return !d.Finder.InScope(repo) })
	if v.Mode(sess) == DiscoveryGitHub {
		res, err := d.Finder.Find(r.Context(), discoveryKey(sess), nil, d.List(sess.Token()))
		if err != nil {
			v.Log.WarnContext(r.Context(), "repository discovery failed", "err", err.Error())
		}
		if !ahead.Is(r.Context()) {
			notePushes(d.Push, res)
		}
		found = append(found, res.Repos...)
	}
	out := make([]string, 0, len(found))
	for _, repo := range found {
		if !httpx.ValidRepo(repo) || !v.Scope.Allows(repo) || !inOrg(repo, org) {
			continue
		}
		out = append(out, repo)
	}
	if !ahead.Is(r.Context()) {
		d.follow(out)
	}
	return out
}

func inOrg(repo, org string) bool {
	if org == "" {
		return true
	}
	owner, _, _ := strings.Cut(repo, "/")
	return strings.EqualFold(owner, org)
}

// WithDiscovered appends to all the repositories the signed-in viewer discovers that it does not list yet.
func (v *Resolver) WithDiscovered(r *http.Request, all []string, org string) []string {
	if v.Discover == nil {
		return all
	}
	sess, ok := v.Live(r)
	if !ok {
		return all
	}
	seen := make(map[string]struct{}, len(all))
	for _, repo := range all {
		seen[strings.ToLower(repo)] = struct{}{}
	}
	for _, repo := range v.DiscoveredFor(r, sess, org) {
		if _, dup := seen[strings.ToLower(repo)]; !dup {
			seen[strings.ToLower(repo)] = struct{}{}
			all = append(all, repo)
		}
	}
	return all
}
