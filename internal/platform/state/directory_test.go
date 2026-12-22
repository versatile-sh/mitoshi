package state_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
)

func dirUser(name string) state.DirUser {
	id := uid("u")
	return state.DirUser{
		ID: id, UserName: name, ExternalID: "ext-" + id, DisplayName: name, Active: true,
		Emails:  []state.DirEmail{{Value: name, Type: "work", Primary: true}},
		Created: epoch, Modified: epoch,
	}
}

func TestDirectoryUsers(t *testing.T) {
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			d, ctx := b.mk(t).Directory, context.Background()
			name := uid("alice") + "@corp.example"
			u, err := d.CreateUser(ctx, dirUser(name))
			if err != nil || u.Version != 1 {
				t.Fatalf("create: %+v %v", u, err)
			}
			if _, err := d.CreateUser(ctx, dirUser(upper(name))); !errors.Is(err, state.ErrDirExists) {
				t.Fatalf("duplicate user name: %v", err)
			}
			got, ok, err := d.GetUser(ctx, u.ID)
			if err != nil || !ok || got.UserName != name || len(got.Emails) != 1 || got.Emails[0].Value != name || !got.Active {
				t.Fatalf("get: %+v %v %v", got, ok, err)
			}
			if _, ok, _ := d.GetUser(ctx, "nope"); ok {
				t.Fatal("found a user that does not exist")
			}
			u.Active, u.Blocked, u.Modified = false, []string{"sub-1"}, epoch.Add(time.Minute)
			saved, err := d.UpdateUser(ctx, u)
			if err != nil || saved.Version != 2 || saved.Active || !slices.Equal(saved.Blocked, []string{"sub-1"}) {
				t.Fatalf("update: %+v %v", saved, err)
			}
			if _, err := d.UpdateUser(ctx, u); !errors.Is(err, state.ErrDirStale) {
				t.Fatalf("stale update: %v", err)
			}
			ghost := dirUser("ghost@corp.example")
			ghost.Version = 1
			if _, err := d.UpdateUser(ctx, ghost); !errors.Is(err, state.ErrDirMissing) {
				t.Fatalf("update of a missing user: %v", err)
			}
			other, err := d.CreateUser(ctx, dirUser(uid("bob")+"@corp.example"))
			if err != nil {
				t.Fatal(err)
			}
			other.UserName = upper(name)
			if _, err := d.UpdateUser(ctx, other); !errors.Is(err, state.ErrDirExists) {
				t.Fatalf("rename onto an existing name: %v", err)
			}
			found, total, err := d.ListUsers(ctx, []state.DirFilter{{Field: state.DirFieldUserName, Value: upper(name)}}, 0, 10)
			if err != nil || total != 1 || len(found) != 1 || found[0].ID != u.ID {
				t.Fatalf("filter userName: %v %d %v", found, total, err)
			}
			found, total, err = d.ListUsers(ctx, []state.DirFilter{{Field: state.DirFieldExternalID, Value: u.ExternalID}}, 0, 10)
			if err != nil || total != 1 || found[0].ID != u.ID {
				t.Fatalf("filter externalId: %v %d %v", found, total, err)
			}
			found, total, err = d.ListUsers(ctx, []state.DirFilter{{Field: state.DirFieldEmail, Value: upper(name)}}, 0, 10)
			if err != nil || total != 1 || found[0].ID != u.ID {
				t.Fatalf("filter email: %v %d %v", found, total, err)
			}
			ok, err = d.DeleteUser(ctx, u.ID)
			if err != nil || !ok {
				t.Fatalf("delete: %v %v", ok, err)
			}
			if ok, _ := d.DeleteUser(ctx, u.ID); ok {
				t.Fatal("deleted twice")
			}
		})
	}
}

func upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
	return string(b)
}

func TestDirectoryPagingIsStable(t *testing.T) {
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			d, ctx := b.mk(t).Directory, context.Background()
			tag := uid("page")
			var want []string
			for i := range 5 {
				u := dirUser(tag + string(rune('a'+i)) + "@corp.example")
				u.Created = epoch.Add(time.Duration(i) * time.Second)
				if _, err := d.CreateUser(ctx, u); err != nil {
					t.Fatal(err)
				}
				want = append(want, u.ID)
			}
			var got []string
			all, total, err := d.ListUsers(ctx, nil, 0, 1000)
			if err != nil || total < 5 {
				t.Fatalf("all: %d %v", total, err)
			}
			for _, u := range all {
				if slices.Contains(want, u.ID) {
					got = append(got, u.ID)
				}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("order = %v want %v", got, want)
			}
			page, total, err := d.ListUsers(ctx, nil, 1, 2)
			if err != nil || len(page) != 2 || total < 5 {
				t.Fatalf("page: %d of %d %v", len(page), total, err)
			}
		})
	}
}

