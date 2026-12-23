package server

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"image/png"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

var previewRobots = map[string]string{
	"Discord":  "Mozilla/5.0 (compatible; Discordbot/2.0; +https://discordapp.com)",
	"Slack":    "Slackbot-LinkExpanding 1.0 (+https://api.slack.com/robots)",
	"X":        "Twitterbot/1.0",
	"WhatsApp": "WhatsApp/2.23.20.0",
	"Telegram": "TelegramBot (like TwitterBot)",
	"Facebook": "facebookexternalhit/1.1 (+http://www.facebook.com/externalhit_uatext.php)",
	"LinkedIn": "LinkedInBot/1.0 (compatible; Mozilla/5.0; Apache-HttpClient +http://www.linkedin.com)",
	"Teams":    "Mozilla/5.0 (Windows NT 6.1; WOW64) SkypeUriPreview Preview/0.5 skype-url-preview@microsoft.com",
	"iMessage": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_11_1) AppleWebKit/601.2.4 (KHTML, like Gecko) Version/9.0.1 Safari/601.2.4 facebookexternalhit/1.1 Facebot Twitterbot/1.0",
	"Mastodon": "Mastodon/4.3.0 (http.rb/5.2.0; +https://social.example/) Bot",
}

type cardHub struct {
	*fakeHub
	reads, github atomic.Int32
}

func (c *cardHub) Known(repo string, id int64, attempt int) (model.RunView, bool) {
	c.reads.Add(1)
	v, ok := c.views[id]
	return v, ok && strings.EqualFold(v.Run.Repo, repo) && (attempt == 0 || attempt == v.Run.Attempt)
}

func (c *cardHub) Sync(repo string) (model.RepoSync, bool) {
	c.reads.Add(1)
	return model.RepoSync{Repo: repo, Stored: len(c.fakeHub.Runs(strings.ToLower(repo)))}, true
}

func (c *cardHub) Runs(repo string) []model.RunSummary {
	c.reads.Add(1)
	runs := c.fakeHub.Runs(strings.ToLower(repo))
	if len(runs) == 0 {
		c.github.Add(1)
	}
	return runs
}

func (c *cardHub) View(_ context.Context, _ string, id int64, _ int) (model.RunView, error) {
	c.github.Add(1)
	return c.views[id], nil
}

type heldPulls struct {
	*fakePRs
	hub *cardHub
}

func (p *heldPulls) HeldPullRequest(_ context.Context, repo string, number int) (model.PRSummary, []model.Check, bool) {
	p.hub.reads.Add(1)
	at := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	pr := model.PRSummary{Repo: repo, Number: number, Title: "feat: veiled pull", Author: "veiled-author", Branch: "veiled-branch", Base: "veiled-base", State: model.PRStateOpen}
	switch number {
	case 7:
		return pr, []model.Check{{Name: "veiled-check", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, StartedAt: &at, DurationS: 754}}, true
	case 9:
		pr.HeadSHA = "feedbeef"
		return pr, []model.Check{{Name: "veiled-test", RunID: 42, Status: model.StatusInProgress, StartedAt: &at, DurationS: 5}, {Name: "veiled-other", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: &at, DurationS: 5}}, true
	case 11:
		pr.HeadSHA = "cafebabe"
		return pr, nil, true
	}
	return model.PRSummary{}, nil, false
}

type cardSite struct {
	t   *testing.T
	srv *Server
	hub *cardHub
	prs *fakePRs
	h   http.Handler

	mu  sync.Mutex
	now time.Time
}

func dashboardPage(t *testing.T) fstest.MapFS {
	t.Helper()
	page, err := os.ReadFile("../../web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	return fstest.MapFS{"index.html": {Data: page}, "theme.js": {Data: []byte("1")}, "assets/app.js": {Data: []byte("console.log(1)")}}
}

func shownRun(repo string, id int64, end model.Conclusion) model.RunView {
	at := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	v := model.RunView{ElapsedS: 754}
	v.Run = model.Run{RunRef: model.RunRef{Provider: "github", Repo: repo, ID: id, Attempt: 1}, Workflow: "nightly-build", Title: "fix: veiled title", Branch: "veiled-branch", Number: 77, Status: model.StatusCompleted, Conclusion: end}
	for i, name := range []string{"veiled-lint", "veiled-test", "veiled-deploy"} {
		j := model.JobView{QueueS: 2, OffsetS: float64(i * 100), DurationS: 90}
		j.Job = model.Job{ID: 10*id + int64(i), Name: name, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: &at}
		v.Jobs = append(v.Jobs, j)
	}
	v.Jobs[2].Conclusion = end
	return v
}

func newCardSite(t *testing.T, yaml string, tweak func(*Options)) *cardSite {
	t.Helper()
	s := &cardSite{t: t, hub: &cardHub{fakeHub: newFakeHub()}, prs: &fakePRs{}, now: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)}
	s.hub.views = map[int64]model.RunView{42: shownRun("acme/shop", 42, model.ConclusionFailure), 43: shownRun("acme/secret", 43, model.ConclusionFailure)}
	for _, repo := range []string{"acme/shop", "acme/secret"} {
		s.hub.runs[repo] = []model.RunSummary{{RunRef: model.RunRef{Repo: repo, ID: 44, Attempt: 1}, Workflow: "nightly-build", Title: "chore: only in the veiled list", Branch: "veiled-branch", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, DurationS: 90, JobsTotal: 3, JobsDone: 3}}
	}
	opt := Options{Mode: core.ModeLocal, Repos: []string{"acme/shop", "acme/empty"}, Actions: badgeConfig(t, yaml)}
	if tweak != nil {
		tweak(&opt)
	}
	s.srv = New(Deps{Hub: s.hub, PRs: &heldPulls{s.prs, s.hub}, UI: dashboardPage(t), Now: s.clock}, opt)
	s.h = s.srv.Handler()
	return s
}

