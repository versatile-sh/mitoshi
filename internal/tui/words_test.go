package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/runref"
)

func TestTheFolderSaysWhatToShow(t *testing.T) {
	t.Parallel()
	ctx, clone := context.Background(), githubtest.Clone(t)
	for words, want := range map[string]runref.Target{
		"":       {Repo: githubtest.Repo},
		"#12":    {Repo: githubtest.Repo, Pull: 12},
		"71":     {Repo: githubtest.Repo, ID: 71},
		"o/r":    {Repo: "o/r"},
		"o/r#12": {Repo: "o/r", Pull: 12},
	} {
		if got, err := asked(ctx, strings.Fields(words), clone); err != nil || got != want {
			t.Errorf("%q shows %+v, %v, want %+v", words, got, err, want)
		}
	}
	if _, err := asked(ctx, nil, t.TempDir()); err == nil || !strings.Contains(err.Error(), "say what to show: owner/name") {
		t.Errorf("outside of a clone: %v", err)
	}
}

func TestAPullRequestOpensItsRun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	hub := newLocalHub(github.NewClient("test-token", githubtest.Serve(t).URL), []string{githubtest.Repo})
	if start, err := startOf(ctx, hub.src, runref.Target{Repo: githubtest.Repo}); start != nil || err != nil {
		t.Errorf("a repository opens its list, not %+v, %v", start, err)
	}
	for _, target := range []runref.Target{{Repo: githubtest.Repo, Pull: githubtest.Pull}, {Repo: githubtest.Repo, ID: githubtest.RunID}} {
		if start, err := startOf(ctx, hub.src, target); err != nil || start == nil || start.ID != githubtest.RunID || start.Repo != githubtest.Repo {
			t.Errorf("%+v opens %+v, %v", target, start, err)
		}
	}
	var said *github.Explanation
	if _, err := startOf(ctx, hub.src, runref.Target{Repo: githubtest.Private, Pull: 1}); !errors.As(err, &said) {
		t.Errorf("a repository that cannot be read: %v", err)
	}
}

func TestARunThatCannotBeOpenedKeepsSayingWhy(t *testing.T) {
	t.Parallel()
	const why, wait = "GitHub knows no such run or repository", "loading run"
	a, _, _ := testApp(t)
	shows := func(when, text, not string, msg tea.Msg) {
		t.Helper()
		if msg != nil {
			a.Update(msg)
		}
		if out := renderRun(a.st, 100, 12); strings.Count(out, text) != 1 || strings.Contains(out, not) {
			t.Errorf("%s:\n%s", when, out)
		}
	}
	gone, there := model.RunRef{Repo: "versatile-sh/vtc", ID: 404}, model.RunRef{Repo: "versatile-sh/vtc", ID: 5}
	refused := viewMsg{ref: gone, err: errors.New(why)}
	a.st.openRun(gone)
	shows("before an answer", wait, why, nil)
	shows("after the refusal", why, wait, refused)
	shows("after the next list of runs", why, wait, eventMsg{repo: gone.Repo, ev: model.Event{Type: model.EventRuns, Data: fixtureSummaries()}})
	a.st.openRun(there)
	shows("another run was opened", wait, why, nil)
	shows("the refusal of the run before comes late", wait, why, refused)
	view := fixtureView(t)
	view.Run.ID = there.ID
	shows("the run is there", view.Run.Title, wait, viewMsg{ref: there, view: view})
	shows("it cannot be read again", why, wait, viewMsg{ref: there, err: errors.New(why)})
}

func TestARepositoryThatCannotBeReadSaysWhy(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	hub := newLocalHub(github.NewClient("test-token", githubtest.Serve(t).URL), []string{githubtest.Private})
	go func() { _ = hub.Run(ctx) }()
	heard := make(chan tea.Msg, 1)
	go hub.tell(ctx, func(m tea.Msg) { heard <- m })
	a, _, _ := testApp(t)
	a.st = newState(theme{}, []string{githubtest.Private, "o/r"})
	if out := renderRuns(a.st, 80, 24); !strings.Contains(out, "loading runs") {
		t.Errorf("before the first answer:\n%s", out)
	}
	select {
	case m := <-heard:
		a.Update(m)
	case <-ctx.Done():
		t.Fatal("nobody says that the list could not be read")
	}
	const why = "o/secret: GitHub knows no such run or repository"
	if out := renderRuns(a.st, 80, 24); !strings.Contains(out, why) || strings.Contains(out, "loading runs") {
		t.Errorf("the list hides the reason:\n%s", out)
	}
	a.st.setRuns("o/r", []model.RunSummary{{RunRef: model.RunRef{Repo: "o/r", ID: 1}, Title: "one"}})
	if out := renderRuns(a.st, 80, 24); !strings.Contains(out, why) || !strings.Contains(out, "one") {
		t.Errorf("beside the runs of another repository:\n%s", out)
	}
	hub.listed(githubtest.Private, nil)
	for a.st.problem() != "" {
		select {
		case m := <-heard:
			a.Update(m)
		case <-ctx.Done():
			t.Fatalf("the reason stays after the list was read: %s", a.st.problem())
		}
	}
}
