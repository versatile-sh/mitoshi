package rbac

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

var everyAction = []Action{
	ActionReadRuns, ActionReadSamples, ActionReadAnalysis, ActionExport, ActionAdminAudit, ActionAdminAccess, ActionAdminSettings,
	ActionUseAI, ActionAdminAI, ActionAdminErasure, ActionActGitHub, ActionShareDashboards, "read_source", "",
}

func TestBindingWithoutGitHubIsNarrow(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		b    Binding
		want string
	}{
		{"a group and named repositories", Binding{Provider: "okta", Group: "testers", Role: "viewer", Repos: GlobList{"acme/site", "acme/api.v2"}}, ""},
		{"a verified email domain", Binding{Provider: "okta", EmailDomain: "acme.test", Role: "viewer", Repos: GlobList{"acme/site"}}, ""},
		{"an auditor", Binding{Provider: "okta", Group: "audit", Role: "auditor"}, ""},
		{"an auditor with repositories", Binding{Provider: "okta", Group: "audit", Role: "auditor", Repos: GlobList{"acme/site"}}, "leave repos out"},
		{"no repository", Binding{Provider: "okta", Group: "testers", Role: "viewer"}, "needs repos"},
		{"every repository of an owner", Binding{Provider: "okta", Group: "testers", Role: "viewer", Repos: GlobList{"acme/*"}}, "is not owner/name"},
		{"a glob", Binding{Provider: "okta", Group: "testers", Role: "viewer", Repos: GlobList{"acme/site", "acme/s?te"}}, "is not owner/name"},
		{"a name without an owner", Binding{Provider: "okta", Group: "testers", Role: "viewer", Repos: GlobList{"site"}}, "is not owner/name"},
		{"a maintainer", Binding{Provider: "okta", Group: "testers", Role: "maintainer", Repos: GlobList{"acme/site"}}, "viewer or auditor"},
		{"an administrator", Binding{Provider: "okta", Group: "testers", Role: "admin", Repos: GlobList{"acme/site"}}, "viewer or auditor"},
		{"the GitHub sign-in", Binding{Provider: "github", GitHubOrg: "acme", Role: "viewer", Repos: GlobList{"acme/site"}}, "company provider"},
		{"a GitHub team of a company provider", Binding{Provider: "okta", GitHubTeam: "acme/qa", Role: "viewer", Repos: GlobList{"acme/site"}}, "company provider"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := tc.b
			b.WithoutGitHub = true
			err := ValidateBindings([]Binding{b})
			switch {
			case tc.want == "" && err != nil:
				t.Fatalf("refused: %v", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestOnlyTheNamedRepositoriesAreReadWithoutGitHub(t *testing.T) {
	t.Parallel()
	bindings := []Binding{
		{Provider: "okta", Group: "platform", Role: "admin"},
		{Provider: "okta", Group: "testers", Role: "viewer", Repos: GlobList{"Acme/Site"}, WithoutGitHub: true},
	}
	who := Subject{
		WithoutGitHub: true, Groups: []string{"platform", "testers"},
		Grants: ResolveBindings(bindings, Principal{Provider: "okta", Groups: []string{"platform", "testers"}}),
	}
	resources := map[string]Resource{
		"named":           {Owner: "acme", Name: "site", Complete: true},
		"named elsewhere": {Owner: "other", Name: "site", Complete: true},
		"not named":       {Owner: "acme", Name: "site2", Complete: true},
		"the system":      {Owner: SystemTenant, Complete: true},
	}
	reads := map[Action]bool{ActionReadRuns: true, ActionReadSamples: true, ActionReadAnalysis: true}
	for name, res := range resources {
		for _, a := range everyAction {
			d := BindingsPolicy().Decide(who, res, a)
			if want := name == "named" && reads[a]; d.Allow != want {
				t.Errorf("%s, %q: allow = %v (%s), want %v", name, a, d.Allow, d.Rule, want)
			}
			if !d.Allow && d.Rule != RuleWithoutGitHub {
				t.Errorf("%s, %q: refused by %q, want %q", name, a, d.Rule, RuleWithoutGitHub)
			}
		}
	}
	who.WithoutGitHub = false
	if d := BindingsPolicy().Decide(who, resources["the system"], ActionAdminAccess); !d.Allow {
		t.Errorf("the same person with a GitHub account administers: %+v", d)
	}
}

func TestAnAuditorWithoutGitHubReadsTheAuditLogAndNothingElse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		b     Binding
		reads bool
	}{
		{"opened", Binding{Provider: "okta", Group: "audit", Role: "auditor", WithoutGitHub: true}, true},
		{"not opened", Binding{Provider: "okta", Group: "audit", Role: "auditor"}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			who := Subject{WithoutGitHub: true, Grants: ResolveBindings([]Binding{tc.b}, Principal{Provider: "okta", Groups: []string{"audit"}})}
			for _, a := range everyAction {
				d := BindingsPolicy().Decide(who, Resource{Owner: "acme", Name: "site", Complete: true}, a)
				if want := tc.reads && a == ActionAdminAudit; d.Allow != want {
					t.Errorf("%q: allow = %v (%s), want %v", a, d.Allow, d.Rule, want)
				}
			}
		})
	}
}

func TestThePolicyStillDecidesWithoutGitHub(t *testing.T) {
	t.Parallel()
	const allowViewers = `{"id":"viewers","effect":"allow","subject":{"roles":["viewer"]}}`
	tests := []struct {
		name  string
		rules string
		res   Resource
		allow bool
		rule  string
	}{
		{"viewers are allowed", allowViewers, Resource{Owner: "acme", Name: "site", Complete: true}, true, "viewers"},
		{"no rule allows viewers", `{"id":"makers","effect":"allow","subject":{"roles":["maintainer"]}}`, Resource{Owner: "acme", Name: "site", Complete: true}, false, "default-deny"},
		{"a group is denied", allowViewers + `,{"id":"no-contractors","effect":"deny","subject":{"groups":["contractors"]}}`, Resource{Owner: "acme", Name: "site", Complete: true}, false, "no-contractors"},
		{"a login is denied and this person has none", allowViewers + `,{"id":"not-them","effect":"deny","subject":{"logins":["mallory"]}}`, Resource{Owner: "acme", Name: "site", Complete: true}, false, "not-them"},
		{"a login is allowed and this person has none", `{"id":"only-ada","effect":"allow","subject":{"logins":["ada"]},"actions":["read_runs"]}`, Resource{Owner: "acme", Name: "site", Complete: true}, false, "default-deny"},
		{"private repositories are denied and GitHub did not say", allowViewers + `,{"id":"no-private","effect":"deny","resource":{"visibility":["private"]}}`, Resource{Owner: "acme", Name: "site"}, false, "no-private"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, err := ParsePolicy(strings.NewReader(`{"version":1,"rules":[` + tc.rules + `]}`))
			if err != nil {
				t.Fatal(err)
			}
			who := Subject{
				WithoutGitHub: true, Groups: []string{"testers", "contractors"},
				Grants: []Grant{{Role: "viewer", Repos: []string{"acme/site"}, WithoutGitHub: true}},
			}
			if d := p.Decide(who, tc.res, ActionReadRuns); d.Allow != tc.allow || d.Rule != tc.rule {
				t.Fatalf("decision = %+v, want allow %v by %s", d, tc.allow, tc.rule)
			}
		})
	}
	named := Subject{Login: "ada", Grants: []Grant{{Role: "viewer"}}}
	p, err := ParsePolicy(strings.NewReader(`{"version":1,"rules":[` + allowViewers + `,{"id":"not-them","effect":"deny","subject":{"logins":["mallory"]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if d := p.Decide(named, Resource{Owner: "acme", Name: "site"}, ActionReadRuns); !d.Allow {
		t.Fatalf("a person with a login is compared as before: %+v", d)
	}
}

func TestOpenedReposAreListedOnce(t *testing.T) {
	t.Parallel()
	grants := []Grant{
		{Role: "viewer", Repos: []string{"acme/site", "acme/api"}, WithoutGitHub: true, Source: "binding 1: group=testers"},
		{Role: "maintainer", Repos: []string{"acme/core"}},
		{Role: "viewer", Repos: []string{"ACME/Site"}, WithoutGitHub: true, Source: "binding 3: group=managers"},
	}
	if got := OpenedRepos(grants); !reflect.DeepEqual(got, []string{"acme/site", "acme/api"}) {
		t.Fatalf("opened = %v", got)
	}
	if got := OpenedBy(grants, "acme", "SITE"); got != "binding 1: group=testers" {
		t.Fatalf("opened by %q", got)
	}
	if got := OpenedBy(grants, "acme", "core"); got != "" {
		t.Fatalf("a repository that needs GitHub is opened by %q", got)
	}
	if len(OnlyWithoutGitHub(grants)) != 2 || len(grants) != 3 {
		t.Fatalf("grants = %+v", grants)
	}
}

func TestTheMarkSurvivesTheStore(t *testing.T) {
	t.Parallel()
	list := []Binding{{Provider: "okta", Group: "testers", Role: "viewer", Repos: GlobList{"acme/site"}, WithoutGitHub: true}}
	body, err := encodeBindings(list)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeBindings(body)
	if err != nil || !reflect.DeepEqual(got, list) {
		t.Fatalf("bindings = %+v, %v", got, err)
	}
	old, err := decodeBindings([]byte(`{"bindings":[{"provider":"okta","group":"testers","role":"viewer","repos":["acme/site"]}]}`))
	if err != nil || old[0].WithoutGitHub {
		t.Fatalf("a binding saved before the option stays closed: %+v, %v", old, err)
	}
	g, err := json.Marshal(ResolveBindings(old, Principal{Provider: "okta", Groups: []string{"testers"}}))
	if err != nil || strings.Contains(string(g), "without_github") {
		t.Fatalf("grants = %s, %v", g, err)
	}
}
