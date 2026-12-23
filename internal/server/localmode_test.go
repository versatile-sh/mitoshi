package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/fleet"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

type tagSource struct {
	tag   string
	calls *[]string
	mu    *sync.Mutex
}

func (s tagSource) note(what string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	*s.calls = append(*s.calls, s.tag+":"+what)
}

func (s tagSource) Provider() string { return s.tag }

func (s tagSource) ListRuns(_ context.Context, repo string, _ model.ListOptions) ([]model.Run, error) {
	s.note("list " + repo)
	return nil, nil
}

func (s tagSource) GetRun(_ context.Context, repo string, _ int64, _ int) (model.Run, error) {
	s.note("get " + repo)
	return model.Run{}, nil
}

func (s tagSource) History(_ context.Context, run model.Run, _ int) ([]model.Run, error) {
	s.note("history " + run.Repo)
	return nil, nil
}

func (s tagSource) Samples(_ context.Context, run model.Run) (map[int64][]model.Sample, error) {
	s.note("samples " + run.Repo)
	return nil, nil
}

func TestMuxRoutesLocalRepos(t *testing.T) {
	t.Parallel()
	var calls []string
	var mu sync.Mutex
	l := tagSource{"local", &calls, &mu}
	g := tagSource{"github", &calls, &mu}
	m := sources.Mux{Local: l, Remote: g}
	sm := sources.SampleMux{Local: l, Remote: g}
	ctx := context.Background()
	_, _ = m.ListRuns(ctx, "local/app", model.ListOptions{})
	_, _ = m.GetRun(ctx, "o/r", 1, 1)
	_, _ = m.History(ctx, model.Run{RunRef: model.RunRef{Repo: "LOCAL/app"}}, 3)
	_, _ = sm.Samples(ctx, model.Run{RunRef: model.RunRef{Repo: "local/app"}})
	_, _ = sm.Samples(ctx, model.Run{RunRef: model.RunRef{Repo: "o/r", Provider: "local"}})
	_, _ = sm.Samples(ctx, model.Run{RunRef: model.RunRef{Repo: "o/r", Provider: "github"}})
	want := []string{"local:list local/app", "github:get o/r", "local:history LOCAL/app", "local:samples local/app", "local:samples o/r", "github:samples o/r"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
	if m.Provider() != "github" {
		t.Fatalf("provider = %q", m.Provider())
	}
}

func TestPublishTokenPrivateAndRemoved(t *testing.T) {
	t.Parallel()
	xdg := t.TempDir()
	getenv := func(k string) string {
		if k == "XDG_RUNTIME_DIR" {
			return xdg
		}
		return ""
	}
	file := sources.NewTokenFile(getenv, 1000, "7788")
	if err := file.Publish("tok123"); err != nil {
		t.Fatal(err)
	}
	path := file.Path
	if path != filepath.Join(xdg, "mitoshi", "ingest-token") {
		t.Fatalf("path = %q", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(raw)) != "tok123" {
		t.Fatalf("content = %q err=%v", raw, err)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("file mode = %v", fi.Mode().Perm())
	}
	if fi, _ := os.Stat(filepath.Dir(path)); fi.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode = %v", fi.Mode().Perm())
	}
	if err := file.Publish("tok456"); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	file.Remove()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("token file survives its server: %v", err)
	}
}

func TestEachLocalServerKeepsItsOwnTokenFile(t *testing.T) {
	t.Parallel()
	xdg := t.TempDir()
	getenv := func(string) string { return xdg }
	first, second, next := sources.NewTokenFile(getenv, 1, "7788"), sources.NewTokenFile(getenv, 1, "9000"), sources.NewTokenFile(getenv, 1, "7788")
	for file, token := range map[*sources.TokenFile]string{first: "one", second: "two"} {
		if err := file.Publish(token); err != nil {
			t.Fatal(err)
		}
	}
	second.Remove()
	if raw, _ := os.ReadFile(first.Path); string(raw) != "one\n" {
		t.Fatalf("the server on another port left %q", raw)
	}
	if err := next.Publish("three"); err != nil {
		t.Fatal(err)
	}
	first.Remove()
	if raw, _ := os.ReadFile(next.Path); string(raw) != "three\n" {
		t.Fatalf("the server before it left %q", raw)
	}
}

func TestTokenDirFallbackUsesUID(t *testing.T) {
	t.Parallel()
	got := local.IngestTokenDir(func(string) string { return "" }, 42)
	if filepath.Base(got) != "mitoshi-42" || filepath.Dir(got) != os.TempDir() {
		t.Fatalf("fallback = %q", got)
	}
}

func TestPublishTokenTightensLooseDir(t *testing.T) {
	t.Parallel()
	xdg := t.TempDir()
	dir := filepath.Join(xdg, "mitoshi")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	getenv := func(k string) string {
		if k == "XDG_RUNTIME_DIR" {
			return xdg
		}
		return ""
	}
	if err := sources.NewTokenFile(getenv, 1, "7788").Publish("t"); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(dir); fi.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode = %v", fi.Mode().Perm())
	}
}

