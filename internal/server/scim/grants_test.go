package scim

import (
	"context"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

func TestGrantsForRequiresAVerifiedEmailOfAnActiveMember(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := state.NewMemoryDirectory()
	u, err := dir.CreateUser(ctx, state.DirUser{ID: "u1", UserName: "alice@corp.example", Active: true, Emails: []state.DirEmail{{Value: "a.lice@corp.example"}}, Created: time.Now(), Modified: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dir.CreateGroup(ctx, state.DirGroup{ID: "g1", DisplayName: "admins", Members: []string{u.ID}, Created: time.Now(), Modified: time.Now()}); err != nil {
		t.Fatal(err)
	}
	g := NewGrants(dir, []rbac.GroupRole{{Group: "Admins", Role: "admin"}}, "", nil)
	before := g.Gen()
	cases := []struct {
		name string
		p    rbac.Principal
		want int
	}{
		{"user name", rbac.Principal{Email: "ALICE@corp.example", EmailVerified: true}, 1},
		{"second email", rbac.Principal{Email: "a.lice@corp.example", EmailVerified: true}, 1},
		{"unverified", rbac.Principal{Email: "alice@corp.example"}, 0},
		{"no email", rbac.Principal{Login: "alice", EmailVerified: true}, 0},
		{"stranger", rbac.Principal{Email: "bob@corp.example", EmailVerified: true}, 0},
	}
	for _, tc := range cases {
		got, err := g.GrantsFor(ctx, tc.p)
		if err != nil || len(got) != tc.want {
			t.Errorf("%s: %v %v", tc.name, got, err)
		}
	}
	u.Active, u.Modified = false, time.Now()
	if _, err := dir.UpdateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	if got, _ := g.GrantsFor(ctx, rbac.Principal{Email: "alice@corp.example", EmailVerified: true}); len(got) != 0 {
		t.Fatalf("inactive user kept grants: %v", got)
	}
	g.Bump()
	if g.Gen() == before {
		t.Fatal("Bump did not change Gen")
	}
	if got, _ := NewGrants(dir, nil, "", nil).GrantsFor(ctx, rbac.Principal{Email: "alice@corp.example", EmailVerified: true}); len(got) != 0 {
		t.Fatal("no mapping must grant nothing")
	}
}

func TestGrantsShareOneGenerationBetweenReplicas(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, notify := state.NewMemoryDirectory(), state.NewLocalNotifier()
	roles := []rbac.GroupRole{{Group: "ops", Role: "admin"}}
	a, b := NewGrants(dir, roles, "okta", notify), NewGrants(dir, roles, "okta", notify)
	if a.Gen() != b.Gen() {
		t.Fatal("two replicas of one directory start with different generations")
	}
	if _, err := dir.CreateGroup(ctx, state.DirGroup{ID: "g1", DisplayName: "ops", Created: time.Now(), Modified: time.Now()}); err != nil {
		t.Fatal(err)
	}
	before := b.Gen()
	a.Bump()
	if b.Gen() == before || a.Gen() != b.Gen() {
		t.Fatal("a change on one replica must reach the other at once, with the same generation")
	}
	late := NewGrants(dir, roles, "okta", notify)
	if late.Gen() != a.Gen() {
		t.Fatal("a replica that starts later must agree with the others")
	}
}

func TestGrantsCountOnlyForTheProviderThatSendsThem(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := state.NewMemoryDirectory()
	u, err := dir.CreateUser(ctx, state.DirUser{ID: "u1", UserName: "ann@corp.example", Active: true, Created: time.Now(), Modified: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dir.CreateGroup(ctx, state.DirGroup{ID: "g1", DisplayName: "ops", Members: []string{u.ID}, Created: time.Now(), Modified: time.Now()}); err != nil {
		t.Fatal(err)
	}
	g := NewGrants(dir, []rbac.GroupRole{{Group: "ops", Role: "admin"}}, "okta", nil)
	for provider, want := range map[string]int{"okta": 1, "github": 0, "google": 0, "": 0} {
		got, err := g.GrantsFor(ctx, rbac.Principal{Provider: provider, Email: "ann@corp.example", EmailVerified: true})
		if err != nil || len(got) != want {
			t.Errorf("%q: %v %v", provider, got, err)
		}
	}
}
