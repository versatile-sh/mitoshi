package accessapi

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	maxOpenedPerEdit = 100
	openedReaders    = 8
)

type opening struct {
	repo    string
	binding int
}

func openingKey(b rbac.Binding, repo string) string {
	return strings.Join([]string{b.Provider, b.Group, strings.ToLower(b.EmailDomain), strings.ToLower(repo)}, "\x00")
}

func newOpenings(before, after []rbac.Binding) []opening {
	had := map[string]bool{}
	for _, b := range before {
		if b.WithoutGitHub {
			for _, r := range b.Repos {
				had[openingKey(b, r)] = true
			}
		}
	}
	var out []opening
	for i, b := range after {
		if !b.WithoutGitHub {
			continue
		}
		for _, r := range b.Repos {
			if !had[openingKey(b, r)] && !slices.ContainsFunc(out, func(o opening) bool { return strings.EqualFold(o.repo, r) }) {
				out = append(out, opening{repo: r, binding: i + 1})
			}
		}
	}
	return out
}

func (s *Handlers) openingsRefused(r *http.Request, sess *auth.Session, before, after []rbac.Binding) (status int, why string) {
	next := newOpenings(before, after)
	switch {
	case len(next) == 0:
		return 0, ""
	case s.auth.AppReader == nil:
		return http.StatusBadRequest, "binding " + strconv.Itoa(next[0].binding) + ": without_github reads the repositories with the GitHub App, and this server has none"
	case len(next) > maxOpenedPerEdit:
		return http.StatusBadRequest, "one edit opens at most " + strconv.Itoa(maxOpenedPerEdit) + " repositories without a GitHub account"
	}
	user := s.G.UserOf(sess)
	readable := make([]bool, len(next))
	var wg sync.WaitGroup
	slots := make(chan struct{}, openedReaders)
	for i, o := range next {
		if !s.repos.Allows(o.repo) {
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			_, readable[i] = s.auth.RepoInfo(r.Context(), user, o.repo)
		})
	}
	wg.Wait()
	for i, o := range next {
		if !readable[i] {
			return http.StatusForbidden, "binding " + strconv.Itoa(o.binding) + ": open " + o.repo + " only with a GitHub account that reads it, on a server that serves it"
		}
	}
	return 0, ""
}
