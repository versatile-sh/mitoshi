package notify

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const maxSinkRepos = 200

var repoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/(\*|[A-Za-z0-9_.-]+)$`)

func (s Spec) validateRepos() error {
	if len(s.Repos) > maxSinkRepos {
		return fmt.Errorf("repos has %d entries, at most %d", len(s.Repos), maxSinkRepos)
	}
	for _, r := range s.Repos {
		if !repoPattern.MatchString(r) {
			return fmt.Errorf("repos %q must be owner/name or owner/*", r)
		}
	}
	return nil
}

// Takes reports whether the sink is told about repo: one it lists, one of an owner it lists as owner/*, or any when it lists none.
func (s Spec) Takes(repo string) bool {
	owner, _, full := strings.Cut(repo, "/")
	return len(s.Repos) == 0 || full && slices.ContainsFunc(s.Repos, func(r string) bool {
		return strings.EqualFold(r, repo) || strings.EqualFold(r, owner+"/*")
	})
}