func (s *cardSite) clock() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now
}

func (s *cardSite) wait(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = s.now.Add(d)
}

func as(agent string) func(*http.Request) {
	return func(r *http.Request) {
		r.Header.Set("User-Agent", agent)
		r.Header.Set("X-Request-Id", "card-test-1")
	}
}

func (s *cardSite) robot(target string) *httptest.ResponseRecorder {
	return s.ask(target, previewRobots["Discord"])
}

func (s *cardSite) ask(target, agent string) *httptest.ResponseRecorder {
	rec := do(s.h, http.MethodGet, target, as(agent))
	for tries := 0; tries < 20 && rec.Code == http.StatusServiceUnavailable && rec.Header().Get("Retry-After") != ""; tries++ {
		rec = do(s.h, http.MethodGet, target, as(agent))
	}
	return rec
}

func (s *cardSite) questions() int32 { return s.hub.reads.Load() + s.hub.github.Load() }

var metaTag = regexp.MustCompile(`<meta (?:property|name)="([^"]+)" content="([^"]*)"`)

func tagsOf(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	page := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("no page: %d %v", rec.Code, rec.Header())
	}
	head, _, whole := strings.Cut(page, "</head>")
	if !whole || strings.Count(page, "<title>") != 1 {
		t.Fatalf("a broken page: %s", page)
	}
	tags := map[string]string{}
	for _, m := range metaTag.FindAllStringSubmatch(head, -1) {
		if _, twice := tags[m[1]]; twice && m[1] != "theme-color" {
			t.Errorf("%s stands twice", m[1])
		}
		tags[m[1]] = html.UnescapeString(m[2])
	}
	_, title, _ := strings.Cut(head, "<title>")
	title, _, _ = strings.Cut(title, "</title>")
	tags["title"] = html.UnescapeString(title)
	return tags
}

func sameAnswer(t *testing.T, name string, got, want *httptest.ResponseRecorder) {
	t.Helper()
	if got.Code != want.Code || !bytes.Equal(got.Body.Bytes(), want.Body.Bytes()) || !maps.EqualFunc(got.Header(), want.Header(), slices.Equal[[]string]) {
		t.Errorf("%s: %d %v, %d bytes; the general answer is %d %v, %d bytes", name, got.Code, got.Header(), got.Body.Len(), want.Code, want.Header(), want.Body.Len())
	}
}

var marks = regexp.MustCompile(`[0-9a-f]{16,}`)

func saysNothing(t *testing.T, name string, rec *httptest.ResponseRecorder) {
	t.Helper()
	all := marks.ReplaceAllString(rec.Body.String()+fmt.Sprint(rec.Header()), "")
	for _, word := range []string{"veiled", "acme", "secret", "nightly", "Failed", "o/web", "754", "12m"} {
		if strings.Contains(all, word) {
			t.Errorf("%s says %q", name, word)
		}
	}
}

func hiddenPages(repo string) (pages []string) {
	for _, of := range []string{repo, "acme/nothing", "nobody/nothing", "acme/" + strings.Repeat("a", 300)} {
		for _, id := range []string{"42", "43", "44", "9"} {
			pages = append(pages, "/run/"+of+"/"+id+"/1", "/run/"+of+"/"+id+"/0?tab=jobs", "/run/"+of+"/"+id)
		}
		pages = append(pages, "/pr/"+of+"/7", "/r/"+of, "/r/"+of+"/runs")
	}
	return append(pages, "/run/acme", "/run", "/run/acme/shop/x/1", "/run/acme/shop/-1/1", "/run/acme/shop/42/x", "/run/acme%2Fshop/42/1", "/run/acme/sh%00op/42/1", "/runs?q=veiled", "/settings", "/nothing/at/all")
}

func hiddenPictures(repo string) (pictures []string) {
	for _, of := range []string{repo, "acme/nothing", "nobody/nothing"} {
		for _, id := range []string{"42", "43", "44", "9"} {
			pictures = append(pictures, "/card/run/"+of+"/"+id+"/1.png", "/card/run/"+of+"/"+id+"/0.png?v=0123456789abcdef")
		}
		pictures = append(pictures, "/card/pr/"+of+"/7.png", "/card/pr/"+of+"/8.png?v=0123456789abcdef", "/card/repo/"+of+".png")
	}
	return pictures
}

