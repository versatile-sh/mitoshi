package server

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/badge"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type countedStore struct {
	model.Store
	model.E2EStore
	lists, reports atomic.Int32
	err            error
	before         func()
}

func (c *countedStore) E2ERuns(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ERunSummary, bool, error) {
	c.lists.Add(1)
	if c.before != nil {
		c.before()
	}
	if err := cmp.Or(c.err, ctx.Err()); err != nil {
		return nil, false, err
	}
	return c.E2EStore.E2ERuns(ctx, repo, w)
}

func (c *countedStore) E2ERun(ctx context.Context, ref model.RunRef) (model.E2ERunReport, bool, error) {
	c.reports.Add(1)
	return c.E2EStore.E2ERun(ctx, ref)
}

type quietHub struct {
	*fakeHub
	held  int
	asked atomic.Int32
}

func (q *quietHub) Sync(repo string) (model.RepoSync, bool) {
	return model.RepoSync{Repo: repo, Stored: q.held}, true
}

func (q *quietHub) Runs(repo string) []model.RunSummary {
	q.asked.Add(1)
	return q.fakeHub.Runs(repo)
}

type badgeSite struct {
	t   *testing.T
	srv *Server
	st  *countedStore
	hub *quietHub
	log *bytes.Buffer
	h   http.Handler

	mu  sync.Mutex
	now time.Time
}

const shopBadges = "badges:\n  - { repo: acme/shop, workflows: [E2E Tests], branches: [release, \"feat/<b>&\"] }\n  - { repo: acme/gone }\n"

func badgeConfig(t *testing.T, yaml string) *config.Config {
	t.Helper()
	conf, err := config.Parse("mitoshi.yaml", []byte(yaml), nil)
	if err != nil {
		t.Fatal(err)
	}
	return conf
}

func newBadgeSite(t *testing.T, yaml string, tweak func(*Options)) *badgeSite {
	t.Helper()
	mem, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	b := &badgeSite{
		t: t, st: &countedStore{Store: mem, E2EStore: mem.(model.E2EStore)}, hub: &quietHub{fakeHub: newFakeHub(), held: 30},
		log: &bytes.Buffer{}, now: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC),
	}
	refs := &model.BranchBook{}
	refs.Set("acme/shop", "main")
	opt := Options{Mode: core.ModeLocal, Repos: []string{"acme/shop", "acme/secret"}, Actions: badgeConfig(t, yaml)}
	if tweak != nil {
		tweak(&opt)
	}
	b.srv = New(Deps{Hub: b.hub, UI: testUI, Store: b.st, Branches: refs, Now: b.clock, Logger: slog.New(slog.NewTextHandler(b.log, nil))}, opt)
	b.h = b.srv.Handler()
	return b
}

func (b *badgeSite) clock() time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.now
}

func (b *badgeSite) wait(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.now = b.now.Add(d)
}

func (b *badgeSite) put(repo string, id int64, attempt int, workflow, branch, class, results string, notes ...string) {
	b.t.Helper()
	outcomes := map[rune]model.E2EOutcome{'P': model.E2EPassed, 'F': model.E2EFailed, 'N': model.E2ENotRun}
	run := model.E2ERun{Framework: model.E2EPlaywright, Status: model.E2EAttemptPassed, Unavailable: []string{}, Projects: []model.E2EProject{{Name: "chromium"}}}
	var tests []model.E2ETestRecord
	for i, r := range results {
		if outcomes[r] == model.E2EFailed {
			run.Status = model.E2EAttemptFailed
		}
		one := model.E2ETest{ID: fmt.Sprintf("%032x", i+1), Spec: "e2e/hidden-spec.ts", Project: "chromium", TitlePath: []string{"hidden title"}, Outcome: outcomes[r]}
		run.Tests = append(run.Tests, one)
		tests = append(tests, model.E2ETestRecord{Test: one, Attempts: []model.E2EAttempt{{Status: "failed", Errors: []model.E2EError{{Message: "hidden error"}}}}})
	}
	run.FailureGroups = []model.E2EFailureGroup{{ID: "g", Message: "hidden error", Count: 1}}
	rec := model.E2ERecord{
		Ref: model.RunRef{Provider: "github", Repo: repo, ID: id, Attempt: attempt}, RunNumber: 77, Workflow: workflow, Branch: branch, SHA: strings.Repeat("c0ffee", 7)[:40], RefClass: class,
		At: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC).Add(time.Duration(id)*time.Minute + time.Duration(attempt)*time.Hour), Runs: []model.E2ERunRecord{{Run: run, Tests: tests}},
	}
	for _, n := range notes {
		rec.Coverage = append(rec.Coverage, model.CoverageNote{Reason: n, Artifact: "hidden-artifact", Count: 1})
	}
	if err := b.st.PutE2E(context.Background(), rec); err != nil {
		b.t.Fatal(err)
	}
}

