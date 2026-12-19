package scim

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
)

func ops(t *testing.T, body string) []patchOp {
	t.Helper()
	var req patchReq
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatal(err)
	}
	return req.Operations
}

func baseUser() state.DirUser {
	return state.DirUser{
		ID: "u1", UserName: "alice@corp.example", ExternalID: "ext-1", DisplayName: "Alice", Active: true,
		GivenName: "Alice", FamilyName: "Old",
		Emails: []state.DirEmail{{Value: "alice@corp.example", Type: "work", Primary: true}},
	}
}

func TestPatchUser(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		body string
		want func(*state.DirUser)
	}{
		{"okta deactivate", `{"Operations":[{"op":"replace","value":{"active":false}}]}`, func(u *state.DirUser) { u.Active = false }},
		{"okta activate", `{"Operations":[{"op":"replace","value":{"active":true}}]}`, func(u *state.DirUser) {}},
		{"entra deactivate string", `{"Operations":[{"op":"Replace","path":"active","value":"False"}]}`, func(u *state.DirUser) { u.Active = false }},
		{"entra deactivate bool", `{"Operations":[{"op":"Replace","path":"active","value":false}]}`, func(u *state.DirUser) { u.Active = false }},
		{"okta profile", `{"Operations":[{"op":"replace","value":{"displayName":"Alice B","name":{"givenName":"Al","familyName":"B"}}}]}`,
			func(u *state.DirUser) { u.DisplayName, u.GivenName, u.FamilyName = "Alice B", "Al", "B" }},
		{"entra dotted name", `{"Operations":[{"op":"Replace","path":"name.givenName","value":"Ally"},{"op":"Replace","path":"name.familyName","value":"Lee"}]}`,
			func(u *state.DirUser) { u.GivenName, u.FamilyName = "Ally", "Lee" }},
		{"entra dotted keys in value", `{"Operations":[{"op":"Replace","value":{"name.givenName":"Zed","userName":"zed@corp.example"}}]}`,
			func(u *state.DirUser) { u.GivenName, u.UserName = "Zed", "zed@corp.example" }},
		{"entra work email filter", `{"Operations":[{"op":"Replace","path":"emails[type eq \"work\"].value","value":"alice@new.example"}]}`,
			func(u *state.DirUser) { u.Emails[0].Value = "alice@new.example" }},
		{"entra work email created", `{"Operations":[{"op":"Add","path":"emails[type eq \"home\"].value","value":"a@home.example"}]}`,
			func(u *state.DirUser) {
				u.Emails = append(u.Emails, state.DirEmail{Value: "a@home.example", Type: "home"})
			}},
		{"add email list", `{"Operations":[{"op":"add","path":"emails","value":[{"value":"b@corp.example","type":"other"}]}]}`,
			func(u *state.DirUser) {
				u.Emails = append(u.Emails, state.DirEmail{Value: "b@corp.example", Type: "other"})
			}},
		{"add email twice keeps one", `{"Operations":[{"op":"add","path":"emails","value":[{"value":"ALICE@corp.example","type":"work","primary":true}]}]}`,
			func(u *state.DirUser) { u.Emails[0].Value = "ALICE@corp.example" }},
		{"replace emails", `{"Operations":[{"op":"replace","path":"emails","value":[{"value":"c@corp.example","primary":true}]}]}`,
			func(u *state.DirUser) { u.Emails = []state.DirEmail{{Value: "c@corp.example", Primary: true}} }},
		{"remove by filter", `{"Operations":[{"op":"remove","path":"emails[type eq \"work\"]"}]}`, func(u *state.DirUser) { u.Emails = []state.DirEmail{} }},
		{"remove all emails", `{"Operations":[{"op":"remove","path":"emails"}]}`, func(u *state.DirUser) { u.Emails = nil }},
		{"remove displayName", `{"Operations":[{"op":"remove","path":"displayName"}]}`, func(u *state.DirUser) { u.DisplayName = "" }},
		{"externalId", `{"Operations":[{"op":"add","path":"externalId","value":"ext-2"}]}`, func(u *state.DirUser) { u.ExternalID = "ext-2" }},
		{"core urn prefix", `{"Operations":[{"op":"replace","path":"urn:ietf:params:scim:schemas:core:2.0:User:displayName","value":"X"}]}`, func(u *state.DirUser) { u.DisplayName = "X" }},
		{"enterprise extension ignored", `{"Operations":[{"op":"Add","path":"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:department","value":"eng"}]}`, func(u *state.DirUser) {}},
		{"unknown attribute ignored", `{"Operations":[{"op":"replace","path":"title","value":"Boss"}]}`, func(u *state.DirUser) {}},
		{"many ops in order", `{"Operations":[{"op":"replace","path":"active","value":false},{"op":"replace","path":"active","value":true}]}`, func(u *state.DirUser) {}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := baseUser()
			if err := applyUserOps(&got, ops(t, tc.body)); err != nil {
				t.Fatal(err)
			}
			want := baseUser()
			tc.want(&want)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got  %+v\nwant %+v", got, want)
			}
		})
	}
}

func TestPatchUserErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		body string
		typ  string
	}{
		{"no operations", `{"Operations":[]}`, "invalidSyntax"},
		{"bad op", `{"Operations":[{"op":"move","path":"active","value":true}]}`, "invalidSyntax"},
		{"remove without path", `{"Operations":[{"op":"remove"}]}`, "noTarget"},
		{"pathless needs object", `{"Operations":[{"op":"replace","value":"x"}]}`, "invalidValue"},
		{"bad active", `{"Operations":[{"op":"replace","path":"active","value":"maybe"}]}`, "invalidValue"},
		{"remove userName", `{"Operations":[{"op":"remove","path":"userName"}]}`, "mutability"},
		{"unbalanced path", `{"Operations":[{"op":"remove","path":"emails[type eq \"work\""}]}`, "invalidPath"},
		{"unsupported path filter", `{"Operations":[{"op":"remove","path":"emails[type co \"w\"]"}]}`, "invalidFilter"},
		{"email value not string", `{"Operations":[{"op":"replace","path":"emails[type eq \"work\"].value","value":5}]}`, "invalidValue"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			u := baseUser()
			err := applyUserOps(&u, ops(t, tc.body))
			var se *scimError
			if !errors.As(err, &se) || se.typ != tc.typ {
				t.Fatalf("err = %v, want scimType %s", err, tc.typ)
			}
		})
	}
}

func TestPatchGroup(t *testing.T) {
	t.Parallel()
	base := func() state.DirGroup {
		return state.DirGroup{ID: "g1", DisplayName: "Eng", Members: []string{"u1", "u2"}}
	}
	cases := []struct {
		name string
		body string
		want func(*state.DirGroup)
	}{
		{"okta add members", `{"Operations":[{"op":"add","path":"members","value":[{"value":"u3","display":"c"}]}]}`, func(g *state.DirGroup) { g.Members = []string{"u1", "u2", "u3"} }},
		{"add is idempotent", `{"Operations":[{"op":"add","path":"members","value":[{"value":"u2"}]}]}`, func(g *state.DirGroup) {}},
		{"entra add", `{"Operations":[{"op":"Add","path":"members","value":[{"value":"u3"},{"value":"u4"}]}]}`, func(g *state.DirGroup) { g.Members = []string{"u1", "u2", "u3", "u4"} }},
		{"remove by filter", `{"Operations":[{"op":"remove","path":"members[value eq \"u1\"]"}]}`, func(g *state.DirGroup) { g.Members = []string{"u2"} }},
		{"entra remove with value", `{"Operations":[{"op":"Remove","path":"members","value":[{"value":"u2"}]}]}`, func(g *state.DirGroup) { g.Members = []string{"u1"} }},
		{"remove all", `{"Operations":[{"op":"remove","path":"members"}]}`, func(g *state.DirGroup) { g.Members = nil }},
		{"replace members", `{"Operations":[{"op":"replace","path":"members","value":[{"value":"u9"}]}]}`, func(g *state.DirGroup) { g.Members = []string{"u9"} }},
		{"replace displayName", `{"Operations":[{"op":"replace","path":"displayName","value":"Platform"}]}`, func(g *state.DirGroup) { g.DisplayName = "Platform" }},
		{"okta pathless object", `{"Operations":[{"op":"replace","value":{"displayName":"Platform","members":[{"value":"u5"}]}}]}`, func(g *state.DirGroup) { g.DisplayName, g.Members = "Platform", []string{"u5"} }},
		{"remove unknown member is a no-op", `{"Operations":[{"op":"remove","path":"members[value eq \"zz\"]"}]}`, func(g *state.DirGroup) {}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := base()
			if err := applyGroupOps(&got, ops(t, tc.body)); err != nil {
				t.Fatal(err)
			}
			want := base()
			tc.want(&want)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got  %+v\nwant %+v", got, want)
			}
		})
	}
}

func TestPatchGroupErrors(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"remove displayName":  `{"Operations":[{"op":"remove","path":"displayName"}]}`,
		"add by filter":       `{"Operations":[{"op":"add","path":"members[value eq \"u1\"]","value":[]}]}`,
		"members not objects": `{"Operations":[{"op":"add","path":"members","value":"u1"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := state.DirGroup{DisplayName: "Eng"}
			if err := applyGroupOps(&g, ops(t, body)); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}