func TestALinkToARunShowsItsCard(t *testing.T) {
	t.Parallel()
	s := newCardSite(t, "", func(o *Options) { o.PublicURL = "https://ci.example.com/" })
	general := s.robot("/card/mitoshi.png")
	for name, agent := range previewRobots {
		tags := tagsOf(t, do(s.h, http.MethodGet, "/run/acme/shop/42/1?tab=jobs", as(agent)))
		for tag, want := range map[string]string{
			"title": "fix: veiled title · Mitoshi", "og:site_name": "Mitoshi", "og:type": "website", "og:title": "fix: veiled title", "og:url": "https://ci.example.com/run/acme/shop/42/1?tab=jobs",
			"og:description": "Failed on veiled-branch in acme/shop: veiled-deploy.", "description": "Failed on veiled-branch in acme/shop: veiled-deploy.",
			"og:image:width": "1200", "og:image:height": "630", "og:image:type": "image/png", "twitter:card": "summary_large_image",
			"twitter:label1": "Took", "twitter:data1": "12m 34s", "twitter:label2": "Jobs", "twitter:data2": "2 passed, 1 failed", "theme-color": "#f7616c",
		} {
			if tags[tag] != want {
				t.Errorf("%s reads %s as %q, want %q", name, tag, tags[tag], want)
			}
		}
		if !strings.Contains(tags["og:image:alt"], "1 of 3 jobs failed") {
			t.Errorf("%s: the picture is described as %q", name, tags["og:image:alt"])
		}
		path, ours := strings.CutPrefix(tags["og:image"], "https://ci.example.com")
		if !ours || !regexp.MustCompile(`^/card/run/acme/shop/42/1\.png\?v=[0-9a-f]{16}$`).MatchString(path) {
			t.Fatalf("%s: the picture is at %q", name, tags["og:image"])
		}
		pic := s.ask(path, agent)
		size, err := png.DecodeConfig(bytes.NewReader(pic.Body.Bytes()))
		if pic.Code != http.StatusOK || pic.Header().Get("Content-Type") != "image/png" || err != nil || size.Width != 1200 || size.Height != 630 || bytes.Equal(pic.Body.Bytes(), general.Body.Bytes()) {
			t.Errorf("%s: the picture: %d %v %v", name, pic.Code, pic.Header(), err)
		}
	}
	if n := s.hub.github.Load(); n != 0 || s.hub.touchedCount() != 0 {
		t.Errorf("the cards asked GitHub %d times", n)
	}
}

func TestARunThatOnlyTheListKnowsHasACard(t *testing.T) {
	t.Parallel()
	s := newCardSite(t, "", nil)
	for _, target := range []string{"/run/acme/shop/44/1", "/run/acme/shop/44/0", "/run/acme/shop/44", "/run/ACME/Shop/44/1"} {
		if tags := tagsOf(t, s.robot(target)); tags["og:title"] != "chore: only in the veiled list" || tags["theme-color"] != "#45b36b" {
			t.Errorf("GET %s: %v", target, tags)
		}
	}
	general := s.robot("/")
	sameAnswer(t, "another attempt of it", s.robot("/run/acme/shop/44/2"), general)
	sameAnswer(t, "a run nobody knows", s.robot("/run/acme/shop/45/1"), general)
	sameAnswer(t, "a repository without runs", s.robot("/run/acme/empty/44/1"), general)
	if n := s.hub.github.Load(); n != 0 {
		t.Errorf("the cards asked GitHub %d times", n)
	}
}

func (s *cardSite) shows(target string, want map[string]string, picture string) {
	s.t.Helper()
	tags := tagsOf(s.t, s.robot(target))
	for tag, value := range want {
		if tags[tag] != value {
			s.t.Errorf("GET %s has %s as %q, want %q", target, tag, tags[tag], value)
		}
	}
	path, ours := strings.CutPrefix(tags["og:image"], "http://example.com")
	if bare, mark, _ := strings.Cut(path, "?v="); !ours || bare != picture || len(mark) != 16 {
		s.t.Fatalf("GET %s: the picture is at %q", target, tags["og:image"])
	}
	pic := s.robot(path)
	if _, err := png.DecodeConfig(bytes.NewReader(pic.Body.Bytes())); pic.Code != http.StatusOK || err != nil || bytes.Equal(pic.Body.Bytes(), s.robot("/card/mitoshi.png").Body.Bytes()) {
		s.t.Errorf("GET %s: %d %v", path, pic.Code, err)
	}
	s.prs.mu.Lock()
	defer s.prs.mu.Unlock()
	if n := s.hub.github.Load(); n != 0 || s.prs.listHits+s.prs.metaHits+s.prs.countHit != 0 || s.hub.touchedCount() != 0 {
		s.t.Errorf("GET %s asked GitHub", target)
	}
}

