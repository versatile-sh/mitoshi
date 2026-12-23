package server

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/answers"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

func sends(c *http.Cookie, how string) func(*http.Request) {
	return func(r *http.Request) {
		if c != nil {
			r.AddCookie(c)
		}
		if how != "" {
			r.Header.Set(answers.Header, how)
		}
	}
}

func TestAReadAheadLeavesADueSessionToTheClick(t *testing.T) {
	t.Parallel()
	const path = "/api/runs?repo=o/web"
	f := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubTeam: "acme/platform", Role: "viewer"}}, "o/web")
	f.setMember(auth.Membership{Teams: []string{"acme/platform"}}, nil)
	f.readable["tok-alice|o/web"] = true
	c := login(t, f.authFixture, f.h)
	if got := f.get(path, c); got != http.StatusOK {
		t.Fatalf("a member: %d", got)
	}
	f.setMember(auth.Membership{}, nil)
	f.now = f.now.Add(6 * time.Minute)
	audited := len(f.st.auditActions())
	for range 2 {
		if rec := do(f.h, http.MethodGet, path, sends(c, answers.Ahead)); !refused(rec.Code, rec.Header(), rec.Body.String()) {
			t.Errorf("a membership that has to be asked for: %d %s", rec.Code, rec.Body)
		}
	}
	if got := f.st.auditActions()[audited:]; len(got) != 0 {
		t.Errorf("reading ahead wrote %q in the audit log", got)
	}
	if got := f.get(path, c); got != http.StatusUnauthorized || !slices.Contains(f.st.auditActions(), "session.revoked") {
		t.Errorf("the click after it: %d, audit log %q", got, f.st.auditActions())
	}
}

func TestAReadAheadAsksForNoPermission(t *testing.T) {
	t.Parallel()
	f, st := newAuthFixture(t), &fakeStore{}
	h := newTestServer(t, newFakeHub(), st, Options{Mode: core.ModeServer, Auth: f.auth, Repos: []string{"o/r"}, SecureCookies: true}).Handler()
	c := login(t, f, h)
	f.readable["tok-alice|o/r"] = true
	audited := len(st.auditActions())
	read := func(how string, code, asked int, when string) {
		t.Helper()
		rec := do(h, http.MethodGet, "/api/runs?repo=o/r", sends(c, how))
		f.mu.Lock()
		defer f.mu.Unlock()
		if got := f.calls["tok-alice/repos/o/r"]; rec.Code != code || got != asked {
			t.Errorf("%s: %d, GitHub asked %d times, want %d and %d", when, rec.Code, got, code, asked)
		}
	}
	read(answers.Ahead, http.StatusNoContent, 0, "before anybody opened it")
	read("", http.StatusOK, 1, "the click")
	read(answers.Ahead, http.StatusOK, 1, "while the permission is known")
	f.now = f.now.Add(auth.ReadCacheTTL + time.Second)
	f.readable["tok-alice|o/r"] = false
	read(answers.Ahead, http.StatusNoContent, 1, "once it has to be asked for again")
	if got := st.auditActions()[audited:]; len(got) != 0 {
		t.Errorf("reading ahead wrote %q in the audit log", got)
	}
	read("", http.StatusNotFound, 2, "the click of a person who lost it")
}

func TestWhatAPersonMayDoIsNotRememberedFromAReadAhead(t *testing.T) {
	t.Parallel()
	gh, now := newFakeGitHub(t), time.Unix(1700000000, 0)
	client := func(context.Context) (*github.Client, error) { return gh.userClient("tok-secret"), nil }
	h := New(Deps{Hub: newFakeHub(), Store: &fakeStore{}, UI: testUI, HookClient: client, Now: func() time.Time { return now }},
		Options{Mode: core.ModeLocal, Repos: []string{"o/r"}, LocalUser: "dev", GitHubWrite: true}).Handler()
	read := func(how string, asked int, when string) {
		t.Helper()
		rec := do(h, http.MethodGet, "/api/github/actions?repo=o/r&methods=1", sends(nil, how))
		if held := asked > 0; refused(rec.Code, rec.Header(), rec.Body.String()) == held || held && !strings.Contains(rec.Body.String(), `"allowed":true`) {
			t.Errorf("%s: %d %s", when, rec.Code, rec.Body)
		}
		if got := gh.reads("/repos/o/r"); got != asked {
			t.Errorf("%s: GitHub asked %d times, want %d", when, got, asked)
		}
	}
	read(answers.Ahead, 0, "before anybody opened it")
	read("", 1, "the click")
	read(answers.Ahead, 1, "while it is known")
	now = now.Add(time.Hour)
	if rec := do(h, http.MethodGet, "/api/github/actions?repo=o/r&methods=1", sends(nil, answers.Ahead)); !refused(rec.Code, rec.Header(), rec.Body.String()) || gh.reads("/repos/o/r") != 1 {
		t.Errorf("an hour later: %d %s, GitHub asked %d times", rec.Code, rec.Body, gh.reads("/repos/o/r"))
	}
	read("", 2, "the click an hour later")
}
