package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/follow"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const followsURL = "/api/follows"

type glancedRuns struct {
	mu    sync.Mutex
	runs  map[string]model.Run
	err   error
	asked int
}

func (g *glancedRuns) Glance(_ context.Context, repo string, id int64, held model.Glimpse, fresh time.Duration) (model.Glimpse, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if fresh == model.AnyAge {
		return held, nil
	}
	g.asked++
	if g.err != nil {
		return held, g.err
	}
	run, ok := g.runs[strings.ToLower(repo)+"#"+strconv.FormatInt(id, 10)]
	if !ok {
		return held, &github.APIError{Status: http.StatusNotFound}
	}
	now := time.Unix(1700000000, 0)
	return model.Glimpse{Run: run, At: now, RunAt: now, ExpectedS: 1300}, nil
}

func going(repo string, id int64) model.Run {
	now := time.Unix(1700000000, 0)
	began, broke := now.Add(-10*time.Minute), now.Add(-time.Minute)
	return model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: repo, ID: id, Attempt: 1}, Number: 1117, Workflow: "ci", Title: "fix: the thing", Branch: "fix/674",
		Status: model.StatusInProgress, CreatedAt: began, StartedAt: &began, UpdatedAt: began,
		Jobs: []model.Job{
			{ID: 1, Name: "lint", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, CompletedAt: &broke},
			{ID: 2, Name: "unit", Status: model.StatusInProgress},
			{ID: 3, Name: "e2e", Status: model.StatusQueued},
		},
	}
}

func allGoing(repos ...string) *glancedRuns {
	g := &glancedRuns{runs: map[string]model.Run{}}
	for _, repo := range repos {
		for id := range int64(40) {
			g.runs[strings.ToLower(repo)+"#"+strconv.FormatInt(id, 10)] = going(repo, id)
		}
	}
	return g
}

func (s *Server) letFollow(t *testing.T, g *glancedRuns, change func(*follow.Config)) {
	t.Helper()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	cfg := follow.Config{Store: st.(model.FollowStore), Look: g.Glance, Zone: time.UTC, Now: s.now}
	if change != nil {
		change(&cfg)
	}
	s.deps.Follows = follow.New(cfg)
	s.resyncAPI()
}

func followSinks(t *testing.T) *config.Config {
	t.Helper()
	t.Setenv("MITOSHI_TEST_ALERT_URL", "https://hooks.example.com/services/secret")
	ac := config.Default()
	ac.Sinks = []notify.Spec{
		{Type: notify.TypeSlack, Name: "team-slack", URLEnv: "MITOSHI_TEST_ALERT_URL", On: []string{"failure"}},
		{Type: notify.TypeSlack, Name: "web-slack", URLEnv: "MITOSHI_TEST_ALERT_URL", On: []string{"failure"}, Repos: []string{"o/web"}},
		{Type: notify.TypeSlack, Name: "not-ready", URLEnv: "MITOSHI_TEST_ALERT_URL_THAT_IS_NOT_SET", On: []string{"failure"}},
		{Type: notify.TypePagerDuty, Name: "on-call", RoutingKeyEnv: "MITOSHI_TEST_ALERT_URL", On: []string{"failure"}},
	}
	return ac
}

func followServer(t *testing.T, g *glancedRuns, change func(*follow.Config)) http.Handler {
	t.Helper()
	s := newTestServer(t, newFakeHub(), nil, Options{Mode: core.ModeLocal, Repos: []string{"o/r", "o/web"}, Actions: followSinks(t)})
	s.letFollow(t, g, change)
	return s.Handler()
}

