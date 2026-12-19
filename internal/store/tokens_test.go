package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func tokensOf(t *testing.T, s model.Store) model.TokenStore {
	t.Helper()
	ts, ok := s.(model.TokenStore)
	if !ok {
		t.Fatalf("%T keeps no tokens", s)
	}
	return ts
}

func tokenFor(owner, id string) model.APIToken {
	return model.APIToken{
		ID: id, Name: "ci " + id, OwnerKind: model.OwnerUser, Owner: owner, Scopes: []string{model.ScopeRead},
		Hash: strings.Repeat("a", 64-len(id)) + id, Hint: "wxyz", CreatedBy: owner,
		CreatedAt: base, ExpiresAt: base.Add(24 * time.Hour),
	}
}

func TestTokensRoundTripRevokeAndTouch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			ts := tokensOf(t, b.open(t))
			owner := freshOwner()
			tok := tokenFor(owner, "t"+freshOwner())
			tok.Repos = []string{"acme/*"}
			if err := ts.PutToken(ctx, tok); err != nil {
				t.Fatalf("put: %v", err)
			}
			got, ok, err := ts.TokenByHash(ctx, tok.Hash)
			if err != nil || !ok || got.ID != tok.ID || got.Owner != owner || len(got.Repos) != 1 || got.Repos[0] != "acme/*" || got.LastUsedAt != nil {
				t.Fatalf("by hash = %+v %v %v", got, ok, err)
			}
			if _, ok, _ := ts.TokenByHash(ctx, strings.Repeat("b", 64)); ok {
				t.Fatal("unknown hash found")
			}
			mine, err := ts.ListTokens(ctx, model.TokenOwner{Kind: model.OwnerUser, Name: owner})
			if err != nil || len(mine) != 1 || mine[0].ID != tok.ID {
				t.Fatalf("list = %+v %v", mine, err)
			}
			if other, _ := ts.ListTokens(ctx, model.TokenOwner{Kind: model.OwnerUser, Name: "nobody"}); len(other) != 0 {
				t.Fatalf("other owner sees %+v", other)
			}
			if touched, err := ts.TouchToken(ctx, tok.ID, base.Add(time.Minute), time.Minute); err != nil || !touched {
				t.Fatalf("first touch: %v %v", touched, err)
			}
			if touched, _ := ts.TouchToken(ctx, tok.ID, base.Add(time.Minute+30*time.Second), time.Minute); touched {
				t.Fatal("touch inside the minute was written")
			}
			if touched, _ := ts.TouchToken(ctx, tok.ID, base.Add(2*time.Minute), time.Minute); !touched {
				t.Fatal("touch after the minute was skipped")
			}
			at := base.Add(time.Hour)
			rev, found, err := ts.RevokeToken(ctx, tok.ID, at)
			if err != nil || !found || rev.RevokedAt == nil || !rev.RevokedAt.Equal(at) {
				t.Fatalf("revoke = %+v %v %v", rev, found, err)
			}
			again, _, _ := ts.RevokeToken(ctx, tok.ID, at.Add(time.Hour))
			if !again.RevokedAt.Equal(at) {
				t.Fatalf("second revoke moved the time to %v", again.RevokedAt)
			}
			if _, found, _ := ts.RevokeToken(ctx, "missing", at); found {
				t.Fatal("unknown id revoked")
			}
			cur, _, _ := ts.GetToken(ctx, tok.ID)
			if cur.Active(at.Add(time.Minute)) || cur.LastUsedAt == nil {
				t.Fatalf("after revoke = %+v", cur)
			}
		})
	}
}

func TestTokensRefuseInvalidAndOverLimit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			ts := tokensOf(t, b.open(t))
			owner := freshOwner()
			bad := tokenFor(owner, "x"+freshOwner())
			bad.Scopes = nil
			if err := ts.PutToken(ctx, bad); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("no scopes: %v", err)
			}
			bad = tokenFor(owner, "y"+freshOwner())
			bad.ExpiresAt = bad.CreatedAt
			if err := ts.PutToken(ctx, bad); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("no lifetime: %v", err)
			}
			for i := 0; i < model.MaxTokensPerOwner; i++ {
				if err := ts.PutToken(ctx, tokenFor(owner, "n"+freshOwner())); err != nil {
					t.Fatalf("token %d: %v", i, err)
				}
			}
			if err := ts.PutToken(ctx, tokenFor(owner, "z"+freshOwner())); !errors.Is(err, model.ErrTokenLimit) {
				t.Fatalf("over the limit: %v", err)
			}
			all, _ := ts.ListTokens(ctx, model.TokenOwner{Kind: model.OwnerUser, Name: owner})
			if _, _, err := ts.RevokeToken(ctx, all[0].ID, base); err != nil {
				t.Fatal(err)
			}
			if err := ts.PutToken(ctx, tokenFor(owner, "w"+freshOwner())); err != nil {
				t.Fatalf("revoked token still counts: %v", err)
			}
		})
	}
}

