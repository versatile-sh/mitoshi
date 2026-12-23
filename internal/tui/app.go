// Package tui is the terminal dashboard of mitoshi: runs, pull requests and a live run screen over the same engine and poller as serve.
package tui

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	xterm "github.com/charmbracelet/x/term"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/remote"
	"github.com/versatile-sh/mitoshi/internal/runref"
)

const (
	defaultWidth  = 100
	defaultHeight = 30
	prLimit       = 30
)

// Hub is what the TUI reads from; *live.Poller implements it.
type Hub interface {
	Runs(repo string) []model.RunSummary
	View(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error)
	Subscribe(repo string, id int64) (<-chan model.Event, func())
}

type tickMsg time.Time

type eventMsg struct {
	repo string
	ev   model.Event
}

type viewMsg struct {
	ref  model.RunRef
	view model.RunView
	err  error
}

type feed struct {
	hub  Hub
	send func(tea.Msg)

	mu     sync.Mutex
	cancel func()
}

func (f *feed) pump(repo string, ch <-chan model.Event) {
	for ev := range ch {
		f.send(eventMsg{repo: repo, ev: ev})
	}
}

func (f *feed) listen(repos []string) {
	for _, r := range repos {
		ch, _ := f.hub.Subscribe(r, 0)
		go f.pump(r, ch)
	}
}

func (f *feed) watch(repo string, id int64) {
	f.unwatch()
	ch, cancel := f.hub.Subscribe(repo, id)
	f.mu.Lock()
	f.cancel = cancel
	f.mu.Unlock()
	go f.pump(repo, ch)
}

func (f *feed) unwatch() {
	f.mu.Lock()
	c := f.cancel
	f.cancel = nil
	f.mu.Unlock()
	if c != nil {
		c()
	}
}

type app struct {
	st    state
	hub   Hub
	feed  *feed
	out   io.Writer
	tmux  bool
	clock func() time.Time
	load  func(model.RunRef) (model.RunView, error)
	prs   model.PRSource
	ctx   context.Context
	w, h  int
	start *model.RunRef
}

type env struct {
	getenv func(string) string
	clock  func() time.Time
}

func newApp(ctx context.Context, hub Hub, e env, repos []string, out io.Writer, start *model.RunRef) *app {
	return &app{
		st: newState(newTheme(e.getenv), repos), hub: hub, out: out, start: start,
		ctx: ctx, tmux: e.getenv("TMUX") != "", clock: e.clock, w: defaultWidth, h: defaultHeight,
		load: func(ref model.RunRef) (model.RunView, error) { return hub.View(ctx, ref.Repo, ref.ID, ref.Attempt) },
	}
}

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (a *app) fetch(ref model.RunRef) tea.Cmd {
	return func() tea.Msg {
		v, err := a.load(ref)
		return viewMsg{ref: ref, view: v, err: err}
	}
}

func (a *app) copyCmd() tea.Cmd {
	raw, err := analysisJSON(a.st.view.Analysis)
	if err != nil {
		return func() tea.Msg { return noteMsg{err: err.Error()} }
	}
	seq, err := osc52(raw, a.tmux)
	if err != nil {
		return func() tea.Msg { return noteMsg{err: err.Error()} }
	}
	out, size := a.out, len(raw)
	return func() tea.Msg {
		if _, err := io.WriteString(out, seq); err != nil {
			return noteMsg{err: err.Error()}
		}
		return noteMsg{note: fmt.Sprintf("copied analysis JSON (%d bytes)", size)}
	}
}

type noteMsg struct{ note, err string }

type prsMsg struct {
	rows map[string][]model.PRSummary
	err  error
}

func (a *app) fetchPRs() tea.Cmd {
	if a.prs == nil {
		return func() tea.Msg { return noteMsg{err: "pull requests are not available"} }
	}
	src, repos, ctx := a.prs, a.st.repos, a.ctx
	return func() tea.Msg {
		out := prsMsg{rows: map[string][]model.PRSummary{}}
		if b, ok := src.(model.PRBatchSource); ok {
			for r, res := range b.PullRequestsBatch(ctx, repos, model.PRStateOpen, prLimit) {
				if res.Err != nil {
					out.err = res.Err
					continue
				}
				out.rows[r] = res.PRs
			}
			return out
		}
		for _, r := range repos {
			rows, err := src.PullRequests(ctx, r, model.PRStateOpen, prLimit)
			if err != nil {
				out.err = err
				continue
			}
			out.rows[r] = rows
		}
		return out
	}
}

