package tui

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func keys(s *state, ks ...string) []action {
	out := make([]action, 0, len(ks))
	for _, k := range ks {
		out = append(out, s.handleKey(k))
	}
	return out
}

func TestRunsListNavigationAndOpen(t *testing.T) {
	t.Parallel()
	s := listState()
	keys(&s, "j", "j")
	if s.cursor != 2 {
		t.Fatalf("cursor = %d", s.cursor)
	}
	keys(&s, "k")
	if s.cursor != 1 {
		t.Fatalf("cursor = %d", s.cursor)
	}
	keys(&s, "G")
	if s.cursor != 4 {
		t.Fatalf("G: cursor = %d", s.cursor)
	}
	keys(&s, "j")
	if s.cursor != 4 {
		t.Fatalf("cursor passed the end: %d", s.cursor)
	}
	keys(&s, "g")
	act := s.handleKey("enter")
	if act.kind != actOpen || act.ref.ID != 5 {
		t.Fatalf("enter: %+v (newest run is #5, created one minute ago)", act)
	}
}

func TestRunsListFilters(t *testing.T) {
	t.Parallel()
	cases := map[string][]int64{
		"a": {5, 1, 2, 3, 4},
		"r": {5, 1},
		"f": {2},
		"s": {3},
	}
	for key, want := range cases {
		s := listState()
		s.handleKey("j")
		s.handleKey(key)
		if s.cursor != 0 {
			t.Errorf("%s: filter must reset the cursor", key)
		}
		var got []int64
		for _, r := range s.visible() {
			got = append(got, r.ID)
		}
		if len(got) != len(want) {
			t.Errorf("%s: got %v, want %v", key, got, want)
			continue
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s: got %v, want %v", key, got, want)
			}
		}
	}
}

func TestRunsListSearch(t *testing.T) {
	t.Parallel()
	s := listState()
	keys(&s, "/", "d", "o", "c", "s")
	if !s.searching || s.query != "docs" {
		t.Fatalf("searching=%v query=%q", s.searching, s.query)
	}
	if rows := s.visible(); len(rows) != 1 || rows[0].ID != 4 {
		t.Fatalf("rows = %+v", rows)
	}
	keys(&s, "backspace")
	if s.query != "doc" {
		t.Fatalf("query = %q", s.query)
	}
	keys(&s, "enter")
	if s.searching || s.query != "doc" {
		t.Fatalf("enter must keep the query and leave the input: %v %q", s.searching, s.query)
	}
	if got := s.handleKey("a"); got.kind != actNone || s.filter != filterAll {
		t.Fatalf("a after search: %+v", got)
	}
	keys(&s, "esc")
	if s.query != "" {
		t.Fatalf("esc must clear the query, got %q", s.query)
	}
	keys(&s, "/", "x", "esc")
	if s.searching || s.query != "" {
		t.Fatalf("esc in the input must clear it: %v %q", s.searching, s.query)
	}
}

func TestSearchTypedLettersAreNotCommands(t *testing.T) {
	t.Parallel()
	s := listState()
	acts := keys(&s, "/", "q", "r", "f", "j")
	for _, a := range acts {
		if a.kind != actNone {
			t.Fatalf("a typed letter triggered %+v", a)
		}
	}
	if s.query != "qrfj" || s.filter != filterAll {
		t.Fatalf("query=%q filter=%v", s.query, s.filter)
	}
}

func TestQuitFromListAndCtrlC(t *testing.T) {
	t.Parallel()
	s := listState()
	if a := s.handleKey("q"); a.kind != actQuit {
		t.Errorf("q on the list: %+v", a)
	}
	s = runState(t)
	if a := s.handleKey("ctrl+c"); a.kind != actQuit {
		t.Errorf("ctrl+c on a run: %+v", a)
	}
}

func TestRunScreenPanesAndSelection(t *testing.T) {
	t.Parallel()
	s := runState(t)
	if s.pane != paneJobs {
		t.Fatalf("pane = %v", s.pane)
	}
	keys(&s, "j", "j", "j")
	if s.job != 3 {
		t.Fatalf("job = %d", s.job)
	}
	keys(&s, "tab")
	if s.pane != paneFindings {
		t.Fatalf("pane = %v", s.pane)
	}
	keys(&s, "j")
	if s.finding != 1 && len(s.view.Analysis.Findings) > 1 {
		t.Fatalf("finding = %d", s.finding)
	}
	if s.job != 3 {
		t.Fatalf("job moved while findings had focus: %d", s.job)
	}
	keys(&s, "tab")
	if s.pane != paneDiagnosis {
		t.Fatalf("pane = %v, want diagnosis", s.pane)
	}
	keys(&s, "tab")
	if s.pane != paneJobs {
		t.Fatalf("tab must wrap, pane = %v", s.pane)
	}
	keys(&s, "shift+tab", "shift+tab")
	if s.pane != paneFindings {
		t.Fatalf("shift+tab: pane = %v", s.pane)
	}
	for range 100 {
		s.handleKey("k")
	}
	if s.finding != 0 {
		t.Fatalf("finding below zero: %d", s.finding)
	}
	keys(&s, "tab", "tab")
	for range 100 {
		s.handleKey("j")
	}
	if s.job != len(s.view.Jobs)-1 {
		t.Fatalf("job = %d, want last", s.job)
	}
}

