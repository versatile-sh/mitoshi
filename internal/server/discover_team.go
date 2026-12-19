package server

import (
	"net/http"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/discover"
)

const (
	discoveryOff      = "off"
	discoveryGitHub   = "github"
	discoveryRBACOnly = "rbac-only"

	teamFast = 3 * time.Second
	teamSlow = 15 * time.Second
)

// TeamDiscovery finds the repositories each signed-in person can read on GitHub with their own token.
// Finder is shared with local mode; Follow starts polling a repository; discovery never leaves the repos allowlist.
type TeamDiscovery struct {
	Finder *discover.Finder
	List   func(token string) discover.ListFunc
	Follow func(repo string) bool
}

func (s *Server) discoveryMode(sess *session) string {
	switch {
	case s.deps.Discover == nil:
		return discoveryOff
	case sess == nil || sess.token == "":
		return discoveryRBACOnly
	}
	return discoveryGitHub
}

func discoveryKey(sess *session) string { return "team:" + strings.ToLower(sess.login) }

func (s *Server) discoveredFor(r *http.Request, sess *session, org string) []string {
	d := s.deps.Discover
	if s.discoveryMode(sess) != discoveryGitHub {
		return nil
	}
	res, err := d.Finder.Find(r.Context(), discoveryKey(sess), nil, d.List(sess.token))
	if err != nil {
		s.log.Warn("repository discovery failed", "err", err.Error())
	}
	out := make([]string, 0, len(res.Repos))
	for _, repo := range res.Repos {
		if !validRepo(repo) || !s.discoverScope.allows(repo) || !inOrg(repo, org) {
			continue
		}
		if d.Follow != nil {
			d.Follow(repo)
		}
		out = append(out, repo)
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