func (a *app) Init() tea.Cmd {
	a.st.now = a.clock()
	a.reload()
	cmds := []tea.Cmd{tick()}
	if a.start != nil {
		a.st.openRun(*a.start)
		a.feed.watch(a.start.Repo, a.start.ID)
		cmds = append(cmds, a.fetch(*a.start))
	}
	return tea.Batch(cmds...)
}

func (a *app) reload() {
	for _, r := range a.st.repos {
		if len(a.st.runs[r]) == 0 {
			if rows := a.hub.Runs(r); len(rows) > 0 {
				a.st.setRuns(r, rows)
			}
		}
	}
}

func (s *state) applyEvent(repo string, e model.Event) {
	switch e.Type {
	case eventError:
		if msg, ok := e.Data.(string); ok {
			s.err = msg
		}
	case eventUnread:
		if msg, ok := e.Data.(string); ok {
			s.unread[repo] = msg
		}
	case model.EventRuns:
		if rows, ok := e.Data.([]model.RunSummary); ok {
			s.setRuns(repo, rows)
			s.err = ""
		}
	case model.EventRunView, model.EventRunCompleted:
		if v, ok := e.Data.(model.RunView); ok {
			s.setView(v)
			s.err = ""
		}
	}
}

func (a *app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = m.Width, m.Height
	case tickMsg:
		a.st.now = time.Time(m)
		a.st.frame++
		a.reload()
		return a, tick()
	case eventMsg:
		a.st.applyEvent(m.repo, m.ev)
	case viewMsg:
		if m.err != nil {
			a.st.notOpened(m.ref, github.Explain(m.err).Error())
			break
		}
		a.st.err = ""
		a.st.setView(m.view)
	case noteMsg:
		a.st.note, a.st.err = m.note, m.err
	case prsMsg:
		a.st.setPRs(m.rows)
		a.st.err = ""
		if m.err != nil {
			a.st.err = github.Explain(m.err).Error()
		}
	case tea.KeyMsg:
		return a.typed(m)
	}
	return a, nil
}

func (a *app) typed(m tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.Type != tea.KeyRunes || (len(m.Runes) == 1 && !m.Paste) {
		return a.key(m.String())
	}
	if m.Paste && !a.st.searching {
		return a, nil
	}
	cmds := make([]tea.Cmd, 0, len(m.Runes))
	for _, r := range m.Runes {
		_, cmd := a.key(string(r))
		cmds = append(cmds, cmd)
	}
	return a, tea.Batch(cmds...)
}

func (a *app) key(k string) (tea.Model, tea.Cmd) {
	act := a.st.handleKey(k)
	switch act.kind {
	case actQuit:
		a.feed.unwatch()
		return a, tea.Quit
	case actOpen:
		a.st.openRun(act.ref)
		a.feed.watch(act.ref.Repo, act.ref.ID)
		return a, a.fetch(act.ref)
	case actBack:
		a.feed.unwatch()
	case actCopy:
		return a, a.copyCmd()
	case actPRs:
		return a, a.fetchPRs()
	}
	return a, nil
}

func (a *app) View() string {
	switch a.st.screen {
	case screenRun:
		return renderRun(a.st, a.w, a.h)
	case screenPRs:
		return renderPRs(a.st, a.w, a.h)
	}
	return renderRuns(a.st, a.w, a.h)
}

type repoList []string

func (r *repoList) String() string { return strings.Join(*r, ",") }

func (r *repoList) Set(v string) error {
	if strings.Count(v, "/") != 1 || strings.HasPrefix(v, "/") || strings.HasSuffix(v, "/") {
		return fmt.Errorf("repository %q is not owner/name", v)
	}
	*r = append(*r, v)
	return nil
}