func TestAPageFollowsARunChangesWhoIsToldAndStops(t *testing.T) {
	h := followServer(t, allGoing("O/r"), nil)
	const (
		sinks = `"sinks":[{"name":"team-slack","kind":"slack"},{"name":"web-slack","kind":"slack"}]`
		none  = `{"limit":20,` + sinks + `,"follows":[]}`
		start = `{"repo":"O/r","id":7,"attempt":1,"number":1117,"workflow":"ci","title":"fix: the thing","branch":"fix/674",` +
			`"status":"in_progress","conclusion":"","started_at":"2023-11-14T22:03:20Z","ended_at":"",` +
			`"jobs_done":1,"jobs_total":3,"jobs_failed":1,"expected_s":1300,`
		end = `"followed_at":"2023-11-14T22:13:20Z","checked_at":"2023-11-14T22:13:20Z","next_check_at":"2023-11-14T22:13:35Z","note":""}`
	)
	first := do(h, http.MethodGet, followsURL, nil)
	if first.Code != http.StatusOK || first.Body.String() != none {
		t.Fatalf("nothing followed: %d %s", first.Code, first.Body)
	}
	tag := first.Header().Get("ETag")
	since := func(r *http.Request) { r.Header.Set("If-None-Match", tag) }
	if rec := do(h, http.MethodGet, followsURL, since); tag == "" || rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Fatalf("an unchanged list: %d %q, tag %q", rec.Code, rec.Body, tag)
	}
	if rec := send(h, http.MethodPost, followsURL, `{"repo":"o/r","id":7,"sinks":["team-slack","team-slack"]}`); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != start+`"sinks":["team-slack"],`+end {
		t.Fatalf("follow: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, http.MethodGet, followsURL, since); rec.Code != http.StatusOK || rec.Body.String() != `{"limit":20,`+sinks+`,"follows":[`+start+`"sinks":["team-slack"],`+end+`]}` {
		t.Fatalf("the list: %d %s", rec.Code, rec.Body)
	}
	if rec := send(h, http.MethodPost, followsURL, `{"repo":"o/r","id":7}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"sinks":[],`) {
		t.Fatalf("nobody told any more: %d %s", rec.Code, rec.Body)
	}
	for range 2 {
		if rec := do(h, http.MethodDelete, followsURL+"?repo=o/r&id=7", nil); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Fatalf("stop: %d %s", rec.Code, rec.Body)
		}
	}
	if rec := do(h, http.MethodGet, followsURL, since); rec.Code != http.StatusNotModified {
		t.Fatalf("after the stop: %d %s", rec.Code, rec.Body)
	}
}

func TestARunThatCannotBeFollowedSaysWhy(t *testing.T) {
	g := allGoing("o/r")
	h := followServer(t, g, nil)
	for name, tc := range map[string]struct {
		body string
		want int
		says string
	}{
		"no such run":                  {`{"repo":"o/r","id":99}`, http.StatusNotFound, "not found"},
		"a repository not on the list": {`{"repo":"o/other","id":1}`, http.StatusNotFound, "not found"},
		"no repository":                {`{"id":1}`, http.StatusBadRequest, "invalid repo"},
		"a path for a repository":      {`{"repo":"../etc","id":1}`, http.StatusBadRequest, "invalid repo"},
		"no run":                       {`{"repo":"o/r"}`, http.StatusBadRequest, "invalid id"},
		"an unknown field":             {`{"repo":"o/r","id":1,"notify":true}`, http.StatusBadRequest, ""},
		"no JSON":                      {`repo=o/r`, http.StatusBadRequest, ""},
		"a body without end":           {`{"repo":"` + strings.Repeat("x", 17<<10) + `"}`, http.StatusRequestEntityTooLarge, ""},
		"an unknown sink":              {`{"repo":"o/r","id":1,"sinks":["team-slack","nobody"]}`, http.StatusUnprocessableEntity, ""},
		"a sink of another repository": {`{"repo":"o/r","id":1,"sinks":["web-slack"]}`, http.StatusUnprocessableEntity, ""},
		"a sink that is not ready":     {`{"repo":"o/r","id":1,"sinks":["not-ready"]}`, http.StatusUnprocessableEntity, ""},
		"a sink for incidents":         {`{"repo":"o/r","id":1,"sinks":["on-call"]}`, http.StatusUnprocessableEntity, ""},
	} {
		rec := send(h, http.MethodPost, followsURL, tc.body)
		if rec.Code != tc.want || tc.says != "" && problemOf(t, rec)["detail"] != tc.says {
			t.Errorf("%s: %d %s, want %d %q", name, rec.Code, rec.Body, tc.want, tc.says)
		}
	}
	if rec := send(h, http.MethodPost, followsURL, `{"repo":"o/r","id":1,"sinks":["team-slack","nobody"]}`); !strings.Contains(rec.Body.String(), `"field":"sinks.1"`) {
		t.Errorf("the page cannot tell which sink is wrong: %s", rec.Body)
	}
	if rec := do(h, http.MethodPost, followsURL, nil); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("a post without JSON: %d", rec.Code)
	}
	for _, query := range []string{"", "?repo=o/r", "?repo=o/r&id=x", "?repo=../etc&id=1"} {
		if rec := do(h, http.MethodDelete, followsURL+query, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("DELETE %s: %d", query, rec.Code)
		}
	}
	if rec := do(h, http.MethodGet, followsURL, nil); !strings.Contains(rec.Body.String(), `"follows":[]`) {
		t.Errorf("something is followed all the same: %s", rec.Body)
	}
}

