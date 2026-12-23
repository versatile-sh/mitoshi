package erasure

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/blob"
	blobfile "github.com/versatile-sh/mitoshi/internal/platform/blob/file"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/store"
)

var now = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

type pgLike struct {
	model.Store
	inner store.PreferencesEraser
	prefs store.Preferences
	model.FollowStore
	store.FollowsEraser
	actors []model.ActorMatch
	blobs  []string
}

func newPGLike(t *testing.T) *pgLike {
	t.Helper()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	return &pgLike{Store: st, inner: st.(store.PreferencesEraser), prefs: st.(store.Preferences), FollowStore: st.(model.FollowStore), FollowsEraser: st.(store.FollowsEraser)}
}

func (p *pgLike) ErasePreferences(ctx context.Context, user string) (bool, error) {
	return p.inner.ErasePreferences(ctx, user)
}

func (p *pgLike) GetPreferences(ctx context.Context, user string) ([]byte, bool, error) {
	return p.prefs.GetPreferences(ctx, user)
}

func (p *pgLike) PutPreferences(ctx context.Context, user string, doc []byte) error {
	return p.prefs.PutPreferences(ctx, user, doc)
}

func (p *pgLike) EraseActors(_ context.Context, who model.ActorMatch, dry bool) (store.ErasureReport, error) {
	if !dry {
		p.actors = append(p.actors, who)
	}
	return store.ErasureReport{Rows: map[string]int{"audit": 7}}, nil
}

func (p *pgLike) EraseRepo(ctx context.Context, repo string, dry bool) (store.ErasureReport, error) {
	return store.ErasureReport{Rows: map[string]int{"runs": 2}, BlobKeys: p.blobs}, nil
}

func (p *pgLike) EraseTenant(ctx context.Context, tenant string, dry bool) (store.ErasureReport, error) {
	return store.ErasureReport{Rows: map[string]int{"runs": 5}}, nil
}

func TestTargetValidation(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		t  Target
		ok bool
	}{
		"login":             {Target{Scope: ScopeUser, Login: "alice"}, true},
		"sub":               {Target{Scope: ScopeUser, Sub: "idp|1"}, true},
		"both":              {Target{Scope: ScopeUser, Login: "a", Sub: "b"}, false},
		"neither":           {Target{Scope: ScopeUser}, false},
		"repo":              {Target{Scope: ScopeRepo, Repo: "Acme/Web"}, true},
		"repo without name": {Target{Scope: ScopeRepo, Repo: "acme"}, false},
		"repo deep":         {Target{Scope: ScopeRepo, Repo: "a/b/c"}, false},
		"org":               {Target{Scope: ScopeOrg, Owner: "Acme"}, true},
		"org system":        {Target{Scope: ScopeOrg, Owner: "_system"}, false},
		"org wildcard":      {Target{Scope: ScopeOrg, Owner: "*"}, false},
		"org slash":         {Target{Scope: ScopeOrg, Owner: "a/b"}, false},
		"unknown":           {Target{Scope: "all"}, false},
		"newline":           {Target{Scope: ScopeUser, Login: "a\nb"}, false},
	} {
		err := tc.t.Validate()
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n := (Target{Scope: ScopeRepo, Repo: " Acme/Web "}).Name(); n != "acme/web" {
		t.Fatalf("name = %q", n)
	}
}

