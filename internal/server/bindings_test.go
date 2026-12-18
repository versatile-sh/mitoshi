package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestResolveBindings(t *testing.T) {
	t.Parallel()
	bindings := []Binding{
		{Provider: "okta", Group: "platform", Role: "admin"},
		{Provider: "okta", Group: "eng", Role: "maintainer", Repos: GlobList{"acme/*"}},
		{Provider: "okta", EmailDomain: "acme.com", Role: "viewer"},
		{Provider: "github", GitHubTeam: "Acme/Platform", Role: "admin"},
		{Provider: "github", GitHubOrg: "ACME", Role: "viewer"},
		{Provider: "google", EmailDomain: "acme.com", Role: "viewer"},
	}
	tests := []struct {
		name  string
		who   Principal
		roles []string
		want  []string
	}{
		{"group match", Principal{Provider: "okta", Groups: []string{"platform"}}, []string{"admin"}, []string{"binding 1: group=platform"}},
		{"group is exact", Principal{Provider: "okta", Groups: []string{"Platform"}}, nil, nil},
		{"verified email domain", Principal{Provider: "okta", Email: "a@acme.com", EmailVerified: true}, []string{"viewer"}, []string{"binding 3: email_domain=acme.com"}},
		{"unverified email never matches", Principal{Provider: "okta", Email: "a@acme.com"}, nil, nil},
		{"subdomain does not match", Principal{Provider: "okta", Email: "a@x.acme.com", EmailVerified: true}, nil, nil},
		{"provider must match", Principal{Provider: "keycloak", Groups: []string{"platform"}}, nil, nil},
		{"github team is case-insensitive", Principal{Provider: "github", Teams: []string{"acme/platform"}}, []string{"admin"}, []string{"binding 4: github_team=Acme/Platform"}},
		{"github org and team together", Principal{Provider: "github", Orgs: []string{"acme"}, Teams: []string{"acme/platform"}}, []string{"admin"}, []string{"binding 4: github_team=Acme/Platform", "binding 5: github_org=ACME"}},
		{"no match", Principal{Provider: "github", Orgs: []string{"other"}}, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			grants := ResolveBindings(bindings, tc.who)
			var sources []string
			for _, g := range grants {
				sources = append(sources, g.Source)
			}
			if !reflect.DeepEqual(sources, tc.want) {
				t.Fatalf("sources = %v, want %v", sources, tc.want)
			}
			got := RoleSummary(grants)
			if len(got) != len(tc.roles) || (len(got) > 0 && got[0] != tc.roles[0]) {
				t.Fatalf("roles = %v, want %v", got, tc.roles)
			}
		})
	}
}

func TestRoleSummaryKeepsHighestAndAuditor(t *testing.T) {
	t.Parallel()
	got := RoleSummary([]Grant{{Role: "viewer"}, {Role: "admin"}, {Role: "maintainer"}, {Role: "auditor"}})
	if !reflect.DeepEqual(got, []string{"admin", "auditor"}) {
		t.Fatalf("summary = %v", got)
	}
}

func TestBindingValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		b    Binding
		want string
	}{
		{"no condition", Binding{Provider: "okta", Role: "viewer"}, "exactly one"},
		{"two conditions", Binding{Provider: "okta", Group: "a", GitHubOrg: "b", Role: "viewer"}, "exactly one"},
		{"unknown role", Binding{Provider: "okta", Group: "a", Role: "owner"}, "unknown role"},
		{"bad provider", Binding{Provider: "Okta!", Group: "a", Role: "viewer"}, "provider"},
		{"team without org", Binding{Provider: "github", GitHubTeam: "platform", Role: "viewer"}, "org/team-slug"},
		{"email with at sign", Binding{Provider: "okta", EmailDomain: "@acme.com", Role: "viewer"}, "bare domain"},
		{"bad glob", Binding{Provider: "okta", Group: "a", Role: "viewer", Repos: GlobList{"[x"}}, "glob"},
	}
	for _, tc := range tests {
		err := tc.b.validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
	ok := Binding{Provider: "okta", Group: "a", Role: "viewer", Repos: GlobList{"acme/*"}}
	if err := ok.validate(); err != nil {
		t.Fatal(err)
	}
}

func TestGlobListAcceptsStringOrArray(t *testing.T) {
	t.Parallel()
	var one, many Binding
	if err := json.Unmarshal([]byte(`{"provider":"okta","group":"a","role":"viewer","repos":"acme/*"}`), &one); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"provider":"okta","group":"a","role":"viewer","repos":["acme/*","infra-*"]}`), &many); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual([]string(one.Repos), []string{"acme/*"}) || len(many.Repos) != 2 {
		t.Fatalf("one=%v many=%v", one.Repos, many.Repos)
	}
	if err := json.Unmarshal([]byte(`{"repos":3}`), &one); err == nil {
		t.Fatal("a number is not a glob")
	}
}

func TestGrantRepoScopeDrivesPolicyDecisions(t *testing.T) {
	t.Parallel()
	p := BindingsPolicy()
	grants := ResolveBindings([]Binding{
		{Provider: "github", GitHubOrg: "acme", Role: "viewer", Repos: GlobList{"acme/web", "infra-*"}},
	}, Principal{Provider: "github", Orgs: []string{"acme"}})
	subj := Subject{Login: "alice", Grants: grants}
	tests := []struct {
		owner, name string
		action      Action
		want        bool
	}{
		{"acme", "web", ActionReadRuns, true},
		{"acme", "api", ActionReadRuns, false},
		{"other", "infra-prod", ActionReadRuns, true},
		{"acme", "web", ActionExport, false},
		{"acme", "web", ActionAdminAccess, false},
	}
	for _, tc := range tests {
		d := p.Decide(subj, Resource{Owner: tc.owner, Name: tc.name, Complete: true}, tc.action)
		if d.Allow != tc.want {
			t.Errorf("%s/%s %s: allow=%v want %v (rule %s)", tc.owner, tc.name, tc.action, d.Allow, tc.want, d.Rule)
		}
	}
	admin := Subject{Grants: []Grant{{Role: "admin"}}}
	if d := p.Decide(admin, Resource{Owner: "_system", Complete: true}, ActionAdminAccess); !d.Allow {
		t.Fatalf("admin access = %+v", d)
	}
}

func TestBindingStoreReplaceBumpsGenAndPersists(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "state", "bindings.json")
	initial := []Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer"}}
	s, err := NewBindingStore(initial, file)
	if err != nil {
		t.Fatal(err)
	}
	gen := s.Gen()
	next := []Binding{{Provider: "github", GitHubOrg: "acme", Role: "admin"}}
	if err := s.Replace(next); err != nil {
		t.Fatal(err)
	}
	if s.Gen() == gen || s.List()[0].Role != "admin" {
		t.Fatalf("gen=%d list=%v", s.Gen(), s.List())
	}
	fi, err := os.Stat(file)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file = %v %v", fi, err)
	}
	again, err := NewBindingStore(initial, file)
	if err != nil || again.List()[0].Role != "admin" {
		t.Fatalf("reload = %v %v", again, err)
	}
	if err := s.Replace([]Binding{{Provider: "github", Role: "admin"}}); err == nil {
		t.Fatal("an invalid binding must be refused")
	}
	if s.List()[0].Role != "admin" {
		t.Fatal("a refused replace must keep the old list")
	}
}
