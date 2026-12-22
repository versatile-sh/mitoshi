package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

func replicaOf(t *testing.T, f *authFixture, shared *state.Stores) http.Handler {
	t.Helper()
	src := f.auth
	other := &auth.Auth{
		Keys: src.Keys, ClientID: src.ClientID, ClientSecret: src.ClientSecret, PublicURL: src.PublicURL,
		WebBase: src.WebBase, Scope: src.Scope, HTTP: src.HTTP, Now: src.Now, NewClient: src.NewClient,
		Secure: src.Secure, IDP: src.IDP, IDPs: src.IDPs, Providers: src.Providers, Device: src.Device,
		Membership: src.Membership, RefreshEvery: src.RefreshEvery, StaticLinks: src.StaticLinks,
		SessionTTL: src.SessionTTL, IdleTimeout: src.IdleTimeout, Log: src.Log, State: shared,
	}
	s := newTestServer(t, newFakeHub(), &fakeStore{}, Options{Mode: core.ModeServer, Auth: other, Repos: []string{"o/r"}, SecureCookies: true})
	return s.Handler()
}

func assertRevokeAcrossReplicas(t *testing.T, shared *state.Stores) {
	t.Helper()
	f := newAuthFixture(t)
	f.auth.State = shared
	a := f.server(t, newFakeHub(), "o/r").Handler()
	b := replicaOf(t, f, shared)
	f.readable["tok-alice|o/r"] = true
	c := login(t, f, a)
	status := func(h http.Handler) int {
		return do(h, http.MethodGet, "/api/runs?repo=o/r", func(r *http.Request) { r.AddCookie(c) }).Code
	}
	if status(a) != http.StatusOK || status(b) != http.StatusOK {
		t.Fatal("a session made on one replica must work on the other")
	}
	out := do(a, http.MethodPost, "/auth/logout", func(r *http.Request) {
		r.AddCookie(c)
		r.Header.Set("Origin", "https://va.example.com")
	})
	if out.Code != http.StatusOK {
		t.Fatalf("logout: %d", out.Code)
	}
	if got := status(b); got != http.StatusUnauthorized {
		t.Fatalf("revoked session on the other replica: %d", got)
	}
}

func TestRevokeIsImmediateAcrossReplicasMemory(t *testing.T) {
	t.Parallel()
	assertRevokeAcrossReplicas(t, state.NewMemory())
}

func TestRevokeIsImmediateAcrossReplicasPostgres(t *testing.T) {
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	assertRevokeAcrossReplicas(t, postgresStatesForTest(t, dsn))
}

func TestBindingEditConflictIsRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := settings.WithValidation(settings.NewMemory(time.Now), map[string]func(string, []byte) error{settings.KeyBindings: rbac.ValidateBindingsDocument})
	first := []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer"}}
	a, err := rbac.NewBindingStoreOn(ctx, first, st)
	if err != nil {
		t.Fatal(err)
	}
	b, err := rbac.NewBindingStoreOn(ctx, first, st)
	if err != nil {
		t.Fatal(err)
	}
	if a.Version() != 1 || b.Version() != 1 {
		t.Fatalf("seed versions = %d %d", a.Version(), b.Version())
	}
	next := []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "admin"}}
	if _, err := a.Edit(ctx, next, 1, "alice", nil); err != nil {
		t.Fatal(err)
	}
	other := []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "maintainer"}}
	if _, err := b.Edit(ctx, other, 1, "bob", nil); !errors.Is(err, settings.ErrConflict) {
		t.Fatalf("stale edit = %v", err)
	}
	if b.List()[0].Role != "admin" || b.Version() != 2 {
		t.Fatalf("the loser must adopt the winner: %v v%d", b.List(), b.Version())
	}
	before := b.Gen()
	if err := a.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Edit(ctx, other, 2, "alice", nil); err != nil {
		t.Fatal(err)
	}
	if err := b.Reload(ctx); err != nil || b.Gen() == before || b.List()[0].Role != "maintainer" {
		t.Fatalf("reload = %v gen %d list %v", err, b.Gen(), b.List())
	}
}

func TestBindingGenerationNamesTheStoredVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := settings.NewMemory(time.Now)
	binding := func(role string) []rbac.Binding {
		return []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: role}}
	}
	first, err := rbac.NewBindingStoreOn(ctx, binding("admin"), st)
	if err != nil {
		t.Fatal(err)
	}
	stale := first.Gen()
	if _, err := first.Edit(ctx, binding("viewer"), 1, "alice", nil); err != nil {
		t.Fatal(err)
	}
	restarted, err := rbac.NewBindingStoreOn(ctx, binding("admin"), st)
	if err != nil {
		t.Fatal(err)
	}
	if restarted.Gen() != first.Gen() {
		t.Fatal("replicas with the same bindings must agree, or every request resolves the grants again")
	}
	if restarted.Gen() == stale {
		t.Fatal("a replica that restarts after an edit must not accept grants that were resolved before it")
	}
}

func TestBindingEditAuditFailureAbandonsTheEdit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := settings.NewMemory(time.Now)
	s, err := rbac.NewBindingStoreOn(ctx, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer"}}, st)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Edit(ctx, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "admin"}}, 1, "alice", func(_, _ settings.Record) error { return guard.ErrAuditFailed })
	if !errors.Is(err, guard.ErrAuditFailed) || s.List()[0].Role != "viewer" || s.Version() != 1 {
		t.Fatalf("err=%v list=%v v%d", err, s.List(), s.Version())
	}
}
