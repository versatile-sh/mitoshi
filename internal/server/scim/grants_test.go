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
	g := NewGrants(dir, []rbac.GroupRole{{Group: "Admins", Role: "admin"}})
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
	if got, _ := NewGrants(dir, nil).GrantsFor(ctx, rbac.Principal{Email: "alice@corp.example", EmailVerified: true}); len(got) != 0 {
		t.Fatal("no mapping must grant nothing")
	}
}