func TestServiceAccountsDeleteRevokesTheirTokens(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			ts := tokensOf(t, b.open(t))
			name := "sa-" + freshOwner()
			sa := model.ServiceAccount{Name: name, Role: "viewer", Repos: []string{"acme/*"}, CreatedBy: "alice", CreatedAt: base}
			if created, err := ts.PutServiceAccount(ctx, sa); err != nil || !created {
				t.Fatalf("create: %v %v", created, err)
			}
			sa.Role, sa.CreatedBy = "maintainer", "mallory"
			if created, err := ts.PutServiceAccount(ctx, sa); err != nil || created {
				t.Fatalf("update: %v %v", created, err)
			}
			got, ok, err := ts.GetServiceAccount(ctx, name)
			if err != nil || !ok || got.Role != "maintainer" || got.CreatedBy != "alice" || len(got.Repos) != 1 {
				t.Fatalf("get = %+v %v %v", got, ok, err)
			}
			tok := tokenFor(name, "s"+freshOwner())
			tok.OwnerKind = model.OwnerService
			must(t, ts.PutToken(ctx, tok))
			if removed, err := ts.DeleteServiceAccount(ctx, name, base.Add(time.Hour)); err != nil || !removed {
				t.Fatalf("delete: %v %v", removed, err)
			}
			if removed, _ := ts.DeleteServiceAccount(ctx, name, base); removed {
				t.Fatal("second delete reported a removal")
			}
			if _, ok, _ := ts.GetServiceAccount(ctx, name); ok {
				t.Fatal("deleted account still there")
			}
			cur, _, _ := ts.GetToken(ctx, tok.ID)
			if cur.RevokedAt == nil {
				t.Fatal("token of a deleted service account stays live")
			}
		})
	}
}

func TestFileStoreKeepsTokensAcrossReopen(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	first, err := Open("file:" + dir)
	if err != nil {
		t.Fatal(err)
	}
	tok := tokenFor("alice", "persist")
	must(t, tokensOf(t, first).PutToken(ctx, tok))
	_ = first.Close()
	second, err := Open("file:" + dir)
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := tokensOf(t, second).TokenByHash(ctx, tok.Hash)
	if err != nil || !ok || got.ID != "persist" {
		t.Fatalf("reopened = %+v %v %v", got, ok, err)
	}
}

func TestRevokeTokensOfEndsOnlyTheOwnersActiveTokens(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			ts := tokensOf(t, b.open(t))
			owner, other := freshOwner(), freshOwner()
			a, c, kept := tokenFor(owner, "a"+freshOwner()), tokenFor(owner, "c"+freshOwner()), tokenFor(other, "k"+freshOwner())
			for _, tok := range []model.APIToken{a, c, kept} {
				if err := ts.PutToken(ctx, tok); err != nil {
					t.Fatalf("put: %v", err)
				}
			}
			first := base.Add(time.Hour)
			if _, _, err := ts.RevokeToken(ctx, a.ID, first); err != nil {
				t.Fatal(err)
			}
			at := base.Add(2 * time.Hour)
			ended, err := ts.RevokeTokensOf(ctx, model.TokenOwner{Kind: model.OwnerUser, Name: owner}, at)
			if err != nil || len(ended) != 1 || ended[0].ID != c.ID || ended[0].RevokedAt == nil || !ended[0].RevokedAt.Equal(at) {
				t.Fatalf("ended = %+v %v", ended, err)
			}
			if got, _, _ := ts.GetToken(ctx, a.ID); got.RevokedAt == nil || !got.RevokedAt.Equal(first) {
				t.Fatalf("earlier revocation time moved: %+v", got.RevokedAt)
			}
			if got, _, _ := ts.GetToken(ctx, kept.ID); got.RevokedAt != nil {
				t.Fatalf("another owner's token was revoked: %+v", got)
			}
			if again, err := ts.RevokeTokensOf(ctx, model.TokenOwner{Kind: model.OwnerUser, Name: owner}, at.Add(time.Hour)); err != nil || len(again) != 0 {
				t.Fatalf("second call = %+v %v", again, err)
			}
		})
	}
}
