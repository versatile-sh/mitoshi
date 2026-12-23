package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func redState(jobs, steps int) state {
	v := model.RunView{Run: model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 9}, Title: "Add numbers", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure}}
	for i := range jobs {
		j := model.JobView{Job: model.Job{ID: int64(i + 1), Name: fmt.Sprintf("job %d", i+1), Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess}}
		for n := range steps {
			j.StepViews = append(j.StepViews, model.StepView{Step: model.Step{Number: n + 1, Name: fmt.Sprintf("step %d", n+1), Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess}, DurationS: 3})
		}
		v.Jobs = append(v.Jobs, j)
	}
	red := &v.Jobs[jobs-2]
	red.Name, red.Conclusion = "unit", model.ConclusionFailure
	red.StepViews[steps-2].Name, red.StepViews[steps-2].Conclusion = "Run the tests", model.ConclusionFailure
	v.Diagnosis = &model.Diagnosis{Failures: []model.Failure{{
		JobID: red.ID, StepNumber: steps - 1, Kind: model.FailTest, Title: "TestAdd failed in example.com/calc", File: "calc_test.go", Line: 12,
		Excerpt: []string{"--- FAIL: TestAdd (0.01s)", "    calc_test.go:12: got 3, want 4"}, Hint: "Run it alone.",
	}}}
	s := newState(theme{}, []string{"o/r"})
	s.openRun(v.Run.RunRef)
	s.setView(v)
	return s
}

func TestAFailedRunOpensOnItsCause(t *testing.T) {
	t.Parallel()
	for _, size := range []struct{ w, h int }{{80, 24}, {100, 30}, {140, 50}} {
		out := renderRun(redState(21, 16), size.w, size.h)
		checkBox(t, out, size.w, size.h)
		for _, want := range []string{"why it failed (1)", "TestAdd failed", "calc_test.go:12", "got 3, want 4", "hint: Run it alone.", "steps · unit", "Run the tests"} {
			if !strings.Contains(out, want) {
				t.Errorf("%dx%d does not show %q:\n%s", size.w, size.h, want, out)
			}
		}
		if size.h <= 30 && strings.Contains(out, "\n\n\n") {
			t.Errorf("%dx%d hides steps and leaves lines empty:\n%s", size.w, size.h, out)
		}
	}
}

func TestTheRedStepIsShownWithoutTheCause(t *testing.T) {
	t.Parallel()
	s := redState(4, 16)
	s.view.Diagnosis = nil
	s.job = 2
	out := renderRun(s, 80, 24)
	for _, want := range []string{"Run the tests", "the log of the red job could not be read"} {
		if !strings.Contains(out, want) {
			t.Errorf("the screen does not show %q:\n%s", want, out)
		}
	}
}

func TestEnterOnAJobAsksWhy(t *testing.T) {
	t.Parallel()
	s := redState(4, 3)
	if s.pane != paneDiagnosis || s.view.Jobs[s.job].Name != "unit" {
		t.Fatalf("pane %v, job %d: a failed run opens on its cause", s.pane, s.job)
	}
	s.pane = paneJobs
	s.handleKey("enter")
	if s.pane != paneDiagnosis {
		t.Error("enter on the red job must show why it failed")
	}
	s.pane, s.job = paneJobs, 0
	s.handleKey("enter")
	if s.pane != paneJobs || s.note == "" {
		t.Errorf("enter on a green job: pane %v, note %q", s.pane, s.note)
	}
}

func TestTheCursorStaysWhereThePersonPutIt(t *testing.T) {
	t.Parallel()
	s := redState(4, 3)
	s.pane, s.job = paneJobs, 1
	s.setView(s.view)
	if s.pane != paneJobs || s.job != 1 {
		t.Errorf("a new reading moved the cursor: pane %v, job %d", s.pane, s.job)
	}
}

func TestKeysThatArriveTogetherAllCount(t *testing.T) {
	t.Parallel()
	a, _, _ := testApp(t)
	a.Init()
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("jj")})
	if a.st.cursor != 2 {
		t.Errorf("jj moved to row %d, want 2", a.st.cursor)
	}
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/batch")})
	if !a.st.searching || a.st.query != "batch" {
		t.Errorf("searching %v for %q", a.st.searching, a.st.query)
	}
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" sched"), Paste: true})
	if a.st.query != "batch sched" || len(a.st.visible()) != 1 {
		t.Errorf("a pasted word is part of the search: %q", a.st.query)
	}
	a.st.searching = false
	if _, cmd := a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("quit"), Paste: true}); cmd != nil {
		t.Error("a paste outside of the search is no command")
	}
}

func TestOnePullRequestIsNotSeveral(t *testing.T) {
	t.Parallel()
	s := listState()
	s.screen = screenPRs
	s.setPRs(map[string][]model.PRSummary{"versatile-sh/vtc": {{Number: 1, Title: "one", State: model.PRStateOpen}}})
	if out := renderPRs(s, 80, 10); !strings.Contains(out, "1 open pull request\n") {
		t.Errorf("header: %q", strings.SplitN(out, "\n", 2)[0])
	}
}

func TestTheHubOfTheTerminalReadsLogs(t *testing.T) {
	t.Parallel()
	hub := newLocalHub(github.NewClient("test-token", githubtest.Serve(t).URL), []string{githubtest.Repo})
	v, err := hub.View(context.Background(), githubtest.Repo, githubtest.RunID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if v.Diagnosis == nil || len(v.Diagnosis.Failures) != 1 || !strings.Contains(v.Diagnosis.Failures[0].Title, githubtest.FailedFor) {
		t.Fatalf("diagnosis = %+v", v.Diagnosis)
	}
}
