package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func fixturePRs() map[string][]model.PRSummary {
	mk := func(n int, title, state string, draft bool, checks model.CheckRollup, ageMin int) model.PRSummary {
		return model.PRSummary{
			Repo: "versatile-sh/vtc", Number: n, Title: title, Author: "ana", Branch: fmt.Sprintf("feat/%d", n),
			Base: "main", State: state, Draft: draft, UpdatedAt: fixedNow.Add(-time.Duration(ageMin) * time.Minute), Checks: checks,
		}
	}
	return map[string][]model.PRSummary{"versatile-sh/vtc": {
		mk(11, "feat: batch scheduler", model.PRStateOpen, false, model.CheckRollup{Total: 12, Success: 10, Failure: 2, State: model.RollupFailure}, 5),
		mk(12, "fix: cache key", model.PRStateOpen, false, model.CheckRollup{Total: 8, Success: 8, State: model.RollupSuccess}, 50),
		mk(13, "wip: sharding", model.PRStateOpen, true, model.CheckRollup{Total: 4, Success: 1, Running: 3, State: model.RollupRunning}, 90),
	}}
}

type fakePRs struct{ rows map[string][]model.PRSummary }

func (f fakePRs) PullRequests(_ context.Context, repo, _ string, _ int) ([]model.PRSummary, error) {
	return f.rows[repo], nil
}

func (f fakePRs) PullRequest(context.Context, string, int) (model.PRSummary, error) {
	return model.PRSummary{}, nil
}

func (f fakePRs) Checks(context.Context, string, string, string) ([]model.Check, error) {
	return nil, nil
}

func (f fakePRs) OpenPRCount(context.Context, string) (int, error) { return 0, nil }

func (f fakePRs) DefaultBranch(context.Context, string) (string, error) { return "main", nil }

func prState() state {
	s := listState()
	s.screen = screenPRs
	s.setPRs(fixturePRs())
	return s
}

func TestRenderPRsGolden(t *testing.T) {
	t.Parallel()
	for _, size := range []struct{ w, h int }{{80, 12}, {140, 12}} {
		t.Run(fmt.Sprintf("%dx%d", size.w, size.h), func(t *testing.T) {
			t.Parallel()
			out := renderPRs(prState(), size.w, size.h)
			checkBox(t, out, size.w, size.h)
			golden(t, fmt.Sprintf("prs-%d", size.w), out)
			for _, want := range []string{"mitoshi", "#11", "✘ 10/12", "✔ 8/8", "● 1/4", "draft", "3 open pull requests"} {
				if !strings.Contains(out, want) {
					t.Errorf("render lacks %q", want)
				}
			}
		})
	}
}

func TestRenderPRsNarrowAndEmpty(t *testing.T) {
	t.Parallel()
	for _, w := range []int{20, 40, 60, 80} {
		checkBox(t, renderPRs(prState(), w, 10), w, 10)
	}
	s := listState()
	s.screen = screenPRs
	if out := renderPRs(s, 80, 8); !strings.Contains(out, "no open pull requests") {
		t.Errorf("empty: %q", out)
	}
}

func TestPRsKeysAndSort(t *testing.T) {
	t.Parallel()
	s := listState()
	if a := s.handleKey("p"); a.kind != actPRs || s.screen != screenPRs {
		t.Fatalf("p: %+v screen=%v", a, s.screen)
	}
	s.setPRs(fixturePRs())
	if rows := s.visiblePRs(); rows[0].Number != 11 {
		t.Fatalf("most recent first, got #%d", rows[0].Number)
	}
	keys(&s, "j", "j", "j", "j")
	if s.prCursor != 2 {
		t.Fatalf("cursor = %d", s.prCursor)
	}
	if a := s.handleKey("r"); a.kind != actPRs {
		t.Errorf("r: %+v", a)
	}
	if a := s.handleKey("q"); a.kind != actNone || s.screen != screenRuns {
		t.Errorf("q: %+v screen=%v", a, s.screen)
	}
}

func TestAppFetchesPRsOnP(t *testing.T) {
	t.Parallel()
	a, _, _ := testApp(t)
	a.prs = fakePRs{rows: fixturePRs()}
	cmd := press(a, "p")
	if cmd == nil {
		t.Fatal("p must fetch pull requests")
	}
	msg, ok := cmd().(prsMsg)
	if !ok || len(msg.rows["versatile-sh/vtc"]) != 3 {
		t.Fatalf("msg = %#v", msg)
	}
	a.Update(msg)
	if out := a.View(); !strings.Contains(out, "#12") {
		t.Errorf("view lacks the pull requests:\n%s", out)
	}
	var _ tea.Model = a
}

func TestAppPRsUnavailableWithoutSource(t *testing.T) {
	t.Parallel()
	a, _, _ := testApp(t)
	msg, ok := press(a, "p")().(noteMsg)
	if !ok || msg.err == "" {
		t.Fatalf("msg = %#v", msg)
	}
}