func (b *badgeSite) get(target string) *httptest.ResponseRecorder {
	return do(b.h, http.MethodGet, target, func(r *http.Request) { r.Header.Set("X-Request-Id", "badge-test-1") })
}

func (b *badgeSite) reads() int32 { return b.st.lists.Load() + b.st.reports.Load() }

func (b *badgeSite) shows(target string, passed bool, failed int) {
	b.t.Helper()
	rec := b.get(target)
	if rec.Code != http.StatusOK || rec.Body.String() != string(badge.SVG(passed, failed)) {
		b.t.Errorf("GET %s: %d %s, want passed %v and %d failed", target, rec.Code, rec.Body.String(), passed, failed)
	}
}

func TestABadgeShowsTheNewestRunOfTheDefaultBranch(t *testing.T) {
	t.Parallel()
	b := newBadgeSite(t, shopBadges, nil)
	const shop = "/badge/acme/shop.svg"
	later := func() { b.wait(2 * time.Minute) }
	b.shows(shop, false, 0)
	b.put("acme/shop", 1, 1, "E2E Tests", "main", model.RefDefault, "PPFF")
	later()
	b.shows(shop, false, 2)
	b.put("acme/shop", 2, 1, "E2E Tests", "main", model.RefDefault, "PPPP")
	b.shows(shop, false, 2)
	later()
	b.shows(shop, true, 0)
	b.shows("/badge/Acme/SHOP.svg", true, 0)

	b.put("acme/shop", 3, 1, "E2E Tests", "main", model.RefPR, "FFFF")
	b.put("acme/shop", 4, 1, "E2E Tests", "release", model.RefPR, "FFFF")
	b.put("acme/shop", 5, 1, "E2E Tests", "release", model.RefOther, "FPPP")
	b.put("acme/shop", 1, 2, "E2E Tests", "main", model.RefDefault, "FFFF")
	later()
	b.shows(shop, true, 0)
	b.shows(shop+"?workflow=e2e+tests", true, 0)
	b.shows(shop+"?branch=release", false, 1)
	b.shows(shop+"?branch=release&workflow=E2E%20Tests", false, 1)

	b.put("acme/shop", 6, 1, "nightly", "main", model.RefDefault, "FF")
	later()
	b.shows(shop, false, 2)
	b.shows(shop+"?workflow=E2E%20Tests", true, 0)
	b.put("acme/shop", 7, 1, "E2E Tests", "main", model.RefDefault, "PPN")
	later()
	b.shows(shop, false, 0)
}

func TestABadgeOfARunThatRanAgainJoinsItsAttempts(t *testing.T) {
	t.Parallel()
	b := newBadgeSite(t, shopBadges, nil)
	b.put("acme/shop", 9, 1, "E2E Tests", "main", model.RefDefault, "FPP")
	b.shows("/badge/acme/shop.svg", false, 1)
	b.put("acme/shop", 9, 2, "E2E Tests", "main", model.RefDefault, "P", model.SkipOtherAttempt)
	b.wait(2 * time.Minute)
	b.shows("/badge/acme/shop.svg", true, 0)
	b.put("acme/shop", 10, 2, "E2E Tests", "main", model.RefDefault, "P", model.SkipOtherAttempt)
	b.wait(2 * time.Minute)
	b.shows("/badge/acme/shop.svg", false, 0)
}