func TestDirectoryGroupsAndMembership(t *testing.T) {
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			d, ctx := b.mk(t).Directory, context.Background()
			a, err := d.CreateUser(ctx, dirUser(uid("a")+"@corp.example"))
			if err != nil {
				t.Fatal(err)
			}
			c, err := d.CreateUser(ctx, dirUser(uid("c")+"@corp.example"))
			if err != nil {
				t.Fatal(err)
			}
			name := uid("Group")
			g, err := d.CreateGroup(ctx, state.DirGroup{ID: uid("g"), DisplayName: name, Members: []string{a.ID, a.ID, c.ID}, Created: epoch, Modified: epoch})
			if err != nil || g.Version != 1 || len(g.Members) != 2 {
				t.Fatalf("create: %+v %v", g, err)
			}
			if _, err := d.CreateGroup(ctx, state.DirGroup{ID: uid("g"), DisplayName: upper(name), Created: epoch, Modified: epoch}); !errors.Is(err, state.ErrDirExists) {
				t.Fatalf("duplicate group: %v", err)
			}
			got, ok, err := d.GetGroup(ctx, g.ID)
			slices.Sort(got.Members)
			want := []string{a.ID, c.ID}
			slices.Sort(want)
			if err != nil || !ok || !slices.Equal(got.Members, want) {
				t.Fatalf("get: %+v %v %v", got, ok, err)
			}
			list, total, err := d.ListGroups(ctx, []state.DirFilter{{Field: state.DirFieldDisplay, Value: upper(name)}}, 0, 10)
			if err != nil || total != 1 || len(list) != 1 || len(list[0].Members) != 2 {
				t.Fatalf("list: %+v %d %v", list, total, err)
			}
			names, err := d.GroupNamesOf(ctx, []string{upper(a.UserName)})
			if err != nil || !slices.Equal(names, []string{name}) {
				t.Fatalf("group names of a member: %v %v", names, err)
			}
			byEmail, err := d.GroupNamesOf(ctx, []string{"nobody@corp.example", a.Emails[0].Value})
			if err != nil || !slices.Equal(byEmail, []string{name}) {
				t.Fatalf("group names by email: %v %v", byEmail, err)
			}
			if none, err := d.GroupNamesOf(ctx, []string{"nobody@corp.example", ""}); err != nil || len(none) != 0 {
				t.Fatalf("a stranger has groups: %v %v", none, err)
			}
			g.Members, g.Modified = []string{c.ID}, epoch.Add(time.Minute)
			saved, err := d.UpdateGroup(ctx, g)
			if err != nil || saved.Version != 2 || !slices.Equal(saved.Members, []string{c.ID}) {
				t.Fatalf("update: %+v %v", saved, err)
			}
			if _, err := d.UpdateGroup(ctx, g); !errors.Is(err, state.ErrDirStale) {
				t.Fatalf("stale group update: %v", err)
			}
			if names, _ := d.GroupNamesOf(ctx, []string{a.UserName}); len(names) != 0 {
				t.Fatalf("removed member still resolves: %v", names)
			}
			c.Active, c.Modified = false, epoch.Add(time.Hour)
			if _, err := d.UpdateUser(ctx, c); err != nil {
				t.Fatal(err)
			}
			if names, _ := d.GroupNamesOf(ctx, []string{c.UserName}); len(names) != 0 {
				t.Fatalf("an inactive member resolves: %v", names)
			}
			if ok, err := d.DeleteUser(ctx, c.ID); err != nil || !ok {
				t.Fatal(ok, err)
			}
			after, _, _ := d.GetGroup(ctx, g.ID)
			if len(after.Members) != 0 {
				t.Fatalf("deleted user stayed a member: %v", after.Members)
			}
			if ok, err := d.DeleteGroup(ctx, g.ID); err != nil || !ok {
				t.Fatal(ok, err)
			}
			if _, ok, _ := d.GetGroup(ctx, g.ID); ok {
				t.Fatal("group survived delete")
			}
		})
	}
}

func TestRevocationsClear(t *testing.T) {
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			s, ctx := b.mk(t), context.Background()
			sub := uid("Sub")
			if err := s.Revocations.Revoke(ctx, sub, epoch.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			if err := s.Revocations.Clear(ctx, upper(sub)); err != nil {
				t.Fatal(err)
			}
			if hit, err := s.Revocations.Revoked(ctx, []string{sub}, epoch); err != nil || hit {
				t.Fatalf("cleared subject still revoked: %v %v", hit, err)
			}
			if err := s.Revocations.Clear(ctx, "never-revoked"); err != nil {
				t.Fatalf("clearing nothing: %v", err)
			}
		})
	}
}

func TestDirectoryMarkMovesWithEveryWrite(t *testing.T) {
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			d, ctx := b.mk(t).Directory, context.Background()
			var last uint64
			moved := func(step string, want bool) {
				t.Helper()
				got, err := d.Mark(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if (got != last) != want {
					t.Fatalf("%s: moved = %v, want %v", step, got != last, want)
				}
				last = got
			}
			last, _ = d.Mark(ctx)
			u, err := d.CreateUser(ctx, dirUser(uid("mark")+"@corp.example"))
			if err != nil {
				t.Fatal(err)
			}
			moved("a new person", true)
			g, err := d.CreateGroup(ctx, state.DirGroup{ID: uid("g"), DisplayName: uid("ops"), Created: epoch, Modified: epoch})
			if err != nil {
				t.Fatal(err)
			}
			moved("a new group", true)
			if _, _, err := d.ListUsers(ctx, nil, 0, 10); err != nil {
				t.Fatal(err)
			}
			moved("a read", false)
			g.Members = []string{u.ID}
			if g, err = d.UpdateGroup(ctx, g); err != nil {
				t.Fatal(err)
			}
			moved("a member", true)
			u.Active = false
			if _, err = d.UpdateUser(ctx, u); err != nil {
				t.Fatal(err)
			}
			moved("a disabled person", true)
			if _, err := d.DeleteGroup(ctx, g.ID); err != nil {
				t.Fatal(err)
			}
			moved("a group taken away", true)
			if _, err := d.DeleteUser(ctx, u.ID); err != nil {
				t.Fatal(err)
			}
			moved("a person taken away", true)
		})
	}
}
