package notify

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const maxSinkRepos = 200

var repoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/(\*|[A-Za-z0-9_.-]+)$`)

// CheckRepos refuses a list that is too long or holds an entry that is neither owner/name nor owner/*.
func CheckRepos(list []string) error {
	if len(list) > maxSinkRepos {
		return fmt.Errorf("repos has %d entries, at most %d", len(list), maxSinkRepos)
	}
	for _, r := range list {
		if !repoPattern.MatchString(r) {
			return fmt.Errorf("repos %q must be owner/name or owner/*", r)
		}
	}
	return nil
}

// Covers reports whether repo is one that list names, or one of an owner it names as owner/*; an empty list covers every repository.
func Covers(list []string, repo string) bool {
	owner, _, full := strings.Cut(repo, "/")
	return len(list) == 0 || full && slices.ContainsFunc(list, func(r string) bool {
		return strings.EqualFold(r, repo) || strings.EqualFold(r, owner+"/*")
	})
}

// Takes reports whether the sink is told about repo.
func (s Spec) Takes(repo string) bool { return Covers(s.Repos, repo) }
