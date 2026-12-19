package tokens

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newService(t *testing.T, cfg Config) (*Service, *clock, model.TokenStore) {
	t.Helper()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	ts := st.(model.TokenStore)
	clk := &clock{t: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
	cfg.Store, cfg.Now = ts, clk.now
	return New(cfg), clk, ts
}

func userToken(t *testing.T, s *Service, scopes ...string) Issued {
	t.Helper()
	in, err := s.Create(context.Background(), CreateInput{Name: "laptop", OwnerKind: model.OwnerUser, Owner: "alice", CreatedBy: "alice", Scopes: scopes})
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func denial(t *testing.T, err error) string {
	t.Helper()
	var d *auth.TokenDenied
	if !errors.As(err, &d) {
		t.Fatalf("error = %v, want a token denial", err)
	}
	return d.Reason
}

func TestSecretIsPrefixedRandomAndOnlyItsHashIsStored(t *testing.T) {
	t.Parallel()
	s, _, ts := newService(t, Config{})
	a, b := NewSecret(), NewSecret()
	if a == b || !strings.HasPrefix(a, model.TokenPrefix) || len(a) < len(model.TokenPrefix)+43 {
		t.Fatalf("secrets %q %q", a, b)
	}
	issued := userToken(t, s, "read")
	if issued.Token.Hash != state.HashID(issued.Secret) || issued.Token.Hash == issued.Secret {
		t.Fatalf("hash = %q", issued.Token.Hash)
	}
	all, _ := ts.ListTokens(context.Background(), model.TokenOwner{})
	raw, _ := json.Marshal(all)
	if strings.Contains(string(raw), issued.Secret) {
		t.Fatal("the stored record holds the secret")
	}
	if issued.Token.Hint != issued.Secret[len(issued.Secret)-4:] {
		t.Fatalf("hint = %q", issued.Token.Hint)
	}
}

func TestLifetimeDefaultsAndBounds(t *testing.T) {
	t.Parallel()
	s, clk, _ := newService(t, Config{})
	got := userToken(t, s, "read").Token
	if want := clk.now().Add(90 * 24 * time.Hour); !got.ExpiresAt.Equal(want) {
		t.Fatalf("default expiry = %v, want %v", got.ExpiresAt, want)
	}
	ctx := context.Background()
	for name, ttl := range map[string]time.Duration{"too short": time.Minute, "too long": 366 * 24 * time.Hour} {
		_, err := s.Create(ctx, CreateInput{Name: "x", OwnerKind: model.OwnerUser, Owner: "alice", CreatedBy: "alice", Scopes: []string{"read"}, TTL: ttl})
		var bad *InvalidError
		if !errors.As(err, &bad) {
			t.Errorf("%s: %v", name, err)
		}
	}
	short, _, _ := newService(t, Config{DefaultTTL: 400 * 24 * time.Hour, MaxTTL: 30 * 24 * time.Hour})
	if def, maxTTL := short.Limits(); def != maxTTL || maxTTL != 30*24*time.Hour {
		t.Fatalf("limits = %v %v", def, maxTTL)
	}
}

func TestAuthenticateDeniesWithAStableReason(t *testing.T) {
	t.Parallel()
	s, clk, _ := newService(t, Config{})
	ctx := context.Background()
	issued := userToken(t, s, "read")
	id, err := s.Authenticate(ctx, issued.Secret)
	if err != nil || id.Owner != "alice" || id.ID != issued.Token.ID || id.Secret != issued.Secret {
		t.Fatalf("authenticate = %+v %v", id, err)
	}
	if r := denial(t, errOf(s.Authenticate(ctx, "bearer-from-elsewhere"))); r != ReasonMalformed {
		t.Errorf("malformed: %s", r)
	}
	if r := denial(t, errOf(s.Authenticate(ctx, NewSecret()))); r != ReasonUnknown {
		t.Errorf("unknown: %s", r)
	}
	clk.advance(91 * 24 * time.Hour)
	if r := denial(t, errOf(s.Authenticate(ctx, issued.Secret))); r != ReasonExpired {
		t.Errorf("expired: %s", r)
	}
	fresh := userToken(t, s, "read")
	if _, err := s.Revoke(ctx, fresh.Token.ID, model.TokenOwner{}); err != nil {
		t.Fatal(err)
	}
	if r := denial(t, errOf(s.Authenticate(ctx, fresh.Secret))); r != ReasonRevoked {
		t.Errorf("revoked: %s", r)
	}
}

func errOf(_ auth.TokenIdentity, err error) error { return err }

func TestLastUsedIsWrittenAtMostOncePerMinute(t *testing.T) {
	t.Parallel()
	s, clk, ts := newService(t, Config{})
	ctx := context.Background()
	issued := userToken(t, s, "read")
	use := func() *time.Time {
		if _, err := s.Authenticate(ctx, issued.Secret); err != nil {
			t.Fatal(err)
		}
		got, _, _ := ts.GetToken(ctx, issued.Token.ID)
		return got.LastUsedAt
	}
	first := use()
	if first == nil || !first.Equal(clk.now()) {
		t.Fatalf("first use = %v", first)
	}
	clk.advance(30 * time.Second)
	if second := use(); !second.Equal(*first) {
		t.Fatalf("a use inside the minute moved last_used to %v", second)
	}
	clk.advance(31 * time.Second)
	if third := use(); !third.Equal(clk.now()) {
		t.Fatalf("a use after the minute left last_used at %v", third)
	}
}

func TestServiceAccountTokensCarryTheRoleBinding(t *testing.T) {
	t.Parallel()
	s, _, _ := newService(t, Config{})
	ctx := context.Background()
	if _, err := s.Create(ctx, CreateInput{Name: "x", OwnerKind: model.OwnerService, Owner: "ghost", CreatedBy: "admin", Scopes: []string{"read"}}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("token for a missing account: %v", err)
	}
	sa, created, err := s.PutServiceAccount(ctx, AccountInput{Name: "CI-Bot", Role: "viewer", Repos: []string{"Acme/*"}, CreatedBy: "admin"})
	if err != nil || !created || sa.Name != "ci-bot" || sa.Repos[0] != "acme/*" {
		t.Fatalf("account = %+v %v %v", sa, created, err)
	}
	issued, err := s.Create(ctx, CreateInput{Name: "n", OwnerKind: model.OwnerService, Owner: "ci-bot", CreatedBy: "admin", Scopes: []string{"read"}})
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.Authenticate(ctx, issued.Secret)
	if err != nil || len(id.Grants) != 1 || id.Grants[0].Role != "viewer" || id.Grants[0].Repos[0] != "acme/*" {
		t.Fatalf("identity = %+v %v", id, err)
	}
	if _, _, err := s.PutServiceAccount(ctx, AccountInput{Name: "ci-bot", Role: "viewer", CreatedBy: "admin"}); err != nil {
		t.Fatal(err)
	}
	id, _ = s.Authenticate(ctx, issued.Secret)
	if len(id.Grants[0].Repos) != 0 {
		t.Fatalf("a role change did not reach the live token: %+v", id.Grants)
	}
	if err := s.DeleteServiceAccount(ctx, "ci-bot"); err != nil {
		t.Fatal(err)
	}
	if r := denial(t, errOf(s.Authenticate(ctx, issued.Secret))); r != ReasonRevoked {
		t.Errorf("after delete: %s", r)
	}
	if err := s.DeleteServiceAccount(ctx, "ci-bot"); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
}

func TestNormalizeScopesAndRepos(t *testing.T) {
	t.Parallel()
	got, err := NormalizeScopes([]string{" Read ", "admin", "read"})
	if err != nil || len(got) != 2 || got[0] != "admin" || got[1] != "read" {
		t.Fatalf("scopes = %v %v", got, err)
	}
	for _, bad := range [][]string{nil, {}, {"write"}, {""}} {
		if _, err := NormalizeScopes(bad); err == nil {
			t.Errorf("scopes %v accepted", bad)
		}
	}
	repos, err := NormalizeRepos([]string{"Acme/Web", "acme/*", "acme/web"})
	if err != nil || len(repos) != 2 || repos[0] != "acme/*" || repos[1] != "acme/web" {
		t.Fatalf("repos = %v %v", repos, err)
	}
	for _, bad := range []string{"acme", "/web", "acme/", "a/b/c", "acme/[", strings.Repeat("a", 101) + "/x"} {
		if _, err := NormalizeRepos([]string{bad}); err == nil {
			t.Errorf("repo limit %q accepted", bad)
		}
	}
}

func TestBindRunsBeforeTheStoreAndIsUndoneOnFailure(t *testing.T) {
	t.Parallel()
	s, _, ts := newService(t, Config{})
	ctx := context.Background()
	var bound, undone bool
	for i := 0; i < model.MaxTokensPerOwner; i++ {
		userToken(t, s, "read")
	}
	_, err := s.Create(ctx, CreateInput{
		Name: "over", OwnerKind: model.OwnerUser, Owner: "alice", CreatedBy: "alice", Scopes: []string{"read"},
		Bind: func(context.Context, string, time.Time) (func(), error) {
			bound = true
			return func() { undone = true }, nil
		},
	})
	if err == nil || !bound || !undone {
		t.Fatalf("err=%v bound=%v undone=%v", err, bound, undone)
	}
	all, _ := ts.ListTokens(ctx, model.TokenOwner{Kind: model.OwnerUser, Name: "alice"})
	if len(all) != model.MaxTokensPerOwner {
		t.Fatalf("tokens = %d", len(all))
	}
}