func TestAPersonHearsWhenNoMoreRunsFit(t *testing.T) {
	h := followServer(t, allGoing("o/r"), nil)
	for id := 1; id <= follow.Limit; id++ {
		if rec := send(h, http.MethodPost, followsURL, `{"repo":"o/r","id":`+strconv.Itoa(id)+`}`); rec.Code != http.StatusOK {
			t.Fatalf("run %d: %d %s", id, rec.Code, rec.Body)
		}
	}
	const full = "You follow 20 runs that still go on, which is the most. Stop following one of them first."
	if rec := send(h, http.MethodPost, followsURL, `{"repo":"o/r","id":30}`); rec.Code != http.StatusConflict || problemOf(t, rec)["detail"] != full {
		t.Fatalf("one more: %d %s", rec.Code, rec.Body)
	}
	if rec := send(h, http.MethodPost, followsURL, `{"repo":"o/r","id":3,"sinks":["team-slack"]}`); rec.Code != http.StatusOK {
		t.Fatalf("a change of one that is followed: %d %s", rec.Code, rec.Body)
	}
}

func TestFollowingAsksNothingWhenTheRequestsAreUsedUp(t *testing.T) {
	g := allGoing("o/r")
	h := followServer(t, g, func(c *follow.Config) {
		c.Budget = func() follow.Budget { return follow.Budget{Until: time.Unix(1700000000, 0).Add(10 * time.Minute)} }
	})
	rec := send(h, http.MethodPost, followsURL, `{"repo":"o/r","id":7}`)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "600" || g.asked != 0 {
		t.Fatalf("%d %s, Retry-After %q, %d looks", rec.Code, rec.Body, rec.Header().Get("Retry-After"), g.asked)
	}
}

func TestAServerThatCannotFollowSaysNotFound(t *testing.T) {
	t.Parallel()
	h := newTestServer(t, newFakeHub(), nil, Options{Mode: core.ModeLocal}).Handler()
	if rec := do(h, http.MethodGet, followsURL, nil); rec.Code != http.StatusNotFound {
		t.Errorf("GET: %d", rec.Code)
	}
	if rec := send(h, http.MethodPost, followsURL, `{"repo":"o/r","id":7}`); rec.Code != http.StatusNotFound {
		t.Errorf("POST: %d", rec.Code)
	}
}

