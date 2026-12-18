package tui

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func testApp(t *testing.T) (*app, *fakeHub, *bytes.Buffer) {
	t.Helper()
	v := fixtureView(t)
	v.Run.ID = 5
	hub := &fakeHub{runs: map[string][]model.RunSummary{"versatile-sh/vtc": fixtureSummaries()}, view: v}
	out := &bytes.Buffer{}
	a := newApp(context.Background(), hub, env{getenv: func(string) string { return "" }, clock: func() time.Time { return fixedNow }}, []string{"versatile-sh/vtc"}, out, nil)
	a.st.th = theme{}
	a.tmux = false
	a.feed = &feed{hub: hub, send: func(tea.Msg) {}}
	return a, hub, out
}

func press(a *app, k string) tea.Cmd {
	var msg tea.KeyMsg
	switch k {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
	_, cmd := a.Update(msg)
	return cmd
}

func TestAppOpenWatchBackUnwatch(t *testing.T) {
	t.Parallel()
	a, hub, _ := testApp(t)
	a.Init()
	if len(a.st.visible()) != 5 {
		t.Fatalf("Init must load the poller's runs, got %d", len(a.st.visible()))
	}
	cmd := press(a, "enter")
	if a.st.screen != screenRun || cmd == nil {
		t.Fatalf("screen=%v cmd=%v", a.st.screen, cmd)
	}
	if len(hub.subs) != 1 || hub.subs[0] != 5 {
		t.Fatalf("subs = %v", hub.subs)
	}
	msg := cmd()
	vm, ok := msg.(viewMsg)
	if !ok {
		t.Fatalf("fetch returned %T", msg)
	}
	a.Update(vm)
	if !a.st.loaded {
		t.Fatal("view message did not load the run")
	}
	if !strings.Contains(a.View(), "jobs (28)") {
		t.Error("run screen not rendered")
	}
	press(a, "q")
	if a.st.screen != screenRuns || len(hub.closed) != 1 {
		t.Fatalf("screen=%v closed=%v", a.st.screen, hub.closed)
	}
}

func TestAppQuitStopsWatching(t *testing.T) {
	t.Parallel()
	a, hub, _ := testApp(t)
	a.Init()
	press(a, "enter")
	_, cmd := a.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c must quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("quit command did not quit")
	}
	if len(hub.closed) != 1 {
		t.Errorf("closed = %v", hub.closed)
	}
}

func TestAppTickAdvancesClock(t *testing.T) {
	t.Parallel()
	a, _, _ := testApp(t)
	at := fixedNow.Add(time.Second)
	_, cmd := a.Update(tickMsg(at))
	if cmd == nil || !a.st.now.Equal(at) || a.st.frame != 1 {
		t.Errorf("now=%v frame=%d cmd=%v", a.st.now, a.st.frame, cmd)
	}
}

func TestAppWindowSizeDrivesRender(t *testing.T) {
	t.Parallel()
	a, _, _ := testApp(t)
	a.Init()
	a.Update(tea.WindowSizeMsg{Width: 90, Height: 15})
	checkBox(t, a.View(), 90, 15)
}

func TestAppEventMessageRefreshesList(t *testing.T) {
	t.Parallel()
	a, _, _ := testApp(t)
	a.Update(eventMsg{repo: "versatile-sh/vtc", ev: model.Event{Type: model.EventRuns, Data: fixtureSummaries()[:1]}})
	if len(a.st.visible()) != 1 {
		t.Errorf("rows = %d", len(a.st.visible()))
	}
}

func TestAppCopyWritesOSC52OfTheAnalysis(t *testing.T) {
	t.Parallel()
	a, _, out := testApp(t)
	a.Init()
	cmd := press(a, "enter")
	vm := cmd().(viewMsg)
	a.Update(vm)
	if !a.st.loaded {
		t.Fatal("view not loaded")
	}
	cmd = press(a, "c")
	if cmd == nil {
		t.Fatal("c must return a command")
	}
	msg, ok := cmd().(noteMsg)
	if !ok || msg.err != "" {
		t.Fatalf("copy result %+v", msg)
	}
	got := out.String()
	if !strings.HasPrefix(got, "\x1b]52;c;") || !strings.HasSuffix(got, "\x07") {
		t.Fatalf("not an OSC 52 sequence: %q", got[:min(len(got), 20)])
	}
	payload := strings.TrimSuffix(strings.TrimPrefix(got, "\x1b]52;c;"), "\x07")
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		t.Fatal(err)
	}
	var an model.Analysis
	if err := json.Unmarshal(raw, &an); err != nil {
		t.Fatal(err)
	}
	if an.Schema != model.SchemaVersion || an.Run.ID != a.st.view.Analysis.Run.ID {
		t.Errorf("analysis = %+v", an.Run)
	}
	a.Update(msg)
	if !strings.Contains(a.View(), "copied analysis JSON") {
		t.Error("the footer must confirm the copy")
	}
}

func TestOSC52TmuxWrapAndLimit(t *testing.T) {
	t.Parallel()
	seq, err := osc52([]byte("hi"), true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(seq, "\x1bPtmux;\x1b\x1b]52;c;aGk=") || !strings.HasSuffix(seq, "\x1b\\") {
		t.Errorf("tmux wrap = %q", seq)
	}
	if _, err := osc52(make([]byte, maxOSC52), false); err == nil {
		t.Error("an oversize payload must be refused")
	}
}

func TestRepoListValidation(t *testing.T) {
	t.Parallel()
	var r repoList
	for _, bad := range []string{"", "x", "/x", "x/", "a/b/c"} {
		if err := r.Set(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if err := r.Set("o/r"); err != nil || len(r) != 1 {
		t.Errorf("valid repo rejected: %v", err)
	}
}

func TestMainRejectsBadUsage(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"not-a-url"}, {"--repo", "bad"}, {"https://github.com/o/r/actions/runs/1", "https://github.com/o/r/actions/runs/2"}} {
		var out, errb bytes.Buffer
		if code := Main(context.Background(), args, &out, &errb); code != 2 {
			t.Errorf("%v: exit %d, want 2 (%s)", args, code, errb.String())
		}
	}
}

func TestAppCopyReadsTheAnalysisBeforeTheCommandRuns(t *testing.T) {
	t.Parallel()
	a, _, out := testApp(t)
	a.Init()
	a.Update(press(a, "enter")().(viewMsg))
	cmd := press(a, "c")
	a.st.view = model.RunView{}
	done := make(chan tea.Msg)
	go func() { done <- cmd() }()
	for i := 0; i < 200; i++ {
		a.Update(tea.WindowSizeMsg{Width: 80 + i%5, Height: 24})
		a.Update(tickMsg(fixedNow))
	}
	if msg := (<-done).(noteMsg); msg.err != "" {
		t.Fatalf("copy result %+v", msg)
	}
	if !strings.HasPrefix(out.String(), "\x1b]52;c;") {
		t.Fatal("the sequence was not written")
	}
}