func TestLocalRepoLister(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	list := sources.LocalRepoLister(state)
	if got, err := list(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("missing dir: %v %v", got, err)
	}
	for _, d := range []string{"app", "api", "bad name"} {
		if err := os.MkdirAll(filepath.Join(state, "local", d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(state, "local", "stray"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := list(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"local/api", "local/app"}) {
		t.Fatalf("repos = %v", got)
	}
}

func TestIngestLocalRepo(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	lst := &fakeStore{}
	deps := Deps{Hub: hub, UI: testUI, LocalStore: lst}
	s := New(deps, Options{Mode: core.ModeLocal, Repos: []string{"o/r"}, IngestToken: "secret", LocalRuns: true})
	body := `{"job_id":1,"seq":1}`
	rec := postIngest(s.Handler(), "/api/ingest?repo=local/app&run_id=5&run_attempt=1", "secret", ndjson(body))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("code = %d body=%s", rec.Code, rec.Body.String())
	}
	if len(hub.ingested) != 1 || hub.ingested[0].ref.Provider != "local" {
		t.Fatalf("ingested = %+v", hub.ingested)
	}
	if len(lst.samples[1]) != 1 {
		t.Fatalf("local store samples = %v", lst.samples)
	}
	rec = postIngest(s.Handler(), "/api/ingest?repo=o/r&run_id=5&run_attempt=1", "secret", ndjson(body))
	if rec.Code != http.StatusAccepted || hub.ingested[1].ref.Provider != "github" {
		t.Fatalf("github repo: %d %+v", rec.Code, hub.ingested)
	}
}

func TestIngestLocalRepoDeniedOutsideLocalMode(t *testing.T) {
	t.Parallel()
	s := New(Deps{Hub: newFakeHub(), UI: testUI}, Options{Mode: core.ModeLocal, Repos: []string{"o/r"}, IngestToken: "secret"})
	rec := postIngest(s.Handler(), "/api/ingest?repo=local/app&run_id=5&run_attempt=1", "secret", ndjson(`{"job_id":1}`))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("code = %d", rec.Code)
	}
}

func TestConfigListsExtraRepos(t *testing.T) {
	t.Parallel()
	deps := Deps{Hub: newFakeHub(), UI: testUI, ExtraRepos: func() []string { return []string{"local/app", "o/r"} }}
	s := New(deps, Options{Mode: core.ModeLocal, Repos: []string{"o/r"}, LocalRuns: true})
	rec := do(s.Handler(), http.MethodGet, "/api/config", nil)
	body := rec.Body.String()
	if !strings.Contains(body, `"repos":["o/r","local/app"]`) {
		t.Fatalf("config = %s", body)
	}
}

type fakePoller struct {
	*fakeHub
	repo string
	ran  chan struct{}
}

func (p *fakePoller) Run(ctx context.Context) error {
	close(p.ran)
	<-ctx.Done()
	return ctx.Err()
}

func TestFleetAddsAndRoutes(t *testing.T) {
	t.Parallel()
	base := newFakeHub()
	var made []*fakePoller
	f := fleet.New(base, []string{"o/r"}, func(repo string) fleet.PollerHub {
		p := &fakePoller{fakeHub: newFakeHub(), repo: repo, ran: make(chan struct{})}
		made = append(made, p)
		return p
	})
	if f.Add("o/r") {
		t.Fatal("base repo must not be added again")
	}
	if !f.Add("local/a") || f.Add("local/a") {
		t.Fatal("Add must be true once")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { f.Run(ctx); close(done) }()
	select {
	case <-made[0].ran:
	case <-time.After(5 * time.Second):
		t.Fatal("pending poller not started")
	}
	if !f.Add("local/b") {
		t.Fatal("late add refused")
	}
	select {
	case <-made[1].ran:
	case <-time.After(5 * time.Second):
		t.Fatal("late poller not started")
	}
	f.Touch("local/a", 1)
	f.Touch("o/r", 1)
	if made[0].touchedCount() != 1 || base.touchedCount() != 1 {
		t.Fatalf("routing: extra=%d base=%d", made[0].touchedCount(), base.touchedCount())
	}
	if got := f.Repos(); !reflect.DeepEqual(got, []string{"local/a", "local/b"}) {
		t.Fatalf("repos = %v", got)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
}

func TestFleetCapsFollowedRepos(t *testing.T) {
	t.Parallel()
	f := fleet.New(newFakeHub(), nil, func(repo string) fleet.PollerHub {
		return &fakePoller{fakeHub: newFakeHub(), repo: repo, ran: make(chan struct{})}
	})
	added := 0
	for i := 0; i < fleet.MaxFollowed+10; i++ {
		if f.Add(fmt.Sprintf("local/r%d", i)) {
			added++
		}
	}
	if added != fleet.MaxFollowed {
		t.Fatalf("added = %d", added)
	}
}

func TestMixedCaseLocalRepoResolves(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.runs["local/myapp"] = []model.RunSummary{{RunRef: model.RunRef{ID: 1}}}
	s := New(Deps{Hub: hub, UI: testUI}, Options{Mode: core.ModeLocal, LocalRuns: true})
	rec := do(s.Handler(), http.MethodGet, "/api/runs?repo=local/MyApp", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"id":1`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestFleetRoutesMixedCaseLocalRepo(t *testing.T) {
	t.Parallel()
	base := newFakeHub()
	extra := &fakePoller{fakeHub: newFakeHub(), ran: make(chan struct{})}
	extra.runs["local/MyApp"] = []model.RunSummary{{RunRef: model.RunRef{ID: 9}}}
	f := fleet.New(base, nil, func(string) fleet.PollerHub { return extra })
	if !f.Add("local/MyApp") || f.Add("local/myapp") {
		t.Fatal("mixed-case repo must be followed once")
	}
	if got := f.Runs("local/MyApp"); len(got) != 1 || got[0].ID != 9 {
		t.Fatalf("runs = %v", got)
	}
	if got := f.Repos(); len(got) != 1 || got[0] != "local/myapp" {
		t.Fatalf("repos = %v", got)
	}
}

func TestDisabledSourceFailsClosed(t *testing.T) {
	t.Parallel()
	var src model.Source = sources.DisabledSource{}
	if _, err := src.ListRuns(context.Background(), "o/r", model.ListOptions{}); err == nil {
		t.Fatal("disabled source listed runs")
	}
	mux := sources.Mux{Local: tagSource{tag: "local", calls: &[]string{}, mu: &sync.Mutex{}}, Remote: src}
	if _, err := mux.ListRuns(context.Background(), "o/r", model.ListOptions{}); err == nil {
		t.Fatal("remote repo must fail without a token")
	}
	if _, err := mux.ListRuns(context.Background(), "local/app", model.ListOptions{}); err != nil {
		t.Fatalf("local repo failed: %v", err)
	}
}

func TestConfigWorksWithoutRepos(t *testing.T) {
	t.Parallel()
	s := New(Deps{Hub: newFakeHub(), UI: testUI, ExtraRepos: func() []string { return nil }}, Options{Mode: core.ModeLocal, LocalRuns: true})
	rec := do(s.Handler(), http.MethodGet, "/api/config", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"repos":[]`) {
		t.Fatalf("config = %d %s", rec.Code, rec.Body.String())
	}
}

type lockedBuf struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func TestServeLocalOnlyWithoutToken(t *testing.T) {
	t.Setenv("MITOSHI_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("PATH", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	out, errb := &lockedBuf{}, &lockedBuf{}
	done := make(chan int, 1)
	go func() {
		done <- MainServe(ctx, []string{"--addr", "127.0.0.1:0", "--open=false"}, out, errb)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), "export MITOSHI_TOKEN") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	base, _, _ := strings.Cut(strings.TrimPrefix(out.String(), "mitoshi listening on "), "\n")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/setup", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var setup api.SetupBody
	if err := errors.Join(json.NewDecoder(resp.Body).Decode(&setup), resp.Body.Close()); err != nil || setup.GitHub.Source != "none" || setup.GitHub.TokenPage != tokenPage(githubWeb) {
		t.Errorf("the page learns %+v, %v", setup.GitHub, err)
	}
	cancel()
	if code := <-done; code != 0 || errb.String() != "" {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	const how = `  to stop       Ctrl+C

To see the runs of your repositories, install the GitHub CLI, https://cli.github.com, and sign in with it.
Mitoshi notices it and goes on by itself:
  gh auth login
Or make a token. This page fills in what it may read, only choose "All repositories" on it:
  https://github.com/settings/personal-access-tokens/new?name=Mitoshi&actions=read&contents=read&pull_requests=read
Then start Mitoshi again with it:
  export MITOSHI_TOKEN=<token>
`
	if !strings.Contains(out.String(), "all that you can see, at most 100, as soon as you are signed in\n") || !strings.Contains(out.String(), how) {
		t.Fatalf("it does not say how to go on: %s", out.String())
	}
}

func TestIngestFollowsNewLocalRepoBeforeIngesting(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	var order []string
	deps := Deps{Hub: hub, UI: testUI, Follow: func(repo string) bool {
		order = append(order, "follow "+repo+" after "+fmt.Sprint(len(hub.ingested)))
		return true
	}}
	s := New(deps, Options{Mode: core.ModeLocal, Repos: []string{"o/r"}, IngestToken: "secret", LocalRuns: true})
	rec := postIngest(s.Handler(), "/api/ingest?repo=local/app&run_id=5&run_attempt=1", "secret", ndjson(`{"job_id":1,"seq":1}`))
	if rec.Code != http.StatusAccepted || len(order) != 1 || order[0] != "follow local/app after 0" {
		t.Fatalf("code=%d order=%v", rec.Code, order)
	}
	postIngest(s.Handler(), "/api/ingest?repo=o/r&run_id=5&run_attempt=1", "secret", ndjson(`{"job_id":1,"seq":1}`))
	if len(order) != 1 {
		t.Fatalf("github repo followed: %v", order)
	}
}

func TestLocalDiscoveryIsFasterThanSlowPoll(t *testing.T) {
	t.Parallel()
	if localDiscoverEvery > 5*time.Second {
		t.Fatalf("local discovery every %s", localDiscoverEvery)
	}
}