func TestEachPersonFollowsWhatTheyMayRead(t *testing.T) {
	f := newSSOFixtureTweaked(t, ssoPolicy, func(_ *auth.Auth, o *Options) {
		o.Actions, o.Repos = followSinks(t), []string{"o/web", "o/secret"}
	})
	f.srv.letFollow(t, allGoing("o/web", "o/secret"), nil)
	alice, carol := f.signIn(t, "alice", []string{"platform"}, "alice"), f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("alice", "o/web", "o/secret")
	f.allow("carol", "o/web")
	call := func(c *http.Cookie, method, query, body, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, followsURL+query, strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if c != nil {
			r.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, r)
		return rec
	}
	const web, secret = `{"repo":"o/web","id":1,"sinks":["web-slack"]}`, `{"repo":"o/secret","id":2}`
	for _, tc := range []struct {
		name                        string
		who                         *http.Cookie
		method, query, body, origin string
		want                        int
	}{
		{"nobody lists", nil, http.MethodGet, "", "", "", http.StatusUnauthorized},
		{"nobody follows", nil, http.MethodPost, "", web, ssoPublicURL, http.StatusUnauthorized},
		{"nobody stops", nil, http.MethodDelete, "?repo=o/web&id=1", "", ssoPublicURL, http.StatusUnauthorized},
		{"a page of another site follows", alice, http.MethodPost, "", web, "https://evil.example", http.StatusForbidden},
		{"a page of another site stops", alice, http.MethodDelete, "?repo=o/web&id=1", "", "https://evil.example", http.StatusForbidden},
		{"a repository carol cannot read", carol, http.MethodPost, "", secret, ssoPublicURL, http.StatusNotFound},
		{"a sink that carol cannot send to", carol, http.MethodPost, "", `{"repo":"o/web","id":1,"sinks":["on-call"]}`, ssoPublicURL, http.StatusUnprocessableEntity},
		{"alice follows a run of o/web", alice, http.MethodPost, "", web, ssoPublicURL, http.StatusOK},
		{"alice follows a run of o/secret", alice, http.MethodPost, "", secret, ssoPublicURL, http.StatusOK},
		{"carol stops what only alice follows", carol, http.MethodDelete, "?repo=o/web&id=1", "", ssoPublicURL, http.StatusNoContent},
		{"carol stops what they cannot read", carol, http.MethodDelete, "?repo=o/secret&id=2", "", ssoPublicURL, http.StatusNoContent},
		{"alice stops what they do not follow", alice, http.MethodDelete, "?repo=o/web&id=9", "", ssoPublicURL, http.StatusNoContent},
		{"alice posts a run that does not exist", alice, http.MethodPost, "", `{"repo":"o/web","id":99}`, ssoPublicURL, http.StatusNotFound},
	} {
		if rec := call(tc.who, tc.method, tc.query, tc.body, tc.origin); rec.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", tc.name, rec.Code, rec.Body, tc.want)
		}
	}
	list := func(c *http.Cookie) (repos []string) {
		var out struct {
			Follows []struct {
				Repo string `json:"repo"`
			} `json:"follows"`
		}
		rec := call(c, http.MethodGet, "", "", "")
		if err := json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("list: %d %s (%v)", rec.Code, rec.Body, err)
		}
		for _, row := range out.Follows {
			repos = append(repos, row.Repo)
		}
		slices.Sort(repos)
		return repos
	}
	if a, c := list(alice), list(carol); !slices.Equal(a, []string{"o/secret", "o/web"}) || len(c) != 0 {
		t.Fatalf("alice follows %v and carol %v", a, c)
	}
	f.revoke("alice", "o/secret")
	f.now = f.now.Add(2 * time.Minute)
	if a := list(alice); !slices.Equal(a, []string{"o/web"}) {
		t.Fatalf("after alice lost o/secret the list shows %v", a)
	}
}

func TestATokenFollowsNoRun(t *testing.T) {
	f, c := tokenViewer(t)
	f.srv.letFollow(t, allGoing("o/web"), nil)
	made := createToken(t, f, c, `{"name":"ci","scopes":["read"],"repos":["o/web"]}`)
	for _, call := range []struct{ method, path, body string }{
		{http.MethodGet, followsURL, ""}, {http.MethodPost, followsURL, `{"repo":"o/web","id":1}`}, {http.MethodDelete, followsURL + "?repo=o/web&id=1", ""},
	} {
		if rec := bearerCall(f, made.Secret, call.method, call.path, call.body); rec.Code != http.StatusForbidden {
			t.Errorf("%s with a token: %d %s", call.method, rec.Code, rec.Body)
		}
	}
}

func (r *sseReader) follows(t *testing.T) {
	t.Helper()
	for range 50 {
		for _, line := range r.next(t) {
			if strings.Contains(line, `"type":"follows"`) {
				return
			}
		}
	}
	t.Fatal("the page was not told that a followed run changed")
}

func TestAPageIsToldThatWhatItFollowsChanged(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/api/stream?answers=true", "/api/stream?repo=o/r"} {
		s := newTestServer(t, newFakeHub(), nil, Options{Mode: core.ModeLocal, PingEvery: time.Hour})
		s.letFollow(t, allGoing("o/r"), nil)
		ts := httptest.NewServer(s.Handler())
		t.Cleanup(ts.Close)
		rd, _, resp := openStream(t, ts, path, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", path, resp.StatusCode)
		}
		rd.next(t)
		if rec := send(s.Handler(), http.MethodPost, followsURL, `{"repo":"o/r","id":7}`); rec.Code != http.StatusOK {
			t.Fatalf("follow: %d %s", rec.Code, rec.Body)
		}
		rd.follows(t)
		if rec := do(s.Handler(), http.MethodDelete, followsURL+"?repo=o/r&id=7", nil); rec.Code != http.StatusNoContent {
			t.Fatalf("stop: %d %s", rec.Code, rec.Body)
		}
		rd.follows(t)
	}
}

type pacing github.Pace

func (p pacing) Pace() github.Pace { return github.Pace(p) }

