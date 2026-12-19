package server

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/discover"
)

const (
	discoveryOff      = "off"
	discoveryGitHub   = "github"
	discoveryRBACOnly = "rbac-only"

	teamGrace      = 30 * time.Minute
	teamSweepEvery = time.Minute

	teamFast = 3 * time.Second
	teamSlow = 15 * time.Second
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

func (s *Server) discoveryMode(sess *session) string {
	switch {
	case s.deps.Discover == nil:
		return discoveryOff
	case sess == nil || sess.Token() == "":
		return discoveryRBACOnly
	}
	return discoveryGitHub
}

func discoveryKey(sess *session) string { return "team:" + strings.ToLower(sess.Login()) }

func (s *Server) discoveredFor(r *http.Request, sess *session, org string) []string {
	d := s.deps.Discover
	if s.discoveryMode(sess) != discoveryGitHub {
		return nil
	}
	res, err := d.Finder.Find(r.Context(), discoveryKey(sess), nil, d.List(sess.Token()))
	if err != nil {
		s.log.Warn("repository discovery failed", "err", err.Error())
	}
	notePushes(d.Push, res)
	out := make([]string, 0, len(res.Repos))
	for _, repo := range res.Repos {
		if !validRepo(repo) || !s.discoverScope.allows(repo) || !inOrg(repo, org) {
			continue
		}
		added := false
		if d.Follow != nil {
			added = d.Follow(repo)
		}
		d.note(repo, added)
		out = append(out, repo)
	}
	d.Sweep()
	return out
}

func inOrg(repo, org string) bool {
	if org == "" {
		return true
	}
	owner, _, _ := strings.Cut(repo, "/")
	return strings.EqualFold(owner, org)
}

func (s *Server) withDiscovered(r *http.Request, all []string, org string) []string {
	if s.deps.Discover == nil {
		return all
	}
	sess, ok := s.liveSession(r)
	if !ok {
		return all
	}
	seen := make(map[string]struct{}, len(all))
	for _, repo := range all {
		seen[strings.ToLower(repo)] = struct{}{}
	}
	for _, repo := range s.discoveredFor(r, sess, org) {
		if _, dup := seen[strings.ToLower(repo)]; !dup {
			seen[strings.ToLower(repo)] = struct{}{}
			all = append(all, repo)
		}
	}
	return all
}