// Main runs the tui command: flags, then the same source, engine and poller as serve, in process.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.New("tui", "[<run> | owner/name]", "Shows the runs of one or more repositories, or one run and why it failed, in the terminal.").
		Example("mitoshi tui", "the runs of the repository you are in").
		Example("mitoshi tui owner/name#12", "the newest run of a pull request, and why it failed").First("repo")
	var repos repoList
	fs.Var(&repos, "repo", "a repository to list, as `owner/name`; repeatable")
	apiURL := fs.String("api-url", "", "GitHub API `URL`, for GitHub Enterprise Server (default $GITHUB_API_URL, else the one of github.com)")
	server := fs.String("server", "", "read from the team server at this `URL`, with the session of mitoshi login")
	rest, code, ok := fs.Read(args, stdout, stderr)
	if !ok {
		return code
	}
	var target runref.Target
	if len(rest) > 0 || len(repos) == 0 && *server == "" {
		var err error
		if target, err = asked(ctx, rest, "."); err != nil {
			return fs.Misuse(stderr, cli.Sentence(err))
		}
		if !slices.Contains(repos, target.Repo) {
			repos = append(repos, target.Repo)
		}
	}
	if f, ok := stdout.(*os.File); ok && !xterm.IsTerminal(f.Fd()) {
		fmt.Fprintln(stderr, "mitoshi tui: this is not a terminal. mitoshi analyze writes one run into a file or a pipe.")
		return 1
	}
	if *server != "" {
		return mainRemote(ctx, *server, repos, target, stdout, stderr)
	}
	*apiURL = github.APIURL(*apiURL, os.Getenv)
	token, err := github.Token(ctx, *apiURL)
	if err != nil {
		fmt.Fprintln(stderr, "mitoshi tui: no GitHub token found. "+github.NoTokenHelp)
		return 1
	}
	client := github.NewClient(token, *apiURL)
	hub := newLocalHub(client, repos)
	start, err := startOf(ctx, hub.src, target)
	if err != nil {
		fmt.Fprintln(stderr, "mitoshi tui:", err)
		return 1
	}
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { _ = hub.Run(pctx) }()
	return run(pctx, hub, github.NewPRSource(client), repos, start, stdout, stderr)
}

func asked(ctx context.Context, words []string, dir string) (runref.Target, error) {
	if len(words) == 0 {
		here, err := runref.Folder(ctx, dir)
		if err != nil {
			return runref.Target{}, fmt.Errorf("%w; say what to show: owner/name for the runs of a repository, or a run by its address or its pull request, owner/name#12", err)
		}
		return runref.Target{Repo: here.Repo}, nil
	}
	return runref.Read(ctx, words, dir)
}

func startOf(ctx context.Context, from runref.Lister, t runref.Target) (*model.RunRef, error) {
	if !t.Exact() && !t.Whole() {
		found, err := runref.Find(ctx, from, t)
		if err != nil {
			return nil, github.Explain(err)
		}
		t = found.Target()
	}
	var start *model.RunRef
	if t.Exact() {
		start = &model.RunRef{Provider: "github", Repo: t.Repo, ID: t.ID, Attempt: t.Attempt}
	}
	return start, nil
}

func mainRemote(ctx context.Context, server string, repos []string, target runref.Target, stdout, stderr io.Writer) int {
	c, err := remote.Open(server, os.Getenv, os.UserHomeDir, time.Now())
	if err != nil {
		fmt.Fprintln(stderr, "mitoshi tui:", err)
		return 1
	}
	if len(repos) == 0 {
		if repos, err = c.Repos(ctx); err != nil {
			fmt.Fprintln(stderr, "mitoshi tui:", err)
			return 1
		}
		if len(repos) == 0 {
			fmt.Fprintln(stderr, "mitoshi tui: the server shows no repositories to this account")
			return 1
		}
	}
	start, err := startOf(ctx, c, target)
	if err != nil {
		fmt.Fprintln(stderr, "mitoshi tui:", err)
		return 1
	}
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	return run(pctx, newRemoteHub(pctx, c), remotePRs{api: c}, repos, start, stdout, stderr)
}

func run(ctx context.Context, hub Hub, prs model.PRSource, repos []string, start *model.RunRef, stdout, stderr io.Writer) int {
	a := newApp(ctx, hub, env{getenv: os.Getenv, clock: time.Now}, repos, stdout, start)
	a.prs = prs
	p := tea.NewProgram(a, tea.WithAltScreen(), tea.WithContext(ctx), tea.WithoutSignalHandler(), tea.WithOutput(stdout))
	a.feed = &feed{hub: hub, send: p.Send}
	a.feed.listen(repos)
	if l, ok := hub.(*localHub); ok {
		go l.tell(ctx, p.Send)
	}
	if _, err := p.Run(); err != nil && ctx.Err() == nil {
		fmt.Fprintln(stderr, "mitoshi tui:", err)
		return 1
	}
	return 0
}