func TestALinkToAPullRequestShowsItsCard(t *testing.T) {
	t.Parallel()
	s := newCardSite(t, "", nil)
	s.shows("/pr/acme/shop/7?tab=checks", map[string]string{
		"title": "feat: veiled pull · Mitoshi", "og:title": "feat: veiled pull", "og:url": "http://example.com/pr/acme/shop/7?tab=checks",
		"og:description": "#7 in acme/shop by veiled-author. Failed: veiled-check.", "theme-color": "#f7616c",
		"twitter:label1": "Took", "twitter:data1": "12m 34s", "twitter:label2": "Checks", "twitter:data2": "1 failed",
	}, "/card/pr/acme/shop/7.png")
	s.hub.runs["acme/shop"] = append(s.hub.runs["acme/shop"],
		model.RunSummary{RunRef: model.RunRef{Repo: "acme/shop", ID: 42, Attempt: 1}, SHA: "feedbeef", Workflow: "nightly-build", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure},
		model.RunSummary{RunRef: model.RunRef{Repo: "acme/shop", ID: 91, Attempt: 1}, SHA: "cafebabe", Workflow: "veiled-ci", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, DurationS: 60},
		model.RunSummary{RunRef: model.RunRef{Repo: "acme/shop", ID: 92, Attempt: 1}, SHA: "cafebabe", Workflow: "veiled-docs", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, DurationS: 5})
	s.shows("/pr/acme/shop/9", map[string]string{"og:description": "#9 in acme/shop by veiled-author. Failed: veiled-deploy.", "twitter:label2": "Checks", "twitter:data2": "3 passed, 1 failed"}, "/card/pr/acme/shop/9.png")
	s.shows("/pr/acme/shop/11", map[string]string{"og:description": "#11 in acme/shop by veiled-author. Failed: veiled-docs.", "twitter:data1": "1m 00s", "twitter:label2": "Runs", "twitter:data2": "1 passed, 1 failed"}, "/card/pr/acme/shop/11.png")
	general := s.robot("/")
	for _, target := range []string{"/pr/acme/shop/8", "/pr/acme/shop/0", "/pr/acme/shop", "/pr/acme/shop/7/files", "/pr/acme/nothing/7"} {
		sameAnswer(t, target, s.robot(target), general)
	}
	without := New(Deps{Hub: s.hub, UI: dashboardPage(t), Now: s.clock}, Options{Mode: core.ModeLocal, Repos: []string{"acme/shop"}}).Handler()
	sameAnswer(t, "without a source of pull requests", do(without, http.MethodGet, "/pr/acme/shop/7", as(previewRobots["Discord"])), general)
}

func TestALinkToARepositoryShowsItsCard(t *testing.T) {
	t.Parallel()
	s := newCardSite(t, "", nil)
	for target, link := range map[string]string{"/r/acme/shop": "/r/acme/shop", "/r/acme/shop/": "/r/acme/shop", "/r/acme/shop/runs?q=x": "/r/acme/shop/runs?q=x"} {
		s.shows(target, map[string]string{"title": "acme/shop · Mitoshi", "og:title": "acme/shop", "og:description": "Healthy.", "og:url": "http://example.com" + link, "theme-color": "#45b36b", "twitter:data1": "1m 30s"}, "/card/repo/acme/shop.png")
	}
	general := s.robot("/")
	for _, target := range []string{"/r/acme/empty", "/r/acme/nothing", "/r/acme", "/r", "/r/acme/shop/runs/x"} {
		sameAnswer(t, target, s.robot(target), general)
	}
}

func TestWhatMayNotBeReadShowsTheGeneralCard(t *testing.T) {
	t.Parallel()
	s := newCardSite(t, "", nil)
	page, pic := s.robot("/"), s.robot("/card/mitoshi.png")
	if tags := tagsOf(t, page); tags["og:title"] != "See what your pipeline is doing" || !regexp.MustCompile(`^http://example\.com/card/mitoshi\.png\?v=[0-9a-f]{16}$`).MatchString(tags["og:image"]) || tags["og:url"] != "" || tags["twitter:label1"] != "" {
		t.Errorf("the general page: %v", tags)
	}
	if pic.Code != http.StatusOK || pic.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("the general picture: %d %v", pic.Code, pic.Header())
	}
	for _, target := range hiddenPages("acme/secret") {
		rec := s.robot(target)
		sameAnswer(t, target, rec, page)
		saysNothing(t, target, rec)
	}
	for _, target := range hiddenPictures("acme/secret") {
		rec := s.robot(target)
		sameAnswer(t, target, rec, pic)
		saysNothing(t, target, rec)
	}
	for _, target := range []string{"/runs", "/settings/access", "/tests/speed/acme/site.io", "/queue/acme/next.js", "/nowhere"} {
		sameAnswer(t, target, s.robot(target), page)
	}
	if n := s.questions(); n != 0 {
		t.Errorf("%d questions about what may not be read", n)
	}
}

func TestACardClosesWithItsRepository(t *testing.T) {
	t.Parallel()
	s := newCardSite(t, "", nil)
	picture := tagsOf(t, s.robot("/run/acme/shop/42/1"))["og:image"]
	if !strings.Contains(picture, "/card/run/acme/shop/42/1.png") {
		t.Fatalf("the picture is at %q", picture)
	}
	open := s.robot(strings.TrimPrefix(picture, "http://example.com"))
	s.srv.repos.Remove("acme/shop")
	sameAnswer(t, "the page", s.robot("/run/acme/shop/42/1"), s.robot("/"))
	closed := s.robot(strings.TrimPrefix(picture, "http://example.com"))
	sameAnswer(t, "the picture", closed, s.robot("/card/mitoshi.png"))
	if bytes.Equal(open.Body.Bytes(), closed.Body.Bytes()) {
		t.Error("the picture of the run is still there")
	}
}

