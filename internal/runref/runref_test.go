package runref

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const commit = "027eb08fcc201b05f17f74b4dcfaa562da221b53"

func TestParseTakesWhatAPersonHasAtHand(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]Target{
		"https://github.com/o/r/actions/runs/123":                        {Repo: "o/r", ID: 123},
		"https://github.com/o/r/actions/runs/123/attempts/2":             {Repo: "o/r", ID: 123, Attempt: 2},
		"https://github.com/o/r/actions/runs/123/job/456?pr=7#step:6:12": {Repo: "o/r", ID: 123},
		"https://github.com/o/r/actions/runs/123/workflow":               {Repo: "o/r", ID: 123},
		"github.com/o/r/actions/runs/123":                                {Repo: "o/r", ID: 123},
		"http://127.0.0.1:7788/run/o/r/123/2?tab=summary":                {Repo: "o/r", ID: 123, Attempt: 2},
		"https://mitoshi.example.com/run/o/r/123":                        {Repo: "o/r", ID: 123},
		"http://localhost/run/o/r/123":                                   {Repo: "o/r", ID: 123},
		"https://github.com/run/r/actions/runs/123":                      {Repo: "run/r", ID: 123},
		"123":                            {ID: 123},
		"o/r":                            {Repo: "o/r"},
		"o/r.js":                         {Repo: "o/r.js"},
		"https://github.com/o/r":         {Repo: "o/r"},
		"https://github.com/o/r.git":     {Repo: "o/r"},
		"https://github.com/o/r/actions": {Repo: "o/r"},
		"https://github.com/o/r/actions/workflows/ci.yml?query=branch%3Amain": {Repo: "o/r", Workflow: "ci.yml"},
		"o/r#12":                                {Repo: "o/r", Pull: 12},
		"#12":                                   {Pull: 12},
		"https://github.com/o/r/pull/12/checks": {Repo: "o/r", Pull: 12},
		"https://github.com/o/r/commit/" + commit: {Repo: "o/r", SHA: commit},
		commit:                                  {SHA: commit},
		"https://github.com/o/r/tree/feat/cart": {Repo: "o/r", Branch: "feat/cart"},
		" https://github.com/o/r/actions/runs/123 ": {Repo: "o/r", ID: 123},
	} {
		if got, err := Parse(word); err != nil || got != want {
			t.Errorf("Parse(%q) = %+v, %v, want %+v", word, got, err, want)
		}
	}
	for _, word := range []string{"", "-", "0", "-5", "nope", "o/r/x", "https://github.com/o", "https://github.com/o/r/issues/5", "https://github.com/o/r/actions/runs/abc", "https://github.com/o/r/actions/runs/1/attempts/0", "https://github.com/o/r/pull/x", "ftp://github.com/o/r", "https://github.com/o/<b>"} {
		if got, err := Parse(word); err == nil || !strings.Contains(err.Error(), "owner/name") {
			t.Errorf("Parse(%q) = %+v, %v: a wrong word must say what is right", word, got, err)
		}
	}
}

