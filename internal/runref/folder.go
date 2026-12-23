package runref

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
)

// Here is what a folder says about itself: its repository on GitHub, the branch checked out there under its name on GitHub, and its commit.
// Branch is empty when a commit is checked out and no branch.
type Here struct{ Repo, Branch, SHA string }

type runGit func(args ...string) (string, bool)

// Folder reads the clone that dir is in.
func Folder(ctx context.Context, dir string) (Here, error) {
	return folder(func(args ...string) (string, bool) {
		out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).Output()
		return strings.TrimSpace(string(out)), err == nil
	})
}

func folder(git runGit) (Here, error) {
	list, ok := git("remote", "-v")
	if !ok {
		return Here{}, errors.New("this folder is no git repository")
	}
	remotes, order := map[string]string{}, []string{}
	for line := range strings.Lines(list) {
		if f := strings.Fields(line); len(f) >= 2 && remotes[f[0]] == "" {
			remotes[f[0]] = f[1]
			order = append(order, f[0])
		}
	}
	if len(order) == 0 {
		return Here{}, errors.New("this repository has no remote")
	}
	branch, _ := git("symbolic-ref", "--short", "-q", "HEAD")
	sha, _ := git("rev-parse", "-q", "--verify", "HEAD")
	var tracked string
	if branch != "" {
		tracked, _ = git("config", "--get", "branch."+branch+".remote")
	}
	resolved, _ := git("config", "--get-regexp", `^remote\..*\.gh-resolved$`)
	resolved, _, _ = strings.Cut(strings.TrimPrefix(resolved, "remote."), ".gh-resolved")
	for _, name := range append([]string{resolved, tracked, "origin"}, order...) {
		repo, ok := repoOf(remotes[name])
		if !ok {
			continue
		}
		here := Here{Repo: repo, Branch: branch, SHA: sha}
		if tracked != "" && tracked != "." {
			if merge, ok := git("config", "--get", "branch."+branch+".merge"); ok {
				here.Branch = strings.TrimPrefix(merge, "refs/heads/")
			}
		}
		return here, nil
	}
	return Here{}, fmt.Errorf("the remote of this repository, %s, is not on GitHub", withoutLogin(remotes[order[0]]))
}

func repoOf(remote string) (string, bool) {
	host, path := hostAndPath(remote)
	if !strings.Contains(strings.ToLower(host), "github") {
		return "", false
	}
	t, ok := named(Target{}, cutFirst(path), cutRest(path))
	return t.Repo, ok
}

func hostAndPath(remote string) (host, path string) {
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil {
			return "", ""
		}
		return u.Hostname(), strings.Trim(u.Path, "/")
	}
	host, path, _ = strings.Cut(remote, ":")
	return host[strings.LastIndex(host, "@")+1:], strings.Trim(path, "/")
}

func cutFirst(path string) string { first, _, _ := strings.Cut(path, "/"); return first }

func cutRest(path string) string { _, rest, _ := strings.Cut(path, "/"); return rest }

func withoutLogin(remote string) string {
	host, path := hostAndPath(remote)
	if host == "" || path == "" {
		return "a folder"
	}
	return host + "/" + strings.TrimSuffix(path, ".git")
}