func TestAGuestOfAServerBehindAnAccessLinkSeesTheGeneralCard(t *testing.T) {
	t.Parallel()
	s := newCardSite(t, "", func(o *Options) { o.AccessToken = "secret-once" })
	page, pic := s.robot("/"), s.robot("/card/mitoshi.png")
	if tags := tagsOf(t, page); tags["og:title"] != "See what your pipeline is doing" || strings.Contains(page.Body.String(), "/assets/") {
		t.Errorf("the page of a guest: %v", tags)
	}
	for _, target := range append(hiddenPages("acme/shop"), "/?access=secret-once", "/run/acme/shop/42/1?access=secret-once") {
		rec := s.robot(target)
		sameAnswer(t, target, rec, page)
		saysNothing(t, target, rec)
	}
	for _, target := range hiddenPictures("acme/shop") {
		sameAnswer(t, target, s.robot(target), pic)
		sameAnswer(t, target+" in a browser", do(s.h, http.MethodGet, target, as("Mozilla/5.0")), pic)
	}
	for _, target := range []string{"/api/config", "/api/run?repo=acme/shop&id=42", "/api/runs?repo=acme/shop", "/robots.txt", "/favicon.svg", "/assets/app.js", "/theme.js"} {
		if rec := s.robot(target); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s as a robot: %d", target, rec.Code)
		}
	}
	browser := func(r *http.Request) {
		r.Header.Set("User-Agent", "Mozilla/5.0")
		r.Header.Set("Accept", "text/html")
	}
	if rec := do(s.h, http.MethodGet, "/run/acme/shop/42/1", browser); rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "og:") {
		t.Errorf("a browser without the link: %d %s", rec.Code, rec.Body.String())
	}
	if n := s.questions(); n != 0 {
		t.Errorf("%d questions for guests", n)
	}
	if rec := do(s.h, http.MethodGet, "/?access=secret-once", browser); rec.Code != http.StatusSeeOther || len(rec.Result().Cookies()) != 1 {
		t.Errorf("a robot spent the access link: %d", rec.Code)
	}
}

func TestATeamShowsOnlyTheGeneralCard(t *testing.T) {
	t.Parallel()
	hub := &cardHub{}
	f := newSSOFixtureTweaked(t, ssoPolicy, nil)
	hub.fakeHub = f.hub
	hub.views = map[int64]model.RunView{42: shownRun("o/web", 42, model.ConclusionFailure), 43: shownRun("o/secret", 43, model.ConclusionFailure)}
	f.srv = New(Deps{Hub: hub, PRs: &heldPulls{&fakePRs{}, hub}, UI: dashboardPage(t), Store: f.store, Now: f.srv.now}, f.srv.opt)
	f.h = f.srv.Handler()
	f.allow("alice", "o/web")
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	if rec := f.get("/api/config", alice); rec.Code != http.StatusOK {
		t.Fatalf("alice is not signed in: %d", rec.Code)
	}
	before, rows := f.repoCalls("alice", "o/web")+f.repoCalls("alice", "o/secret"), len(f.auditRows(t, "o"))
	ask := func(target string, c *http.Cookie) *httptest.ResponseRecorder {
		return do(f.h, http.MethodGet, target, func(r *http.Request) {
			as(previewRobots["Slack"])(r)
			if c != nil {
				r.AddCookie(c)
			}
		})
	}
	page, pic := ask("/", nil), ask("/card/mitoshi.png", nil)
	if tags := tagsOf(t, page); tags["og:title"] != "See what your pipeline is doing" {
		t.Errorf("the general page: %v", tags)
	}
	for name, cookie := range map[string]*http.Cookie{"nobody": nil, "a made up session": {Name: httpx.CookieName(auth.SessionCookie, true), Value: "made-up"}, "alice": alice} {
		for _, repo := range []string{"o/web", "o/secret"} {
			for _, target := range hiddenPages(repo) {
				rec := ask(target, cookie)
				sameAnswer(t, name+" at "+target, rec, page)
				saysNothing(t, name+" at "+target, rec)
			}
			for _, target := range hiddenPictures(repo) {
				sameAnswer(t, name+" at "+target, ask(target, cookie), pic)
			}
		}
	}
	if n := hub.reads.Load() + hub.github.Load(); n != 0 {
		t.Errorf("%d questions about runs", n)
	}
	if after := f.repoCalls("alice", "o/web") + f.repoCalls("alice", "o/secret"); after != before {
		t.Errorf("%d questions about what alice may read", after-before)
	}
	if now := len(f.auditRows(t, "o")); now != rows || f.srv.metrics.OutOfReach.Load() != 0 {
		t.Errorf("%d new audit rows, %d reads out of reach", now-rows, f.srv.metrics.OutOfReach.Load())
	}
}