func clone(t *testing.T, commands ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, c := range append([]string{"init -q -b main", "config user.email eva@example.com", "config user.name Eva", "commit -q --allow-empty --no-gpg-sign -m first"}, commands...) {
		if out, err := exec.Command("git", append([]string{"-C", dir}, strings.Fields(c)...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", c, err, out)
		}
	}
	return dir
}

func TestFolderKnowsItsRepositoryAndBranch(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		git          []string
		repo, branch string
	}{
		"https":            {[]string{"remote add origin https://github.com/o/r.git"}, "o/r", "main"},
		"ssh":              {[]string{"remote add origin git@github.com:o/r.git"}, "o/r", "main"},
		"ssh address":      {[]string{"remote add origin ssh://git@github.com:22/o/r"}, "o/r", "main"},
		"ssh with alias":   {[]string{"remote add origin git@github.com-work:o/r.git"}, "o/r", "main"},
		"enterprise":       {[]string{"remote add origin https://github.example.com/o/r"}, "o/r", "main"},
		"another remote":   {[]string{"remote add mirror https://gitlab.com/o/x", "remote add hub https://github.com/o/r"}, "o/r", "main"},
		"tracked remote":   {[]string{"remote add origin https://github.com/me/r", "remote add upstream https://github.com/o/r", "config branch.main.remote upstream", "config branch.main.merge refs/heads/trunk"}, "o/r", "trunk"},
		"chosen with gh":   {[]string{"remote add origin https://github.com/me/r", "remote add upstream https://github.com/o/r", "config remote.upstream.gh-resolved base"}, "o/r", "main"},
		"a commit, no tip": {[]string{"remote add origin https://github.com/o/r", "checkout -q --detach"}, "o/r", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			here, err := Folder(context.Background(), clone(t, tc.git...))
			if err != nil || here.Repo != tc.repo || here.Branch != tc.branch || len(here.SHA) != 40 {
				t.Errorf("here = %+v, %v", here, err)
			}
		})
	}
	for name, tc := range map[string]struct{ dir, want string }{
		"no git":    {t.TempDir(), "no git repository"},
		"no remote": {clone(t), "no remote"},
		"not here":  {clone(t, "remote add origin https://me:secret@gitlab.com/o/r.git"), "gitlab.com/o/r, is not on GitHub"},
	} {
		if _, err := Folder(context.Background(), tc.dir); err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReadTakesTheFolderForWhatIsNotSaid(t *testing.T) {
	t.Parallel()
	dir := clone(t, "remote add origin https://github.com/o/r")
	ctx := context.Background()
	for words, want := range map[string]Target{
		"":    {Repo: "o/r", Branch: "main"},
		"123": {Repo: "o/r", ID: 123},
		"#12": {Repo: "o/r", Pull: 12},
		"a/b": {Repo: "a/b"},
	} {
		if got, err := Read(ctx, strings.Fields(words), dir); err != nil || got != want {
			t.Errorf("Read(%q) = %+v, %v", words, got, err)
		}
	}
	for words, want := range map[string]string{
		"":     Forms,
		"123":  "123 of which repository",
		"a b":  "one run",
		"nope": "names no run",
	} {
		if _, err := Read(ctx, strings.Fields(words), t.TempDir()); !errors.Is(err, ErrWords) || !strings.Contains(err.Error(), want) {
			t.Errorf("Read(%q) outside of a clone: %v", words, err)
		}
	}
}

type hub struct {
	runs  []model.Run
	asked model.ListOptions
}

func (h *hub) ListRuns(_ context.Context, _ string, opt model.ListOptions) ([]model.Run, error) {
	h.asked = opt
	return h.runs, nil
}

func (h *hub) RunsOf(_ context.Context, _, sha string) ([]model.Run, error) {
	var out []model.Run
	for _, r := range h.runs {
		if r.SHA == sha {
			out = append(out, r)
		}
	}
	return out, nil
}

func (h *hub) HeadOf(_ context.Context, _ string, pull int) (string, error) {
	if pull != 12 {
		return "", errors.New("no such pull request")
	}
	return "bbbbbbbbbb", nil
}

func madeRun(id int64, minute int, sha, workflow, event string, conclusion model.Conclusion) model.Run {
	r := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: id}, SHA: sha, Workflow: workflow, Event: event, Branch: "main", Status: model.StatusCompleted, Conclusion: conclusion, CreatedAt: time.Date(2026, 12, 20, 10, minute, 0, 0, time.UTC)}
	if conclusion == "" {
		r.Status = model.StatusInProgress
	}
	return r
}