func TestABadgeSaysUnknownWhenANewerRunLeftNoResults(t *testing.T) {
	t.Parallel()
	row := func(id int64, attempt int, workflow, branch, event string, status model.Status, c model.Conclusion) model.RunSummary {
		return model.RunSummary{RunRef: model.RunRef{Provider: "github", Repo: "acme/shop", ID: id, Attempt: attempt}, Workflow: workflow, Branch: branch, Event: event, Status: status, Conclusion: c}
	}
	const done = model.StatusCompleted
	for name, c := range map[string]struct {
		row                    model.RunSummary
		afterPass, afterFailed bool
	}{
		"a newer run failed":                 {row(6, 1, "e2e tests", "main", "push", done, model.ConclusionFailure), true, true},
		"a newer run could not start":        {row(6, 1, "E2E Tests", "main", "push", done, "startup_failure"), true, true},
		"a newer run ran out of time":        {row(6, 1, "E2E Tests", "main", "schedule", done, model.ConclusionTimedOut), true, true},
		"the same run ran again and failed":  {row(5, 2, "E2E Tests", "main", "push", done, model.ConclusionFailure), true, true},
		"a newer run succeeded":              {row(6, 1, "E2E Tests", "main", "push", done, model.ConclusionSuccess), false, true},
		"a newer run was cancelled":          {row(6, 1, "E2E Tests", "main", "push", done, model.ConclusionCancelled), false, false},
		"a newer run is still going":         {row(6, 1, "E2E Tests", "main", "push", model.StatusInProgress, ""), false, false},
		"the run that is stored":             {row(5, 1, "E2E Tests", "main", "push", done, model.ConclusionFailure), false, false},
		"an older run":                       {row(4, 3, "E2E Tests", "main", "push", done, model.ConclusionFailure), false, false},
		"another workflow":                   {row(6, 1, "lint", "main", "push", done, model.ConclusionFailure), false, false},
		"another branch":                     {row(6, 1, "E2E Tests", "feature", "push", done, model.ConclusionFailure), false, false},
		"a pull request from the same name":  {row(6, 1, "E2E Tests", "main", "pull_request", done, model.ConclusionFailure), false, false},
		"a pull request that runs on target": {row(6, 1, "E2E Tests", "main", "pull_request_target", done, model.ConclusionFailure), false, false},
	} {
		for results, unknown := range map[string]bool{"PP": c.afterPass, "PF": c.afterFailed} {
			t.Run(name+" after "+results, func(t *testing.T) {
				t.Parallel()
				b := newBadgeSite(t, shopBadges, nil)
				b.put("acme/shop", 5, 1, "E2E Tests", "main", model.RefDefault, results)
				b.hub.runs["acme/shop"] = []model.RunSummary{c.row}
				failed := strings.Count(results, "F")
				if unknown {
					b.shows("/badge/acme/shop.svg", false, 0)
					return
				}
				b.shows("/badge/acme/shop.svg", failed == 0, failed)
			})
		}
	}
}

func TestAPullRequestNeverChangesTheBadgeOfABranchWithItsName(t *testing.T) {
	t.Parallel()
	const release = "/badge/acme/shop.svg?branch=release"
	b := newBadgeSite(t, shopBadges, nil)
	b.put("acme/shop", 5, 1, "E2E Tests", "release", model.RefOther, "PP")
	b.put("acme/shop", 6, 1, "E2E Tests", "release", model.RefPR, "FF")
	row := model.RunSummary{RunRef: model.RunRef{Repo: "acme/shop", ID: 7, Attempt: 1}, Workflow: "E2E Tests", Branch: "release", Event: "pull_request", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure}
	b.hub.runs["acme/shop"] = []model.RunSummary{row}
	b.shows(release, true, 0)
	row.Event = "push"
	b.hub.runs["acme/shop"] = []model.RunSummary{row}
	b.wait(2 * time.Minute)
	b.shows(release, false, 0)
}