func TestEveryAddressThatIsNoPictureIsTheSame404(t *testing.T) {
	t.Parallel()
	targets := []string{
		"/card/", "/card/run", "/card/run/", "/card/other.png", "/card/mitoshi.svg", "/card/mitoshi.png/x", "/card/run/acme/shop/42", "/card/run/acme/shop/42/1", "/card/run/acme/shop/42/1.svg", "/card/run/acme/shop/42/1.png.png", "/card/run/acme/shop/42/.png",
		"/card/run/acme/shop/x/1.png", "/card/run/acme/shop/-42/1.png", "/card/run/acme/shop/0/1.png", "/card/run/acme/shop/42/-1.png", "/card/run/acme/shop/42/+1.png", "/card/run/acme/shop/42/1%20.png", "/card/run/acme/shop/99999999999999999999/1.png", "/card/run/acme/shop/42/1/1.png",
		"/card/run/acme/sh%00op/42/1.png", "/card/run/acme%2Fshop/42/1.png", "/card/run/acme/shop%2F42/1.png", "/card/run/*/*/42/1.png", "/card/run/acme/sh%D0%BEp/42/1.png", "/card/run/acme/" + strings.Repeat("a", 300) + "/42/1.png",
		"/card/run/acme/secret/x/1.png", "/card/run/acme/shop/42%0A/1.png",
		"/card/pr", "/card/pr/acme/shop", "/card/pr/acme/shop/7", "/card/pr/acme/shop/x.png", "/card/pr/acme/shop/0.png", "/card/pr/acme/shop/-7.png", "/card/pr/acme/shop/7/1.png", "/card/pr/acme/secret/7.svg", "/card/pr/acme/sh%00op/7.png",
		"/card/repo", "/card/repo/acme", "/card/repo/acme/shop", "/card/repo/acme/shop.svg", "/card/repo/acme/.png", "/card/repo/acme/..png", "/card/repo/acme/sh%00op.png", "/card/repo/acme/secret/runs.png", "/card/repo/acme%2Fshop.png",
	}
	s, off := newCardSite(t, "", nil), newCardSite(t, "features: { cards: false }\n", nil)
	check := func(s *cardSite, target string) {
		t.Helper()
		if rec := s.robot(target); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"detail":"not found"`) || rec.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("GET %s: %d %v %.200s", target, rec.Code, rec.Header(), rec.Body.String())
		}
	}
	for _, target := range targets {
		check(s, target)
		check(off, target)
	}
	for _, target := range append(hiddenPictures("acme/shop"), "/card/mitoshi.png") {
		check(off, target)
	}
	if n := s.questions() + off.questions(); n != 0 {
		t.Errorf("%d questions for answers that say not found", n)
	}
}

func TestACardPathNeverReachesAnotherRoute(t *testing.T) {
	t.Parallel()
	s := newCardSite(t, "", func(o *Options) { o.AccessToken = "secret-once" })
	browser := as("Mozilla/5.0")
	for _, target := range []string{
		"/card/../api/config", "/card/%2E%2E/api/config", "/card/..%2Fapi%2Fconfig", "/card/run/../../api/config", "/card//../api/config", "/card/./../api/runs?repo=acme/shop", "/card/run/acme/%2E%2E/%2E%2E/%2E%2E/api/config",
		"//card/../api/config", "/card/;/../../api/config", "/card", "/card?access=nope", "/Card/mitoshi.png", "/cardX/mitoshi.png", "/cards",
	} {
		rec := do(s.h, http.MethodGet, target, browser)
		if rec.Code == http.StatusOK {
			t.Errorf("GET %s: %s", target, rec.Body.String())
		}
		if to := rec.Header().Get("Location"); to != "" {
			if next := do(s.h, http.MethodGet, to, browser); next.Code != http.StatusUnauthorized && next.Code != http.StatusNotFound {
				t.Errorf("GET %s leads to %s: %d", target, to, next.Code)
			}
		}
	}
}

func TestCardsThatAreOffLeaveEveryPageAlone(t *testing.T) {
	t.Parallel()
	s := newCardSite(t, "features: { cards: false }\n", nil)
	file, _ := os.ReadFile("../../web/index.html")
	for _, target := range []string{"/", "/run/acme/shop/42/1", "/pr/acme/shop/7", "/r/acme/shop", "/runs"} {
		if rec := s.robot(target); rec.Code != http.StatusOK || rec.Body.String() != string(file) {
			t.Errorf("GET %s: %d %s", target, rec.Code, rec.Body.String())
		}
	}
	gated := newCardSite(t, "features: { cards: false }\n", func(o *Options) { o.AccessToken = "secret-once" })
	if rec := gated.robot("/"); rec.Code != http.StatusUnauthorized {
		t.Errorf("a robot at the access link: %d", rec.Code)
	}
	if n := s.questions(); n != 0 {
		t.Errorf("%d questions", n)
	}
}

func TestABrowserGetsThePageAsItIs(t *testing.T) {
	t.Parallel()
	s := newCardSite(t, "", nil)
	file, _ := os.ReadFile("../../web/index.html")
	browser := func(r *http.Request) {
		r.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 13; CUBOT P80) AppleWebKit/537.36 Chrome/130 Mobile Safari/537.36")
		r.Header.Set("Sec-Fetch-Mode", "navigate")
		r.Header.Set("Sec-Fetch-Dest", "document")
	}
	rec := do(s.h, http.MethodGet, "/run/acme/shop/42/1", browser)
	if rec.Code != http.StatusOK || rec.Body.String() != string(file) || rec.Header().Get("ETag") == "" {
		t.Errorf("a browser: %d %v", rec.Code, rec.Header())
	}
	again := do(s.h, http.MethodGet, "/run/acme/shop/42/1", func(r *http.Request) {
		browser(r)
		r.Header.Set("If-None-Match", rec.Header().Get("ETag"))
	})
	if again.Code != http.StatusNotModified {
		t.Errorf("the same page: %d", again.Code)
	}
	if n := s.questions(); n != 0 {
		t.Errorf("%d questions for a browser", n)
	}
	unknown := do(s.h, http.MethodGet, "/run/acme/shop/42/1", as("some-new-chat/1.0"))
	if tags := tagsOf(t, unknown); tags["og:title"] != "fix: veiled title" || tags["title"] != "> ~/mitoshi" || strings.Count(unknown.Body.String(), `name="theme-color"`) != 2 || strings.Contains(unknown.Body.String(), "#f7616c") {
		t.Errorf("a client nobody knows: %v", tags)
	}
	for _, target := range []string{"/assets/app.js", "/theme.js"} {
		plain := do(s.h, http.MethodGet, target, browser)
		if rec := s.robot(target); rec.Code != http.StatusOK || rec.Body.String() != plain.Body.String() || rec.Header().Get("ETag") != plain.Header().Get("ETag") {
			t.Errorf("GET %s as a robot: %d %v", target, rec.Code, rec.Header())
		}
	}
	if rec := s.robot("/nothing.js"); rec.Code != http.StatusNotFound {
		t.Errorf("a file that is not there: %d", rec.Code)
	}
}

func TestTheWordsOfARunCannotLeaveTheirTag(t *testing.T) {
	t.Parallel()
	s := newCardSite(t, "", nil)
	v := shownRun("acme/shop", 42, model.ConclusionFailure)
	v.Run.Title = `"><script>alert(1)</script></title><img src=x onerror=alert(2)> & 'more' ` + "\u202e\x00\nline"
	v.Run.Branch = `x" onload="y`
	v.Jobs[2].Name = `</head><body>`
	s.hub.views[42] = v
	rec := s.robot("/run/acme/shop/42/1")
	page := rec.Body.String()
	tags := tagsOf(t, rec)
	if want := `"><script>alert(1)</script></title><img src=x onerror=alert(2)> & 'more' line`; tags["og:title"] != want || tags["title"] != want+" · Mitoshi" {
		t.Errorf("the title: %q and %q", tags["og:title"], tags["title"])
	}
	for _, bad := range []string{"<script>alert", "<img", `x" onload`, "\u202e", "\x00"} {
		if strings.Contains(page, bad) {
			t.Errorf("the page has %q", bad)
		}
	}
	if strings.Count(page, "<body>") != 1 || strings.Count(page, "</head>") != 1 || strings.Index(page, "og:image") > 32_000 {
		t.Errorf("the page: %s", page)
	}
}

func TestTheAddressesOfACardAreAbsolute(t *testing.T) {
	t.Parallel()
	proxied := func(peer, host, proto string) func(*http.Request) {
		return func(r *http.Request) {
			as(previewRobots["Slack"])(r)
			r.Host, r.RemoteAddr = "127.0.0.1:7790", peer
			r.Header.Set("X-Forwarded-Host", host)
			r.Header.Set("X-Forwarded-Proto", proto)
		}
	}
	near, far := "127.0.0.1:5555", "192.0.2.7:5555"
	own := newCardSite(t, "", func(o *Options) { o.PublicURL = "https://ci.example.com" })
	local := newCardSite(t, "", nil)
	trusting := newCardSite(t, "", func(o *Options) { o.TrustedProxies = mustPrefixes(t, "192.0.2.0/24") })
	for name, c := range map[string]struct {
		site *cardSite
		ask  func(*http.Request)
		want string
	}{
		"the public address wins":        {own, proxied(near, "other.example", "http"), "https://ci.example.com"},
		"a tunnel on the same machine":   {local, proxied(near, "preview.example", "https"), "https://preview.example"},
		"its first address":              {local, proxied(near, "preview.example, inner", "https, http"), "https://preview.example"},
		"another machine is not trusted": {local, proxied(far, "evil.example", "https"), "http://127.0.0.1:7790"},
		"a proxy of the configuration":   {trusting, proxied(far, "ci.example:8443", "https"), "https://ci.example:8443"},
		"a host that is none":            {local, proxied(near, `evil"><script>`, "javascript"), "http://127.0.0.1:7790"},
		"a host with a path":             {local, proxied(near, "evil.example/x?", "https"), "https://127.0.0.1:7790"},
		"a host with a login":            {local, proxied(near, "a@evil.example", "https"), "https://127.0.0.1:7790"},
	} {
		rec := do(c.site.h, http.MethodGet, "/run/acme/shop/42/1?access=x&y=z", c.ask)
		tags := tagsOf(t, rec)
		if tags["og:url"] != c.want+"/run/acme/shop/42/1?y=z" || !strings.HasPrefix(tags["og:image"], c.want+"/card/run/acme/shop/42/1.png?v=") {
			t.Errorf("%s: %q and %q", name, tags["og:url"], tags["og:image"])
		}
	}
	strange := do(local.h, http.MethodGet, "/run/acme/shop/42/1", func(r *http.Request) {
		as(previewRobots["Slack"])(r)
		r.Host = `x"y`
	})
	if tags := tagsOf(t, strange); tags["og:image"] != "" || tags["og:url"] != "" || tags["og:title"] == "" {
		t.Errorf("without a host: %v", tags)
	}
}

func TestACardFollowsItsRun(t *testing.T) {
	t.Parallel()
	s := newCardSite(t, "", nil)
	live := shownRun("acme/shop", 42, "")
	live.Run.Status, live.Jobs[2].Status = model.StatusInProgress, model.StatusInProgress
	s.hub.views[42] = live
	first := tagsOf(t, s.robot("/run/acme/shop/42/1"))
	if first["theme-color"] != "#4fa8ff" || first["twitter:label1"] != "Running for" || first["twitter:data2"] != "2 of 3 done" {
		t.Errorf("while it runs: %v", first)
	}
	s.hub.runs["acme/shop"] = append(s.hub.runs["acme/shop"], model.RunSummary{RunRef: model.RunRef{Repo: "acme/shop", ID: 42, Attempt: 1}, Workflow: "nightly-build", Title: "fix: veiled title", Branch: "veiled-branch", Status: model.StatusCompleted, Conclusion: model.ConclusionCancelled, DurationS: 800, JobsTotal: 3, JobsDone: 3})
	s.wait(time.Minute)
	second := tagsOf(t, s.robot("/run/acme/shop/42/1"))
	if second["og:description"] != "Cancelled on veiled-branch in acme/shop." || second["og:image"] == first["og:image"] {
		t.Errorf("the list knows that it ended: %v", second)
	}
	s.hub.views[42] = shownRun("acme/shop", 42, model.ConclusionSuccess)
	s.wait(time.Minute)
	third := tagsOf(t, s.robot("/run/acme/shop/42/1"))
	if third["twitter:data2"] != "3 passed" || third["og:image"] == second["og:image"] {
		t.Errorf("after the end: %v", third)
	}
}

func TestTheHeadersOfACard(t *testing.T) {
	t.Parallel()
	s := newCardSite(t, "", nil)
	for _, target := range []string{"/card/mitoshi.png", "/card/run/acme/shop/42/1.png", "/card/pr/acme/shop/7.png", "/card/repo/acme/shop.png"} {
		rec := s.robot(target)
		tag := rec.Header().Get("ETag")
		for name, want := range map[string]string{
			"Content-Type": "image/png", "Cache-Control": "no-cache", "Content-Security-Policy": "default-src 'none'; sandbox", "X-Content-Type-Options": "nosniff",
			"Cross-Origin-Resource-Policy": "cross-origin", "Set-Cookie": "", "Access-Control-Allow-Origin": "", "Last-Modified": "",
		} {
			if got := rec.Header().Get(name); got != want {
				t.Errorf("GET %s: %s is %q, want %q", target, name, got, want)
			}
		}
		again := do(s.h, http.MethodGet, target, func(r *http.Request) { r.Header.Set("If-None-Match", tag) })
		if len(tag) < 10 || again.Code != http.StatusNotModified || again.Body.Len() != 0 {
			t.Errorf("GET %s again: %d %v", target, again.Code, again.Header())
		}
		if head := do(s.h, http.MethodHead, target, nil); head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("ETag") != tag {
			t.Errorf("HEAD %s: %d, %d bytes", target, head.Code, head.Body.Len())
		}
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodOptions} {
			if rec := do(s.h, method, target, func(r *http.Request) { r.Header.Set("X-Requested-With", "mitoshi") }); rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusForbidden {
				t.Errorf("%s %s: %d", method, target, rec.Code)
			}
		}
	}
	page := s.robot("/run/acme/shop/42/1")
	if page.Header().Get("Cache-Control") != "no-cache" || page.Header().Get("Content-Encoding") != "" || !strings.Contains(page.Header().Get("Vary"), "User-Agent") {
		t.Errorf("the page: %v", page.Header())
	}
	same := do(s.h, http.MethodGet, "/run/acme/shop/42/1", func(r *http.Request) {
		as(previewRobots["Discord"])(r)
		r.Header.Set("If-None-Match", page.Header().Get("ETag"))
		r.Header.Set("Accept-Encoding", "gzip, br")
	})
	if same.Code != http.StatusNotModified || same.Body.Len() != 0 {
		t.Errorf("the same page: %d, %d bytes", same.Code, same.Body.Len())
	}
	if head := do(s.h, http.MethodHead, "/run/acme/shop/42/1", as(previewRobots["Discord"])); head.Code != http.StatusOK || head.Header().Get("ETag") != page.Header().Get("ETag") {
		t.Errorf("HEAD: %d %v", head.Code, head.Header())
	}
}

func TestManyRequestsForACardCostOneRead(t *testing.T) {
	t.Parallel()
	s := newCardSite(t, "", nil)
	var wg sync.WaitGroup
	for range 60 {
		wg.Go(func() {
			if rec := s.robot("/card/run/acme/shop/42/1.png"); rec.Code != http.StatusOK {
				t.Errorf("a picture: %d", rec.Code)
			}
			if rec := s.robot("/run/acme/shop/42/1"); rec.Code != http.StatusOK {
				t.Errorf("a page: %d", rec.Code)
			}
		})
	}
	wg.Wait()
	if n := s.questions(); n > 3 {
		t.Errorf("120 requests: %d questions", n)
	}
}