func userService(t *testing.T) (*Service, *pgLike, *state.Stores, conv.Store) {
	t.Helper()
	ctx := context.Background()
	st := newPGLike(t)
	ss := state.NewMemory()
	chats := conv.NewMemory()
	for _, u := range []struct{ id, login, sub string }{{"s1", "alice", "idp-1"}, {"s2", "alice", "idp-1"}, {"s3", "bob", "idp-2"}} {
		if err := ss.Sessions.Put(ctx, state.Session{ID: u.id, Login: u.login, Sub: u.sub, Exp: now.Add(time.Hour), Seen: now}); err != nil {
			t.Fatal(err)
		}
	}
	for _, l := range [][2]string{{"idp-1", "alice"}, {"idp-2", "bob"}} {
		if err := ss.Links.Bind(ctx, state.Link{Issuer: "company", Subject: l[0], Login: l[1]}); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range []state.MCPSession{{ID: "m1", Owner: "idp-1/alice", Seen: now}, {ID: "m2", Owner: "idp-2/bob", Seen: now}} {
		if _, err := ss.MCP.Open(ctx, m, 10, time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []conv.Conversation{
		{ID: conv.NewID(), Tenant: "acme", Owner: "idp-1/alice", Title: "mine", CreatedAt: now, UpdatedAt: now},
		{ID: conv.NewID(), Tenant: "beta", Owner: "IDP-1/Alice", Title: "mine too", CreatedAt: now, UpdatedAt: now},
		{ID: conv.NewID(), Tenant: "acme", Owner: "idp-2/bob", Title: "bobs", CreatedAt: now, UpdatedAt: now},
	} {
		if err := chats.Create(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.PutPreferences(ctx, "github\x00alice", []byte(`{"favourites":["a/b"]}`)); err != nil {
		t.Fatal(err)
	}
	if err := st.PutPreferences(ctx, "github\x00bob", []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{"github\x00alice", "github\x00bob"} {
		if _, err := st.PutFollow(ctx, model.Follow{Person: keyOf(t, user), Repo: "acme/web", ID: 7, FollowedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	svc := &Service{
		Store: st, Chats: chats, Now: func() time.Time { return now },
		Identity: Identity{
			State: ss,
			Revoke: func(login, sub string) {
				_, _ = ss.Sessions.DeleteBy(ctx, state.Selector{Login: login})
				_, _ = ss.Sessions.DeleteBy(ctx, state.Selector{Subject: sub})
			},
			Providers: func() []string { return []string{"github"} },
		},
	}
	return svc, st, ss, chats
}

func keyOf(t *testing.T, user string) string {
	t.Helper()
	key, err := store.UserKey(user)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func followed(t *testing.T, st *pgLike, user string) int {
	t.Helper()
	rows, err := st.Follows(context.Background(), keyOf(t, user))
	if err != nil {
		t.Fatal(err)
	}
	return len(rows)
}

func TestUserErasureDryRunCountsAndChangesNothing(t *testing.T) {
	t.Parallel()
	svc, st, ss, _ := userService(t)
	ctx := context.Background()
	rep, err := svc.Run(ctx, Target{Scope: ScopeUser, Login: "Alice", Sub: ""}, true)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"sessions": 2, "identity_links": 1, "mcp_sessions": 1, "ai_conversations": 2, "user_preferences": 1, "run_follows": 1, "audit": 7}
	for k, v := range want {
		if rep.Tables[k] != v {
			t.Errorf("%s = %d, want %d (all %v)", k, rep.Tables[k], v, rep.Tables)
		}
	}
	if !rep.DryRun || rep.Target != "alice" {
		t.Fatalf("report = %+v", rep)
	}
	all, _ := ss.Sessions.List(ctx, now)
	if len(all) != 3 || len(st.actors) != 0 {
		t.Fatalf("a dry run changed state: %d sessions, %d audit erasures", len(all), len(st.actors))
	}
	if _, found, _ := st.GetPreferences(ctx, "github\x00alice"); !found {
		t.Fatal("a dry run deleted preferences")
	}
	if n := followed(t, st, "github\x00alice"); n != 1 {
		t.Fatalf("a dry run left %d followed runs", n)
	}
}

func TestUserErasureRemovesThePersonAndNobodyElse(t *testing.T) {
	t.Parallel()
	svc, st, ss, chats := userService(t)
	ctx := context.Background()
	rep, err := svc.Run(ctx, Target{Scope: ScopeUser, Login: "alice"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Total == 0 || rep.DryRun {
		t.Fatalf("report = %+v", rep)
	}
	all, _ := ss.Sessions.List(ctx, now)
	if len(all) != 1 || all[0].Login != "bob" {
		t.Fatalf("sessions left = %+v", all)
	}
	if err := ss.Links.Bind(ctx, state.Link{Issuer: "company", Subject: "idp-1", Login: "someone-else"}); err != nil {
		t.Fatalf("alice's identity link survived: %v", err)
	}
	if err := ss.Links.Bind(ctx, state.Link{Issuer: "company", Subject: "idp-2", Login: "mallory"}); !errors.Is(err, state.ErrLinkConflict) {
		t.Fatalf("bob's link was removed: %v", err)
	}
	if _, found, _ := st.GetPreferences(ctx, "github\x00alice"); found {
		t.Fatal("preferences survived")
	}
	if _, found, _ := st.GetPreferences(ctx, "github\x00bob"); !found {
		t.Fatal("another user's preferences were removed")
	}
	if mine, theirs := followed(t, st, "github\x00alice"), followed(t, st, "github\x00bob"); mine != 0 || theirs != 1 {
		t.Fatalf("followed runs left: %d of the person, %d of somebody else", mine, theirs)
	}
	left, err := chats.(conv.OwnerEraser).EraseOwners(ctx, model.ActorsOf("", "idp-2"), true)
	if err != nil || left.Conversations != 1 {
		t.Fatalf("bob's conversations: %+v %v", left, err)
	}
	gone, _ := chats.(conv.OwnerEraser).EraseOwners(ctx, model.ActorsOf("alice", ""), true)
	if gone.Conversations != 0 {
		t.Fatalf("alice's conversations left: %+v", gone)
	}
	if len(st.actors) != 1 || !st.actors[0].Matches("idp-1/alice") || st.actors[0].Matches("idp-2/bob") {
		t.Fatalf("audit match = %+v", st.actors)
	}
	again, err := svc.Run(ctx, Target{Scope: ScopeUser, Login: "alice"}, false)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range again.Tables {
		if k != "audit" && v != 0 {
			t.Errorf("second run still removed %s=%d", k, v)
		}
	}
}

func TestUserErasureNeedsABackendThatKeepsTheChainVerifiable(t *testing.T) {
	t.Parallel()
	svc, _, ss, _ := userService(t)
	plain, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	svc.Store = plain
	_, err = svc.Run(context.Background(), Target{Scope: ScopeUser, Login: "alice"}, false)
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v", err)
	}
	all, _ := ss.Sessions.List(context.Background(), now)
	if len(all) != 3 {
		t.Fatalf("an unsupported erasure still revoked %d sessions", 3-len(all))
	}
}

func TestRepoErasureRemovesOnlyUnsharedObjects(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	bs, err := blobfile.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	put := func(key string) {
		if _, err := bs.Put(ctx, key, bytes.NewReader([]byte("x")), blob.PutOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	put("t/acme/logs/mine")
	put("t/acme/logs/shared")
	st := newPGLike(t)
	st.blobs = []string{"t/acme/logs/mine"}
	svc := &Service{Store: st, Blobs: bs}

	dry, err := svc.Run(ctx, Target{Scope: ScopeRepo, Repo: "acme/web"}, true)
	if err != nil || dry.Blobs != 1 || dry.Tables["runs"] != 2 {
		t.Fatalf("dry = %+v %v", dry, err)
	}
	if _, err := bs.Head(ctx, "t/acme/logs/mine"); err != nil {
		t.Fatal("a dry run removed an object")
	}
	if _, err := svc.Run(ctx, Target{Scope: ScopeRepo, Repo: "acme/web"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := bs.Head(ctx, "t/acme/logs/mine"); !errors.Is(err, blob.ErrNotFound) {
		t.Fatalf("object survived: %v", err)
	}
	if _, err := bs.Head(ctx, "t/acme/logs/shared"); err != nil {
		t.Fatalf("a shared object was removed: %v", err)
	}
	if _, err := svc.Run(ctx, Target{Scope: ScopeRepo, Repo: "acme/web"}, false); err != nil {
		t.Fatalf("repeat after the objects are gone: %v", err)
	}
}

func TestOrgErasureRemovesTheTenantPrefixOnly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	bs, err := blobfile.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{"t/acme/logs/a", "t/acme/logs/b", "t/acme/other/c", "t/acme-corp/logs/d", "t/beta/logs/e"}
	for _, k := range keys {
		if _, err := bs.Put(ctx, k, strings.NewReader("x"), blob.PutOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	svc := &Service{Store: newPGLike(t), Blobs: bs}
	dry, err := svc.Run(ctx, Target{Scope: ScopeOrg, Owner: "ACME"}, true)
	if err != nil || dry.Blobs != 3 {
		t.Fatalf("dry = %+v %v", dry, err)
	}
	if _, err := svc.Run(ctx, Target{Scope: ScopeOrg, Owner: "acme"}, false); err != nil {
		t.Fatal(err)
	}
	for k, gone := range map[string]bool{"t/acme/logs/a": true, "t/acme/logs/b": true, "t/acme/other/c": true, "t/acme-corp/logs/d": false, "t/beta/logs/e": false} {
		_, err := bs.Head(ctx, k)
		if gone != errors.Is(err, blob.ErrNotFound) {
			t.Errorf("%s: gone=%v err=%v", k, gone, err)
		}
	}
}

func TestSummaryListsCountsAndNoContent(t *testing.T) {
	t.Parallel()
	r := Report{Tables: map[string]int{"samples": 4, "runs": 1}, Blobs: 2}
	if got := r.Summary(); got != "runs=1 samples=4 blobs=2" {
		t.Fatalf("summary = %q", got)
	}
}