func TestFindTakesTheRunThatFailedOfTheNewestCommit(t *testing.T) {
	t.Parallel()
	older := madeRun(1, 0, "aaaaaaaaaa", "CI", "push", model.ConclusionFailure)
	for name, tc := range map[string]struct {
		runs   []model.Run
		want   int64
		others string
	}{
		"the failed one":           {[]model.Run{madeRun(4, 9, "bbbbbbbbbb", "Docs", "push", "success"), madeRun(3, 8, "bbbbbbbbbb", "CI", "push", "failure"), older}, 3, "Docs passed"},
		"ran into its limit":       {[]model.Run{madeRun(4, 9, "bbbbbbbbbb", "Docs", "push", "success"), madeRun(3, 8, "bbbbbbbbbb", "CI", "push", "timed_out"), older}, 3, "Docs passed"},
		"the one still running":    {[]model.Run{madeRun(4, 9, "bbbbbbbbbb", "Docs", "push", "success"), madeRun(3, 8, "bbbbbbbbbb", "CI", "push", ""), older}, 3, "Docs passed"},
		"the newest":               {[]model.Run{madeRun(4, 9, "bbbbbbbbbb", "Docs", "push", "success"), madeRun(3, 8, "bbbbbbbbbb", "CI", "push", "success"), older}, 4, "CI passed"},
		"not one that did not run": {[]model.Run{madeRun(4, 9, "bbbbbbbbbb", "Docs", "push", "skipped"), madeRun(3, 8, "bbbbbbbbbb", "CI", "push", "success"), older}, 3, "Docs skipped"},
		"repaired since":           {[]model.Run{madeRun(4, 9, "bbbbbbbbbb", "CI", "push", "success"), madeRun(3, 8, "bbbbbbbbbb", "CI", "push", "failure"), older}, 4, ""},
	} {
		got, err := Find(context.Background(), &hub{runs: tc.runs}, Target{Repo: "o/r"})
		if err != nil || got.Run.ID != tc.want {
			t.Errorf("%s: run %d, %v", name, got.Run.ID, err)
		}
		said := got.String()
		if !strings.Contains(said, "of o/r on main (bbbbbbb), run ") || tc.others != "" && !strings.HasSuffix(said, "Other runs of this commit: "+tc.others) || tc.others == "" && strings.Contains(said, "Other runs") {
			t.Errorf("%s: %q", name, said)
		}
	}
}

func TestFindAsksForWhatWasNamed(t *testing.T) {
	t.Parallel()
	h := &hub{runs: []model.Run{madeRun(4, 9, "aaaaaaaaaa", "CI", "push", "success"), madeRun(3, 8, "bbbbbbbbbb", "CI", "push", "success")}}
	if _, err := Find(context.Background(), h, Target{Repo: "o/r", Branch: "feat/cart"}); err != nil || h.asked.Branch != "feat/cart" {
		t.Errorf("asked for %+v, %v", h.asked, err)
	}
	if got, err := Find(context.Background(), h, Target{Repo: "o/r", Pull: 12}); err != nil || got.Run.ID != 3 {
		t.Errorf("the run of the pull request = %+v, %v", got, err)
	}
	if _, err := Find(context.Background(), h, Target{Repo: "o/r", Pull: 13}); err == nil {
		t.Error("an unknown pull request must fail")
	}
	for want, target := range map[string]Target{
		"commit 027eb08 of o/r":     {Repo: "o/r", SHA: commit},
		"branch feat/cart of o/r":   {Repo: "o/r", Branch: "feat/cart"},
		"workflow release.yml of o": {Repo: "o/r", Workflow: "release.yml"},
	} {
		if _, err := Find(context.Background(), &hub{}, target); !errors.Is(err, ErrNoRun) || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v without a run: %v", target, err)
		}
	}
}

func TestFindLooksPastTheUpdatesOfDependabot(t *testing.T) {
	t.Parallel()
	const vite, jest = "npm_and_yarn in /web for vite - Update #12", "npm_and_yarn in /web for jest - Update #13"
	updates := []model.Run{
		madeRun(6, 9, "bbbbbbbbbb", jest, "dynamic", "success"), madeRun(5, 8, "bbbbbbbbbb", "go_modules in /. - Update #11", "dynamic", "success"),
		madeRun(4, 7, "bbbbbbbbbb", vite, "dynamic", "failure"),
	}
	for name, tc := range map[string]struct {
		runs []model.Run
		want string
	}{
		"beside a run of the repository": {append(slices.Clone(updates), madeRun(3, 6, "bbbbbbbbbb", "CI", "push", "success")), "CI of o/r on main (bbbbbbb), run 3. Other runs of this commit: Dependabot passed (2 runs), Dependabot failed"},
		"alone":                          {updates, "Dependabot: npm in /web for vite of o/r on main (bbbbbbb), run 4. Other runs of this commit: Dependabot passed (2 runs)"},
	} {
		got, err := Find(context.Background(), &hub{runs: tc.runs}, Target{Repo: "o/r"})
		if err != nil || got.String() != tc.want {
			t.Errorf("%s: %s, %v\nwant %s", name, got, err, tc.want)
		}
	}
}