func TestEveryBadgeThatIsNotOpenIsTheSame404(t *testing.T) {
	t.Parallel()
	targets := []string{
		"/badge/acme/secret.svg", "/badge/acme/nothing.svg", "/badge/acme/gone.svg", "/badge/nobody/nothing.svg", "/badge/local/shop.svg",
		"/badge/acme/shop", "/badge/acme/shop.png", "/badge/acme/shop.SVG", "/badge/acme/shop.svg.svg", "/badge/acme/shop.svg%20", "/badge/acme/.svg", "/badge/acme/svg",
		"/badge/", "/badge/acme/", "/badge/acme", "/badge/shop.svg", "/badge/acme/shop/shop.svg", "/badge/acme/shop.svg/x", "/badge/acme/shop.svg/",
		"/badge/acme%2Fshop.svg", "/badge/acme%2Fshop/x.svg", "/badge/x/acme%2Fshop.svg", "/badge/acme/shop%2F.svg", "/badge/acme/x%2F..%2Fshop.svg", "/badge/acme/..%2Facme%2Fshop.svg",
		"/badge/%2E%2E/shop.svg", "/badge/acme/%2E%2E.svg", "/badge/%2E/shop.svg", "/badge/%5Cacme/shop.svg",
		"/badge/acme/shop%00.svg", "/badge/acme/shop%0A.svg", "/badge/acme%0A/shop.svg", "/badge/acme/%0Ashop.svg", "/badge/acme/shop%20.svg", "/badge/acme/shop%3F.svg", "/badge/acme/shop%23.svg",
		"/badge/acme/%C5%BFhop.svg", "/badge/ac%EF%BD%8De/shop.svg", "/badge/acme/sh%D0%BEp.svg", "/badge/acme/shop%FF.svg",
		"/badge/*/*.svg", "/badge/acme/*.svg", "/badge/%2A/shop.svg", "/badge/acme/%25.svg", "/badge/acme/sho_.svg", "/badge/acme/%7Bfile%7D.svg",
		"/badge/acme/secret.svg?branch=release", "/badge/acme/secret.svg?workflow=E2E%20Tests", "/badge/acme/secret.svg?repo=acme/shop", "/badge/acme/nothing.svg?access=x",
		"/badge/acme/" + strings.Repeat("a", 200) + ".svg", "/badge/" + strings.Repeat("a", 5000) + "/shop.svg",
	}
	open := newBadgeSite(t, shopBadges, nil)
	off := newBadgeSite(t, "features: { logs: true }\n", nil)
	missing := newBadgeSite(t, shopBadges, func(o *Options) { o.Actions = nil })
	for _, b := range []*badgeSite{open, off, missing} {
		b.put("acme/shop", 1, 1, "E2E Tests", "main", model.RefDefault, "PF")
		b.put("acme/secret", 1, 1, "E2E Tests", "main", model.RefDefault, "PF")
		b.put("acme/gone", 1, 1, "E2E Tests", "main", model.RefDefault, "PF")
	}
	want := open.get("/badge/acme/nothing.svg")
	if want.Code != http.StatusNotFound || !strings.Contains(want.Body.String(), `"detail":"not found"`) || want.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("the plain 404: %d %v %s", want.Code, want.Header(), want.Body.String())
	}
	check := func(b *badgeSite, target string) {
		t.Helper()
		rec := b.get(target)
		path := problemOf(t, rec)["instance"].(string)
		same := strings.Replace(rec.Body.String(), jsonText(t, path), `"/badge/acme/nothing.svg"`, 1)
		if rec.Code != http.StatusNotFound || same != want.Body.String() || !maps.EqualFunc(rec.Header(), want.Header(), slices.Equal[[]string]) {
			t.Errorf("GET %s: %d %v %s", target, rec.Code, rec.Header(), rec.Body.String())
		}
	}
	for _, target := range targets {
		check(open, target)
	}
	for _, b := range []*badgeSite{off, missing} {
		for _, target := range append(targets, "/badge/acme/shop.svg", "/badge/acme/shop.svg?branch=release") {
			check(b, target)
		}
	}
	for name, b := range map[string]*badgeSite{"some are open": open, "off": off, "no configuration": missing} {
		if n := b.reads() + b.hub.asked.Load(); n != 0 {
			t.Errorf("%s: %d reads for answers that say not found", name, n)
		}
	}
}

