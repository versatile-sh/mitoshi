package runref

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	looked   = 30
	shaWidth = 7
)

var (
	// ErrNoRun marks a target that has no run.
	ErrNoRun = errors.New("no run")
	// ErrHere marks a target that GitHub does not know, because mitoshi run made it on this machine.
	ErrHere = errors.New("is a run of this machine, and GitHub does not know it; mitoshi serve --open shows it, under Runs, Local")
)

// OnGitHub refuses a target that mitoshi run made.
func (t Target) OnGitHub() error {
	if strings.HasPrefix(strings.ToLower(t.Repo), "local/") {
		return fmt.Errorf("%s %w", t.Repo, ErrHere)
	}
	return nil
}

// Lister reads the runs that Find chooses from.
type Lister interface {
	ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error)
	RunsOf(ctx context.Context, repo, sha string) ([]model.Run, error)
	HeadOf(ctx context.Context, repo string, pull int) (string, error)
}

// Found is the run that a target means, and the newest runs of the other workflows of the same commit.
type Found struct {
	Run    model.Run
	Others []model.Run
}

// Find looks up the newest commit of t that has runs, and takes its run that failed; without one the run that still goes, and else the newest.
func Find(ctx context.Context, from Lister, t Target) (Found, error) {
	if err := t.OnGitHub(); err != nil {
		return Found{}, err
	}
	sha := t.SHA
	if t.Pull > 0 {
		var err error
		if sha, err = from.HeadOf(ctx, t.Repo, t.Pull); err != nil {
			return Found{}, err
		}
	}
	var runs []model.Run
	var err error
	if sha != "" {
		runs, err = from.RunsOf(ctx, t.Repo, sha)
	} else {
		runs, err = from.ListRuns(ctx, t.Repo, model.ListOptions{Branch: t.Branch, Workflow: t.Workflow, Limit: looked})
	}
	if err != nil {
		return Found{}, err
	}
	if len(runs) == 0 {
		return Found{}, fmt.Errorf("%w on GitHub for %s", ErrNoRun, t.words())
	}
	return choose(runs), nil
}

// Target returns the run that was found as one that needs no look-up.
func (f Found) Target() Target {
	return Target{Repo: f.Run.Repo, ID: f.Run.ID, Attempt: f.Run.Attempt}
}

func (t Target) words() string {
	switch {
	case t.Pull > 0:
		return "pull request " + t.Repo + "#" + strconv.Itoa(t.Pull)
	case t.SHA != "":
		return "commit " + short(t.SHA) + " of " + t.Repo
	case t.Branch != "":
		return "branch " + t.Branch + " of " + t.Repo
	case t.Workflow != "":
		return "workflow " + t.Workflow + " of " + t.Repo
	}
	return t.Repo
}

func short(sha string) string { return sha[:min(len(sha), shaWidth)] }

func choose(runs []model.Run) Found {
	runs = slices.Clone(runs)
	slices.SortStableFunc(runs, func(a, b model.Run) int { return b.CreatedAt.Compare(a.CreatedAt) })
	sha := runs[0].SHA
	seen := map[[2]string]bool{}
	runs = slices.DeleteFunc(runs, func(r model.Run) bool {
		key := [2]string{r.Workflow, r.Event}
		again := seen[key]
		seen[key] = seen[key] || r.SHA == sha
		return again || r.SHA != sha
	})
	first := slices.MinFunc(runs, func(a, b model.Run) int {
		return cmp.Or(update(a)-update(b), order(a)-order(b))
	})
	return Found{Run: first, Others: slices.DeleteFunc(runs, func(r model.Run) bool { return r.ID == first.ID })}
}

func update(r model.Run) int {
	if model.WorkflowOf(r.Workflow) == model.Dependabot {
		return 1
	}
	return 0
}

func order(r model.Run) int {
	switch {
	case r.Conclusion.Failed():
		return 0
	case r.Status != model.StatusCompleted:
		return 1
	case model.NeverRan(r.Conclusion):
		return 3
	}
	return 2
}

// String says which run it is and how the others of its commit ended, for a person who did not name it exactly.
func (f Found) String() string {
	said := fmt.Sprintf("%s of %s", model.WorkflowInWords(f.Run.Workflow), f.Run.Repo)
	if f.Run.Branch != "" {
		said += " on " + f.Run.Branch
	}
	if f.Run.SHA != "" {
		said += " (" + short(f.Run.SHA) + ")"
	}
	said += ", run " + strconv.FormatInt(f.Run.ID, 10)
	if len(f.Others) == 0 {
		return said
	}
	var others []string
	times := map[string]int{}
	for _, r := range f.Others {
		how := model.WorkflowOf(r.Workflow) + " " + outcome(r)
		if times[how]++; times[how] == 1 {
			others = append(others, how)
		}
	}
	for i, how := range others {
		if n := times[how]; n > 1 {
			others[i] = fmt.Sprintf("%s (%d runs)", how, n)
		}
	}
	return said + ". Other runs of this commit: " + strings.Join(others, ", ")
}

func outcome(r model.Run) string {
	switch {
	case r.Status == model.StatusInProgress:
		return "is running"
	case r.Status != model.StatusCompleted:
		return "is waiting"
	case r.Conclusion == model.ConclusionSuccess:
		return "passed"
	case r.Conclusion == model.ConclusionFailure:
		return "failed"
	case r.Conclusion == "":
		return "ended"
	}
	return strings.ReplaceAll(string(r.Conclusion), "_", " ")
}