func TestRunScreenBackCopyHelp(t *testing.T) {
	t.Parallel()
	s := runState(t)
	if a := s.handleKey("c"); a.kind != actCopy {
		t.Errorf("c: %+v", a)
	}
	s.handleKey("?")
	if !s.help {
		t.Fatal("? must open help")
	}
	if a := s.handleKey("q"); a.kind != actNone || s.screen != screenRun || s.help {
		t.Errorf("q in help must only close help: %+v screen=%v help=%v", a, s.screen, s.help)
	}
	if a := s.handleKey("q"); a.kind != actBack || s.screen != screenRuns {
		t.Errorf("q: %+v screen=%v", a, s.screen)
	}
}

func TestSetViewIgnoresOtherRuns(t *testing.T) {
	t.Parallel()
	s := runState(t)
	other := fixtureView(t)
	other.Run.ID = 7
	other.Run.Title = "other"
	s.setView(other)
	if s.view.Run.Title == "other" {
		t.Error("a view of another run replaced the open one")
	}
	s.handleKey("q")
	s.setView(fixtureView(t))
	if s.screen != screenRuns {
		t.Error("a late view must not reopen the run screen")
	}
}

func TestOpenRunResetsSelection(t *testing.T) {
	t.Parallel()
	s := runState(t)
	keys(&s, "j", "j", "tab", "j")
	s.openRun(s.ref)
	if s.job != 0 || s.finding != 0 || s.pane != paneJobs || s.loaded {
		t.Errorf("state not reset: %+v", s)
	}
}

func TestEventsUpdateState(t *testing.T) {
	t.Parallel()
	s := newState(theme{}, []string{"versatile-sh/vtc"})
	s.applyEvent("versatile-sh/vtc", model.Event{Type: model.EventRuns, Data: fixtureSummaries()})
	if len(s.visible()) != 5 {
		t.Fatalf("rows = %d", len(s.visible()))
	}
	v := fixtureView(t)
	s.openRun(v.Run.RunRef)
	s.applyEvent("versatile-sh/vtc", model.Event{Type: model.EventRunView, Data: v})
	if !s.loaded || len(s.view.Jobs) != 28 {
		t.Fatalf("loaded=%v jobs=%d", s.loaded, len(s.view.Jobs))
	}
	s.applyEvent("versatile-sh/vtc", model.Event{Type: model.EventRuns, Data: "not rows"})
	if len(s.visible()) != 5 {
		t.Error("a malformed event changed the list")
	}
}

func TestClampWhenRowsShrink(t *testing.T) {
	t.Parallel()
	s := listState()
	keys(&s, "G")
	s.setRuns("versatile-sh/vtc", fixtureSummaries()[:2])
	if s.cursor != 1 {
		t.Errorf("cursor = %d", s.cursor)
	}
	s.setRuns("versatile-sh/vtc", nil)
	if s.cursor != 0 {
		t.Errorf("cursor = %d", s.cursor)
	}
}

func TestHelpListsKeys(t *testing.T) {
	t.Parallel()
	s := listState()
	s.handleKey("?")
	out := renderRuns(s, 100, 24)
	for _, want := range []string{"enter", "a r f s", "search"} {
		if !strings.Contains(out, want) {
			t.Errorf("runs help lacks %q", want)
		}
	}
	rs := runState(t)
	rs.handleKey("?")
	out = renderRun(rs, 100, 24)
	for _, want := range []string{"tab", "OSC 52", "esc"} {
		if !strings.Contains(out, want) {
			t.Errorf("run help lacks %q", want)
		}
	}
}

func TestRunsListSearchIsBounded(t *testing.T) {
	t.Parallel()
	s := listState()
	keys(&s, "/")
	for i := 0; i < maxQuery+20; i++ {
		keys(&s, "x")
	}
	if got := len([]rune(s.query)); got != maxQuery {
		t.Fatalf("query length = %d, want %d", got, maxQuery)
	}
}
