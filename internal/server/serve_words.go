package server

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/server/fleet"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

const thisMachine = "127.0.0.1"

func repoNamed(word string) (string, error) {
	if repo, ok := httpx.RepoNamed(word); ok {
		return repo, nil
	}
	segs, address := httpx.PlaceOf(word)
	switch {
	case len(segs) != 1 || !httpx.ValidRepo("owner/"+segs[0]):
		return "", errors.New("write owner/name, or the address of the repository")
	case address:
		return "", fmt.Errorf("that is an owner, follow all of its repositories with --org %s", segs[0])
	}
	return "", fmt.Errorf("its owner is missing, write owner/%s", segs[0])
}

func ownerNamed(word string) (string, error) {
	segs, address := httpx.PlaceOf(word)
	if address && len(segs) > 1 && segs[0] == "orgs" {
		segs = segs[1:]
	}
	if len(segs) == 2 && !address && httpx.ValidRepo(segs[0]+"/"+segs[1]) {
		return "", fmt.Errorf("that is one repository, follow it with --repo %s/%s", segs[0], segs[1])
	}
	if len(segs) == 0 || !httpx.ValidRepo(segs[0]+"/name") {
		return "", errors.New("write the name or the address of one organization or user, and repeat --org for the next")
	}
	return segs[0], nil
}

func listenAddress(word string) (string, error) {
	if port, err := strconv.Atoi(word); err == nil && port >= 0 {
		return net.JoinHostPort(thisMachine, word), nil
	}
	if _, _, err := net.SplitHostPort(word); err != nil {
		return "", fmt.Errorf("--addr takes a port, or an address with one such as %s:7788, not %q", thisMachine, word)
	}
	return word, nil
}

func (f *localFlags) misused() string {
	_, wrong := listenAddress(f.addr)
	switch {
	case wrong != nil:
		return cli.Sentence(wrong)
	case f.set["github-budget"] && (f.budgetPct < 1 || f.budgetPct > 100):
		return "--github-budget is a percentage of your GitHub limit, from 1 to 100."
	case f.set["max-repos"] && f.maxRepos < 1:
		return fmt.Sprintf("--max-repos is a number from 1 to %d. To follow only what --repo names, use --discover=false.", fleet.MaxFollowed)
	}
	return ""
}

func readInto(l *stringList, read func(string) (string, error)) func(string) error {
	return func(word string) error {
		name, err := read(word)
		if err != nil {
			return err
		}
		return l.Set(name)
	}
}

func notNamed(followed, named []string) []string {
	return slices.DeleteFunc(slices.Clone(followed), func(repo string) bool {
		return sources.IsLocalRepo(repo) || slices.ContainsFunc(named, func(n string) bool { return strings.EqualFold(n, repo) })
	})
}

func firstOwner(asked, followed []string, found *fleet.LocalDiscovery) string {
	if len(asked) == 0 && found != nil {
		if owner := found.Owner(); owner != "" {
			return owner
		}
	}
	if len(followed) == 0 {
		return ""
	}
	owner, _, _ := strings.Cut(followed[0], "/")
	return owner
}
