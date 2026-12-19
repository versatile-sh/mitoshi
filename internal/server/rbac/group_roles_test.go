package rbac

import (
	"reflect"
	"strings"
	"testing"
)

func TestGroupGrantsMatchCaseInsensitivelyAndKeepSource(t *testing.T) {
	t.Parallel()
	roles := []GroupRole{{Group: "Platform Admins", Role: "admin"}, {Group: "eng", Role: "viewer", Repos: GlobList{"acme/*"}}, {Group: "none", Role: "viewer"}}
	got := GroupGrants(roles, []string{"ENG", "platform admins", "other"})
	want := []Grant{
		{Role: "admin", Source: "scim: group=Platform Admins"},
		{Role: "viewer", Repos: []string{"acme/*"}, Source: "scim: group=eng"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("grants = %+v", got)
	}
	if got := GroupGrants(roles, nil); len(got) != 0 {
		t.Fatalf("no groups gave %+v", got)
	}
}

func TestValidateGroupRoles(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   []GroupRole
		want string
	}{
		{"ok", []GroupRole{{Group: "g", Role: "auditor"}}, ""},
		{"unknown role", []GroupRole{{Group: "g", Role: "root"}}, "unknown role"},
		{"empty group", []GroupRole{{Group: "", Role: "viewer"}}, "group"},
		{"long group", []GroupRole{{Group: strings.Repeat("g", 5000), Role: "viewer"}}, "group"},
		{"bad glob", []GroupRole{{Group: "g", Role: "viewer", Repos: GlobList{"["}}}, "glob"},
		{"empty glob", []GroupRole{{Group: "g", Role: "viewer", Repos: GlobList{""}}}, "glob"},
	}
	for _, tc := range cases {
		err := ValidateGroupRoles(tc.in)
		if (tc.want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
}
