package server

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

type teamReplica struct {
	act *actions
	h   http.Handler
}

func startReplica(t *testing.T, f *ssoFixture, file string, stored settings.Store, note state.Notifier) *teamReplica {
	t.Helper()
	act, err := loadActions(t.Context(), file, ".", extensionsPlace{team: true, store: stored}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(act.close)
	fromFile := act.cfg
	versions, err := act.useStored(t.Context(), stored)
	if err != nil {
		t.Fatal(err)
	}
	srv := New(Deps{
		Hub: f.hub, UI: testUI, Store: f.store, Now: func() time.Time { return f.now },
		Settings: &settingsapi.Hooks{
			Env: os.Getenv, Config: act.current(), File: fromFile, Base: fromFile, Versions: versions, Reconfigure: act.reconfigure, Store: stored, Notify: note, Extensions: act.extensionHooks(note),
			Alerting: settingsapi.Alerting{Sinks: act.n, Variables: func() []string { return settingsapi.SinkVariables(os.Environ()) }},
		},
	}, Options{
		Mode: core.ModeServer, Auth: f.auth, Authz: &guard.PolicyAuthorizer{Auth: f.auth, Policy: f.policy}, Policy: f.policy,
		Repos: []string{"o/*"}, SecureCookies: true, SCIMToken: secrets.Fixed(ssoScimToken), Current: act.current, Extensions: act.ext.host.Current,
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{}, 3)
	go func() { srv.settings.Watch(ctx, func(err error) { t.Error(err) }); done <- struct{}{} }()
	go func() { srv.followConfig(ctx, act, nil); done <- struct{}{} }()
	go func() {
		act.followSwitches(ctx, note, func(err error) { t.Error(err) })
		done <- struct{}{}
	}()
	t.Cleanup(func() { cancel(); <-done; <-done; <-done })
	return &teamReplica{act: act, h: srv.Handler()}
}

func (r *teamReplica) state(name string) string {
	for _, e := range r.act.ext.host.View().List {
		if e.Name == name {
			return e.State
		}
	}
	return ""
}

func writeExtension(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	next := filepath.Join(t.TempDir(), "next")
	for name, text := range files {
		path := filepath.Join(next, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, dir); err != nil {
		t.Fatal(err)
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("not reached: %s", what)
}

func TestATeamAllowsProgramsAndAuditsEveryChange(t *testing.T) {
	t.Parallel()
	f := newSSOFixtureWith(t, ssoSystemPolicy)
	file := filepath.Join(t.TempDir(), "actions.yaml")
	put := func(text string) {
		if err := os.WriteFile(file+".new", []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(file+".new", file); err != nil {
			t.Fatal(err)
		}
	}
	put("# nothing yet\n")
	stored, note := settings.NewMemory(time.Now), state.NewLocalNotifier()
	one, two := startReplica(t, f, file, stored, note), startReplica(t, f, file, stored, note)
	folder := filepath.Join(filepath.Dir(file), "extensions")
	writeExtension(t, filepath.Join(folder, "prog"), map[string]string{
		"extension.yaml": manifest("prog", "1.0.0", "detectors:\n  - id: one\n    exec: ./find.sh\n"), "find.sh": "#!/bin/sh\ncat >/dev/null\n",
	})
	both := func(want string) func() bool {
		return func() bool { return one.state("prog") == want && two.state("prog") == want }
	}
	eventually(t, "programs are refused before the operator allows them", both("refused"))
	put("extensions: { programs: true }\n")
	eventually(t, "the operator allowed them", both("ok"))
	digest := one.act.ext.host.View().List[0].Digest

	f.h = one.h
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	send := func(c *http.Cookie, method, path, body, origin string) int {
		return do(one.h, method, path, func(r *http.Request) {
			r.Body = io.NopCloser(strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", origin)
			if c != nil {
				r.AddCookie(c)
			}
		}).Code
	}
	for _, c := range []struct {
		who    string
		cookie *http.Cookie
		origin string
		want   int
	}{{"nobody", nil, ssoPublicURL, http.StatusUnauthorized}, {"a contractor", carol, ssoPublicURL, http.StatusNotFound}, {"another site", alice, "https://evil.example", http.StatusForbidden}} {
		for _, ask := range [][2]string{{http.MethodPatch, "/api/extensions/prog"}, {http.MethodPost, "/api/extensions/reload"}} {
			if got := send(c.cookie, ask[0], ask[1], `{"enabled":false}`, c.origin); got != c.want {
				t.Errorf("%s: %s %s = %d, want %d", c.who, ask[0], ask[1], got, c.want)
			}
		}
	}
	if got := f.get("/api/extensions", carol).Code; got != http.StatusNotFound {
		t.Errorf("a contractor sees the extensions: %d", got)
	}
	if one.state("prog") != "ok" {
		t.Fatal("somebody without the right switched it off")
	}
	if got := send(alice, http.MethodPatch, "/api/extensions/prog", `{"enabled":false}`, ssoPublicURL); got != http.StatusOK {
		t.Fatalf("switch = %d", got)
	}
	eventually(t, "the other replica hears of the switch", both("off"))
	if got := send(alice, http.MethodPatch, "/api/extensions/prog", `{"enabled":true}`, ssoPublicURL); got != http.StatusOK {
		t.Fatalf("switch = %d", got)
	}
	eventually(t, "it works again", both("ok"))
	if err := os.RemoveAll(filepath.Join(folder, "prog")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "it is gone", both(""))

	var rows []model.AuditEntry
	eventually(t, "every change is in the audit log", func() bool {
		rows = f.auditRows(t, rbac.SystemTenant)
		return slices.ContainsFunc(rows, func(e model.AuditEntry) bool { return e.Action == "extension.remove" })
	})
	for _, want := range []struct{ actor, action string }{
		{"system", "extension.refuse"}, {"system", "extension.load"}, {"alice/alice", "extension.switch"}, {"system", "extension.off"}, {"system", "extension.remove"},
	} {
		if !slices.ContainsFunc(rows, func(e model.AuditEntry) bool {
			return e.Actor == want.actor && e.Action == want.action && e.Target == "prog" && strings.Contains(e.Detail, digest)
		}) {
			t.Errorf("no row of %s for %s with the digest %s in %v", want.action, want.actor, digest, rows)
		}
	}
}