func jsonText(t *testing.T, s string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	httpx.WriteJSON(rec, http.StatusOK, s)
	return strings.TrimSpace(rec.Body.String())
}

func TestABadgeClosesWithItsRepository(t *testing.T) {
	t.Parallel()
	b := newBadgeSite(t, shopBadges, nil)
	b.put("acme/shop", 1, 1, "E2E Tests", "main", model.RefDefault, "PP")
	b.shows("/badge/acme/shop.svg", true, 0)
	b.srv.repos.Remove("acme/shop")
	if rec := b.get("/badge/acme/shop.svg"); rec.Code != http.StatusNotFound {
		t.Errorf("the repository is no longer followed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestABadgePathNeverReachesAnotherRoute(t *testing.T) {
	t.Parallel()
	b := newBadgeSite(t, shopBadges, func(o *Options) { o.AccessToken = "secret-once" })
	b.put("acme/shop", 1, 1, "E2E Tests", "main", model.RefDefault, "PF")
	if rec := b.get("/api/config"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("the access link does not guard this server: %d", rec.Code)
	}
	b.shows("/badge/acme/shop.svg", false, 1)
	for _, target := range []string{
		"/badge/../api/config", "/badge/%2E%2E/api/config", "/badge/..%2Fapi%2Fconfig", "/badge/acme/../../api/config", "/badge//../api/config", "/badge/./../api/runs?repo=acme/shop",
		"/badge/acme/%2E%2E/%2E%2E/api/config", "/badge/..%5Capi/config", "//badge/../api/config", "/badge/;/../../api/config", "/badge", "/badge?access=nope", "/Badge/acme/shop.svg", "/badgeX/acme/shop.svg", "/badgeX", "/badge.svg",
	} {
		rec := b.get(target)
		if rec.Code == http.StatusOK {
			t.Errorf("GET %s: %s", target, rec.Body.String())
		}
		if to := rec.Header().Get("Location"); to != "" {
			if next := b.get(to); next.Code != http.StatusUnauthorized && next.Code != http.StatusNotFound {
				t.Errorf("GET %s leads to %s: %d", target, to, next.Code)
			}
		}
	}
}

func TestABadgeOnlyAnswersToNamesOfTheConfiguration(t *testing.T) {
	t.Parallel()
	b := newBadgeSite(t, shopBadges, nil)
	b.put("acme/shop", 1, 1, "E2E Tests", "main", model.RefDefault, "PP")
	b.put("acme/shop", 2, 1, "unannounced launch", "acquisition", model.RefOther, "FF")
	const shop = "/badge/acme/shop.svg"
	want := b.get(shop + "?branch=no-such-branch")
	for _, q := range []string{
		"branch=acquisition", "branch=main", "branch=Release", "branch=release%20", "branch=release%00", "branch=refs/heads/release", "branch=%25", "branch=*", "branch=relea",
		"workflow=unannounced+launch", "workflow=E2E", "workflow=E2E+Tests%20", "workflow=%25", "workflow=.*", "workflow=E2E%20Tests&branch=acquisition", "workflow=nope&branch=release",
		"branch=%3Cscript%3Ealert(1)%3C/script%3E", "branch=%22%20onload=%22x", "workflow=" + strings.Repeat("a", 20000), "branch='+OR+1=1--",
	} {
		rec := b.get(shop + "?" + q)
		if rec.Code != http.StatusOK || rec.Body.String() != want.Body.String() || !maps.EqualFunc(rec.Header(), want.Header(), slices.Equal[[]string]) {
			t.Errorf("GET %.80s: %d %v %.300s", q, rec.Code, rec.Header(), rec.Body.String())
		}
	}
	if want.Body.String() != string(badge.SVG(false, 0)) || b.reads()+b.hub.asked.Load() != 0 {
		t.Errorf("%s after %d reads", want.Body.String(), b.reads())
	}
	b.shows(shop+"?branch=feat/%3Cb%3E%26", false, 0)
	b.shows(shop+"?label=%3Cscript%3E&color=red&style=x&logo=data:&passed=9&branch=&workflow=", true, 0)
	b.shows(shop+"?branch=%zz", true, 0)
}

func TestABadgeSaysNothingElse(t *testing.T) {
	t.Parallel()
	b := newBadgeSite(t, shopBadges, nil)
	b.put("acme/shop", 4242, 1, "E2E Tests", "main", model.RefDefault, "PFF", model.SkipFailed)
	b.put("acme/shop", 4243, 1, "E2E Tests", "release", model.RefOther, "FPP")
	for _, target := range []string{"/badge/acme/shop.svg", "/badge/acme/shop.svg?branch=release", "/badge/acme/shop.svg?workflow=e2e%20tests", "/badge/acme/shop.svg?branch=feat/%3Cb%3E%26"} {
		rec := b.get(target)
		all := rec.Body.String()
		for name, values := range rec.Header() {
			all += "\n" + name + ": " + strings.Join(values, " ")
		}
		for _, secret := range []string{"hidden", "acme", "shop", "E2E Tests", "main", "release", "feat", "c0ffee", "424", "chromium", "playwright", "77", "2026"} {
			if strings.Contains(strings.ToLower(all), strings.ToLower(secret)) {
				t.Errorf("GET %s says %q: %s", target, secret, all)
			}
		}
	}
}

func TestTheHeadersOfABadge(t *testing.T) {
	t.Parallel()
	b := newBadgeSite(t, shopBadges, nil)
	b.put("acme/shop", 1, 1, "E2E Tests", "main", model.RefDefault, "PP")
	const shop = "/badge/acme/shop.svg"
	rec := b.get(shop)
	tag := rec.Header().Get("ETag")
	for name, want := range map[string]string{
		"Content-Type": "image/svg+xml; charset=utf-8", "Cache-Control": "no-cache", "Content-Security-Policy": "default-src 'none'; sandbox",
		"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Cross-Origin-Resource-Policy": "cross-origin", "Set-Cookie": "", "Access-Control-Allow-Origin": "", "Last-Modified": "",
	} {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if len(tag) != 34 || tag[0] != '"' {
		t.Fatalf("ETag = %s", tag)
	}
	again := do(b.h, http.MethodGet, shop, func(r *http.Request) { r.Header.Set("If-None-Match", tag) })
	if again.Code != http.StatusNotModified || again.Body.Len() != 0 || again.Header().Get("ETag") != tag || again.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("the same picture: %d %v", again.Code, again.Header())
	}
	b.put("acme/shop", 2, 1, "E2E Tests", "main", model.RefDefault, "PF")
	b.wait(2 * time.Minute)
	if changed := do(b.h, http.MethodGet, shop, func(r *http.Request) { r.Header.Set("If-None-Match", tag) }); changed.Code != http.StatusOK || changed.Header().Get("ETag") == tag {
		t.Errorf("another picture: %d %v", changed.Code, changed.Header())
	}
	if head := do(b.h, http.MethodHead, shop, nil); head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("ETag") == "" {
		t.Errorf("HEAD: %d, %d bytes", head.Code, head.Body.Len())
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions, http.MethodTrace, "PROPFIND"} {
		for _, target := range []string{shop, "/badge/acme/secret.svg"} {
			rec := do(b.h, method, target, func(r *http.Request) { r.Header.Set("X-Requested-With", "mitoshi") })
			if rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusForbidden {
				t.Errorf("%s %s: %d %s", method, target, rec.Code, rec.Body.String())
			}
		}
	}
}

func TestManyRequestsForABadgeCostOneRead(t *testing.T) {
	t.Parallel()
	b := newBadgeSite(t, shopBadges, nil)
	b.put("acme/shop", 1, 1, "E2E Tests", "main", model.RefDefault, "PF")
	ask := func() {
		var wg sync.WaitGroup
		for i := range 200 {
			wg.Go(func() {
				name := []string{"/badge/acme/shop.svg?workflow=E2E+Tests", "/badge/ACME/Shop.svg?workflow=e2e+tests&x=%d", "/badge/acme/SHOP.svg?x=%d&workflow=E2e+TESTS&branch="}[i%3]
				if rec := b.get(strings.Replace(name, "%d", strconv.Itoa(i), 1)); rec.Body.String() != string(badge.SVG(false, 1)) {
					t.Errorf("GET %s: %d %s", name, rec.Code, rec.Body.String())
				}
			})
		}
		wg.Wait()
	}
	ask()
	if lists, reports := b.st.lists.Load(), b.st.reports.Load(); lists != 1 || reports != 1 {
		t.Errorf("200 requests: %d lists and %d reports read", lists, reports)
	}
	b.wait(2 * time.Minute)
	ask()
	if lists, reports := b.st.lists.Load(), b.st.reports.Load(); lists != 2 || reports != 1 {
		t.Errorf("200 requests two minutes later: %d lists and %d reports read", lists, reports)
	}
}

func TestABadgeStartsNoReadOfARepositoryThatIsNotLoaded(t *testing.T) {
	t.Parallel()
	b := newBadgeSite(t, shopBadges, nil)
	b.put("acme/shop", 1, 1, "E2E Tests", "main", model.RefDefault, "PP")
	b.hub.held = 0
	b.shows("/badge/acme/shop.svg", true, 0)
	if n := b.hub.asked.Load(); n != 0 {
		t.Errorf("the list of runs was asked for %d times", n)
	}
}

func TestABadgeOutlivesAStoreThatFails(t *testing.T) {
	t.Parallel()
	b := newBadgeSite(t, shopBadges, nil)
	b.put("acme/shop", 1, 1, "E2E Tests", "main", model.RefDefault, "PP")
	b.st.err = errors.New("dial tcp 10.1.2.3:5432: password authentication failed")
	b.shows("/badge/acme/shop.svg", false, 0)
	b.st.err = nil
	b.wait(2 * time.Minute)
	b.shows("/badge/acme/shop.svg", true, 0)
	if !strings.Contains(b.log.String(), "badge without a result") {
		t.Errorf("the log says nothing: %s", b.log.String())
	}
}

func TestARequestThatIsAbandonedLeavesNoUnknownBehind(t *testing.T) {
	t.Parallel()
	b := newBadgeSite(t, shopBadges, nil)
	b.put("acme/shop", 1, 1, "E2E Tests", "main", model.RefDefault, "PP")
	ctx, leave := context.WithCancel(context.Background())
	b.st.before = leave
	do(b.h, http.MethodGet, "/badge/acme/shop.svg", func(r *http.Request) { *r = *r.WithContext(ctx) })
	b.st.before = nil
	b.shows("/badge/acme/shop.svg", true, 0)
	if n := b.st.lists.Load(); n != 1 {
		t.Errorf("%d reads", n)
	}
}

func TestABadgeNeedsNoLoginAndOpensNothingElse(t *testing.T) {
	t.Parallel()
	conf := badgeConfig(t, "badges:\n  - { repo: o/web }\n")
	f := newSSOFixtureTweaked(t, ssoPolicy, func(_ *auth.Auth, o *Options) { o.Actions = conf })
	results := model.E2ERun{Framework: model.E2EPlaywright, Tests: []model.E2ETest{{ID: strings.Repeat("a", 32), Outcome: model.E2EFailed}}}
	for _, repo := range []string{"o/web", "o/secret"} {
		rec := model.E2ERecord{Ref: model.RunRef{Provider: "github", Repo: repo, ID: 1, Attempt: 1}, RefClass: model.RefDefault, At: f.now, Runs: []model.E2ERunRecord{{Run: results}}}
		if err := f.store.(model.E2EStore).PutE2E(context.Background(), rec); err != nil {
			t.Fatal(err)
		}
	}
	for name, cookie := range map[string]*http.Cookie{"nobody": nil, "a made up session": {Name: auth.SessionCookie, Value: "made-up"}} {
		rec := f.get("/badge/o/web.svg", cookie)
		if rec.Code != http.StatusOK || rec.Body.String() != string(badge.SVG(false, 1)) || rec.Header().Get("Set-Cookie") != "" {
			t.Errorf("%s: %d %v %s", name, rec.Code, rec.Header(), rec.Body.String())
		}
		for _, repo := range []string{"o/secret", "o/infra-core", "o/nothing"} {
			if rec := f.get("/badge/"+repo+".svg", cookie); rec.Code != http.StatusNotFound {
				t.Errorf("%s: the badge of %s: %d", name, repo, rec.Code)
			}
		}
		for _, target := range []string{"/api/runs?repo=o/web", "/api/e2e?repo=o/web", "/api/run/e2e?repo=o/web&id=1", "/api/e2e/tests?repo=o/web"} {
			if rec := f.get(target, cookie); rec.Code != http.StatusUnauthorized {
				t.Errorf("%s: GET %s: %d", name, target, rec.Code)
			}
		}
	}
	bearer := func(r *http.Request) { r.Header.Set("Authorization", "Bearer nonsense") }
	if rec := do(f.h, http.MethodGet, "/badge/o/web.svg", bearer); rec.Code != http.StatusOK {
		t.Errorf("with another tool's token: %d", rec.Code)
	}
}

func TestTheConfigurationAnswerNamesOnlyTheBadgesOfReadableRepositories(t *testing.T) {
	t.Parallel()
	open := func(rec *httptest.ResponseRecorder) (out []config.Badge) {
		t.Helper()
		var doc struct{ Badges []config.Badge }
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return doc.Badges
	}
	conf := badgeConfig(t, "badges:\n  - { repo: o/web, branches: [release] }\n  - { repo: o/secret, workflows: [launch] }\n  - { repo: x/elsewhere }\n")
	f := newSSOFixtureTweaked(t, ssoPolicy, func(_ *auth.Auth, o *Options) { o.Actions, o.Repos = conf, []string{"o/web", "o/secret"} })
	if body := f.get("/api/config", nil).Body.String(); strings.Contains(body, "badges") || strings.Contains(body, "launch") {
		t.Errorf("without a session: %s", body)
	}
	f.allow("alice", "o/web")
	rec := f.get("/api/config", f.signIn(t, "alice", []string{"platform"}, "alice"))
	if got := open(rec); len(got) != 1 || got[0].Repo != "o/web" || !slices.Equal(got[0].Branches, []string{"release"}) || got[0].Workflows == nil || strings.Contains(rec.Body.String(), "launch") {
		t.Errorf("a person who reads o/web: %s", rec.Body.String())
	}
	if got := open(newBadgeSite(t, shopBadges, nil).get("/api/config")); len(got) != 1 || got[0].Repo != "acme/shop" {
		t.Errorf("a local server that follows one of two: %+v", got)
	}
	if body := newBadgeSite(t, "features: { logs: true }\n", nil).get("/api/config").Body.String(); strings.Contains(body, "badges") {
		t.Errorf("without a badge: %s", body)
	}
}
