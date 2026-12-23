// Package runref finds the run a person means when they give an address, a number, a pull request or a repository, or nothing inside a clone.
package runref

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Forms says in words what may stand for a run.
const Forms = "the address or the number of a run, a pull request (owner/name#12), owner/name for its newest run, or nothing in a clone of it"

// Example is the address of a run, for the help and the messages of a command.
const Example = "https://github.com/owner/name/actions/runs/123"

// Target is what somebody named: one run when ID is set, and otherwise the newest run of what the other fields say.
type Target struct {
	Repo     string
	ID       int64
	Attempt  int
	Branch   string
	SHA      string
	Pull     int
	Workflow string
}

// Exact reports whether t is one run already, so that nothing has to be looked up.
func (t Target) Exact() bool { return t.Repo != "" && t.ID > 0 }

// Whole reports whether t is a repository and names nothing in it.
func (t Target) Whole() bool { return t == Target{Repo: t.Repo} }

var (
	repoWord   = regexp.MustCompile(`^[A-Za-z0-9][\w-]*/[\w.-]+$`)
	pullWord   = regexp.MustCompile(`^([A-Za-z0-9][\w-]*/[\w.-]+)?#([1-9][0-9]*)$`)
	commitWord = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// Parse reads one word. A number, a commit or #12 leaves Repo empty: they mean the repository of the folder.
func Parse(word string) (Target, error) {
	word = strings.TrimSpace(word)
	if id, err := strconv.ParseInt(word, 10, 64); err == nil && id > 0 {
		return Target{ID: id}, nil
	}
	if m := pullWord.FindStringSubmatch(word); m != nil {
		if n, err := strconv.Atoi(m[2]); err == nil {
			return Target{Repo: m[1], Pull: n}, nil
		}
	}
	if commitWord.MatchString(word) {
		return Target{SHA: word}, nil
	}
	if repoWord.MatchString(word) {
		return Target{Repo: strings.TrimSuffix(word, ".git")}, nil
	}
	if t, ok := address(word); ok {
		return t, nil
	}
	return Target{}, fmt.Errorf("%q names no run; give %s", word, Forms)
}

func address(raw string) (Target, bool) {
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || !strings.ContainsAny(u.Host, ".:") && u.Host != "localhost" {
		return Target{}, false
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segs) >= 4 && segs[0] == "run" {
		if id, ok := number(segs, 3); ok {
			attempt, _ := number(segs, 4)
			return named(Target{ID: id, Attempt: int(attempt)}, segs[1], segs[2])
		}
	}
	if len(segs) < 2 {
		return Target{}, false
	}
	t, ok := onGitHub(segs[2:])
	if !ok {
		return Target{}, false
	}
	return named(t, segs[0], segs[1])
}

func named(t Target, owner, name string) (Target, bool) {
	t.Repo = owner + "/" + strings.TrimSuffix(name, ".git")
	return t, repoWord.MatchString(t.Repo)
}

func onGitHub(segs []string) (Target, bool) {
	at := func(i int) string {
		if i < len(segs) {
			return segs[i]
		}
		return ""
	}
	switch kind, rest := at(0), at(1); {
	case kind == "":
		return Target{}, true
	case kind == "actions" && rest == "runs" && at(2) != "":
		id, ok := number(segs, 2)
		t := Target{ID: id}
		if at(3) == "attempts" {
			attempt, numbered := number(segs, 4)
			t.Attempt, ok = int(attempt), ok && numbered
		}
		return t, ok
	case kind == "actions" && rest == "workflows":
		return Target{Workflow: at(2)}, true
	case kind == "actions" && (rest == "" || rest == "runs"):
		return Target{}, true
	case kind == "pull":
		n, ok := number(segs, 1)
		return Target{Pull: int(n)}, ok
	case kind == "commit" && rest != "":
		return Target{SHA: rest}, true
	case (kind == "tree" || kind == "commits") && rest != "":
		return Target{Branch: strings.Join(segs[1:], "/")}, true
	}
	return Target{}, false
}

func number(segs []string, i int) (int64, bool) {
	if i >= len(segs) {
		return 0, false
	}
	n, err := strconv.ParseInt(segs[i], 10, 64)
	return n, err == nil && n > 0
}

// ErrWords marks words that name no run, a mistake in the command and not a failure at run time.
var ErrWords = errors.New("no run is named")

type wordsError struct{ error }

func (e wordsError) Is(target error) bool { return target == ErrWords }

// Read turns the words of a command into a target: one word, or none for the newest run of the branch checked out in dir.
// The errors of wrong words match ErrWords.
func Read(ctx context.Context, words []string, dir string) (Target, error) {
	if len(words) > 1 {
		return Target{}, wordsError{fmt.Errorf("it takes one run, and there are %d words", len(words))}
	}
	var t Target
	if len(words) == 1 {
		var err error
		if t, err = Parse(words[0]); err != nil {
			return Target{}, wordsError{err}
		}
		if t.Repo != "" {
			return t, nil
		}
	}
	here, err := Folder(ctx, dir)
	switch {
	case err != nil && len(words) == 1:
		return Target{}, wordsError{fmt.Errorf("%s of which repository? %w; give the whole address, %s", words[0], err, Example)}
	case err != nil:
		return Target{}, wordsError{fmt.Errorf("%w; give %s", err, Forms)}
	case len(words) == 1:
		t.Repo = here.Repo
	case here.Branch == "":
		return Target{Repo: here.Repo, SHA: here.SHA}, nil
	default:
		return Target{Repo: here.Repo, Branch: here.Branch}, nil
	}
	return t, nil
}