func TestTheBudgetOfTheServerBindsTheLooksAtFollowedRuns(t *testing.T) {
	t.Parallel()
	reset := time.Unix(1700000000, 0)
	for name, tc := range map[string]struct {
		parts followParts
		want  follow.Budget
	}{
		"nothing known":         {followParts{}, follow.Budget{}},
		"left is not known":     {followParts{left: func() int { return -1 }}, follow.Budget{}},
		"much is left":          {followParts{budget: pacing{Stretch: 1, Until: reset}, left: func() int { return 4000 }}, follow.Budget{Stretch: 1}},
		"little is left":        {followParts{budget: pacing{Stretch: 8, Until: reset}, left: func() int { return 99 }}, follow.Budget{Stretch: 8, Scarce: true}},
		"the share is spent":    {followParts{budget: pacing{Stretch: 20, Paused: true, Until: reset}}, follow.Budget{Stretch: 20, Until: reset}},
		"GitHub's limit is hit": {followParts{budget: pacing{Stretch: 20, Exhausted: true, Until: reset}}, follow.Budget{Stretch: 20, Until: reset}},
	} {
		if got := tc.parts.requests(); got != tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

func TestAMessageOnItsWayEndsBeforeATeamServerIsGone(t *testing.T) {
	t.Parallel()
	if follow.Farewell >= drainDelay {
		t.Fatalf("a message may take %s more, and the server is there for %s", follow.Farewell, drainDelay)
	}
}

func TestARepositoryThisServerDoesNotReadIsNotLookedAt(t *testing.T) {
	t.Parallel()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	s := newFollows(followParts{store: st, hub: &glancedRuns{err: live.ErrNotFollowed}})
	if _, err := s.Follow(t.Context(), strings.Repeat("a", 64), "o/r", 7, nil); !errors.Is(err, follow.ErrNotRead) {
		t.Fatalf("err = %v, want ErrNotRead", err)
	}
}

type slackEndpoint struct {
	*httptest.Server

	mu  sync.Mutex
	got []string
}

func newSlackEndpoint(t *testing.T) *slackEndpoint {
	t.Helper()
	e := &slackEndpoint{}
	e.Server = httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var in struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<16)).Decode(&in)
		e.mu.Lock()
		defer e.mu.Unlock()
		e.got = append(e.got, in.Text)
	}))
	t.Cleanup(e.Close)
	return e
}

func (e *slackEndpoint) texts() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.got)
}

func (s *localServer) post(t *testing.T, path, body string) (int, string) {
	t.Helper()
	resp, err := http.Post(s.base+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(out)
}

func TestARunThatEndsWhileTheServerIsOffIsToldOnceAtTheNextStart(t *testing.T) {
	ownFolders(t)
	slack, gh, dir := newSlackEndpoint(t), newPageGitHub(t), t.TempDir()
	t.Setenv("MITOSHI_TEST_FOLLOW_URL", slack.URL)
	file := filepath.Join(t.TempDir(), "mitoshi.yaml")
	if err := os.WriteFile(file, []byte("sinks:\n  - type: slack\n    name: team-slack\n    url_env: MITOSHI_TEST_FOLLOW_URL\n    on: [failure]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gh.goOn(true)
	first := serveFor(t, gh.URL, dir, "--config", file)
	if code, body := first.post(t, followsURL, `{"repo":"o/r","id":100,"sinks":["team-slack"]}`); code != http.StatusOK || !strings.Contains(body, `"status":"in_progress"`) || !strings.Contains(body, `"jobs_total":1`) {
		t.Fatalf("follow: %d %s", code, body)
	}
	first.stop()
	if got := slack.texts(); len(got) != 0 {
		t.Fatalf("told %q before the end", got)
	}

	gh.goOn(false)
	bases := []string{}
	for range 2 {
		again := serveFor(t, gh.URL, dir, "--config", file)
		bases = append(bases, again.base)
		for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			code, body := again.get(t, followsURL, "")
			if strings.Contains(body, `"status":"completed","conclusion":"failure"`) && strings.Contains(body, `"jobs_failed":1`) && len(slack.texts()) > 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the end was not seen or not told: %d %s, told %q", code, body, slack.texts())
			}
		}
		again.stop()
	}
	want := "*ci failed in o/r after 5m 00s*\n#1 one, on feat\n1 of 1 job failed, first test, step Run go test ./...\n" +
		"<" + bases[0] + "/#/run/o/r/100/1|Open in Mitoshi> · <https://github.test/o/r/actions/runs/100|Open on GitHub>"
	if got := slack.texts(); !slices.Equal(got, []string{want}) {
		t.Fatalf("told %q, want once\n%s", got, want)
	}
}
