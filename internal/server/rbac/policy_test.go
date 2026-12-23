package rbac

import (
	"strings"
	"testing"
)

const tablePolicy = `{
  "version": 1,
  "roles": {"viewer": ["readers"], "maintainer": ["devs"], "admin": ["platform"], "auditor": ["auditors"]},
  "rules": [
    {"id": "deny-infra", "effect": "deny", "subject": {"not_groups": ["platform"]}, "resource": {"repos": ["infra-*"]}},
    {"id": "deny-private-contractors", "effect": "deny", "subject": {"groups": ["contractors"]},
     "resource": {"visibility": ["private", "internal"]}},
    {"id": "viewers", "effect": "allow", "subject": {"roles": ["viewer"]}, "resource": {"owners": ["acme"]}},
    {"id": "maintainers", "effect": "allow", "subject": {"roles": ["maintainer"]}, "resource": {"owners": ["acme"]}},
    {"id": "admins", "effect": "allow", "subject": {"roles": ["admin"]}},
    {"id": "auditors", "effect": "allow", "subject": {"roles": ["auditor"]}, "resource": {"owners": ["acme"]}},
    {"id": "contractors-public-ci", "effect": "allow", "subject": {"groups": ["contractors"]},
     "resource": {"topics": ["public-ci"]}, "actions": ["read_runs", "read_samples", "read_analysis"]},
    {"id": "corp-domain", "effect": "allow", "subject": {"email_domains": ["Corp.Example"], "claims": {"department": ["eng", "sre"]}},
     "resource": {"owners": ["acme"], "visibility": ["public"]}, "actions": ["read_runs"]},
    {"id": "dave-login", "effect": "allow", "subject": {"logins": ["Dave-GH"]}, "resource": {"repos": ["tools"]}, "actions": ["read_runs"]}
  ]
}`

func mustPolicy(t *testing.T, doc string) *Policy {
	t.Helper()
	p, err := ParsePolicy(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func repoOf(owner, name, vis string, topics ...string) Resource {
	return Resource{Owner: owner, Name: name, Visibility: vis, Topics: topics, Complete: true}
}

func TestDecideTable(t *testing.T) {
	t.Parallel()
	p := mustPolicy(t, tablePolicy)
	system := Resource{Owner: SystemTenant, Complete: true}
	tests := []struct {
		name string
		sub  Subject
		res  Resource
		act  Action
		want bool
		rule string
	}{
		{"empty subject default deny", Subject{}, repoOf("acme", "web", "public"), ActionReadRuns, false, "default-deny"},
		{"unknown group default deny", Subject{Groups: []string{"nobody"}}, repoOf("acme", "web", "public"), ActionReadRuns, false, "default-deny"},
		{"viewer reads", Subject{Groups: []string{"readers"}}, repoOf("acme", "web", "private"), ActionReadSamples, true, "viewers"},
		{"viewer cannot export", Subject{Groups: []string{"readers"}}, repoOf("acme", "web", "private"), ActionExport, false, "default-deny"},
		{"viewer cannot audit", Subject{Groups: []string{"readers"}}, repoOf("acme", "web", "private"), ActionAdminAudit, false, "default-deny"},
		{"viewer other owner", Subject{Groups: []string{"readers"}}, repoOf("other", "web", "private"), ActionReadRuns, false, "default-deny"},
		{"maintainer exports", Subject{Groups: []string{"devs"}}, repoOf("acme", "web", "private"), ActionExport, true, "maintainers"},
		{"maintainer cannot audit", Subject{Groups: []string{"devs"}}, repoOf("acme", "web", "private"), ActionAdminAudit, false, "default-deny"},
		{"admin audits any owner", Subject{Groups: []string{"platform"}}, repoOf("zzz", "x", "private"), ActionAdminAudit, true, "admins"},
		{"admin reads infra", Subject{Groups: []string{"platform"}}, repoOf("acme", "infra-core", "private"), ActionReadRuns, true, "admins"},
		{"auditor sees audit only", Subject{Groups: []string{"auditors"}}, repoOf("acme", "web", "public"), ActionAdminAudit, true, "auditors"},
		{"auditor cannot read runs", Subject{Groups: []string{"auditors"}}, repoOf("acme", "web", "public"), ActionReadRuns, false, "default-deny"},
		{"deny beats allow", Subject{Groups: []string{"readers"}}, repoOf("acme", "infra-db", "private"), ActionReadRuns, false, "deny-infra"},
		{"deny glob case insensitive", Subject{Groups: []string{"readers"}}, repoOf("Acme", "INFRA-Db", "private"), ActionReadRuns, false, "deny-infra"},
		{"deny applies to every action", Subject{Groups: []string{"devs"}}, repoOf("acme", "infra-db", "private"), ActionExport, false, "deny-infra"},
		{"contractor public-ci public repo", Subject{Groups: []string{"contractors"}}, repoOf("acme", "site", "public", "public-ci"), ActionReadAnalysis, true, "contractors-public-ci"},
		{"contractor topic case insensitive", Subject{Groups: []string{"contractors"}}, repoOf("acme", "site", "public", "Public-CI"), ActionReadRuns, true, "contractors-public-ci"},
		{"contractor cannot export", Subject{Groups: []string{"contractors"}}, repoOf("acme", "site", "public", "public-ci"), ActionExport, false, "default-deny"},
		{"contractor wrong topic", Subject{Groups: []string{"contractors"}}, repoOf("acme", "site", "public", "web"), ActionReadRuns, false, "default-deny"},
		{"contractor private repo denied even with topic", Subject{Groups: []string{"contractors"}}, repoOf("acme", "site", "private", "public-ci"), ActionReadRuns, false, "deny-private-contractors"},
		{"email domain and claim", Subject{Email: "x@corp.example", Claims: map[string]string{"department": "sre"}}, repoOf("acme", "web", "public"), ActionReadRuns, true, "corp-domain"},
		{"email domain wrong claim", Subject{Email: "x@corp.example", Claims: map[string]string{"department": "hr"}}, repoOf("acme", "web", "public"), ActionReadRuns, false, "default-deny"},
		{"email domain missing claim", Subject{Email: "x@corp.example"}, repoOf("acme", "web", "public"), ActionReadRuns, false, "default-deny"},
		{"lookalike domain", Subject{Email: "x@evilcorp.example", Claims: map[string]string{"department": "eng"}}, repoOf("acme", "web", "public"), ActionReadRuns, false, "default-deny"},
		{"subdomain is not the domain", Subject{Email: "x@a.corp.example", Claims: map[string]string{"department": "eng"}}, repoOf("acme", "web", "public"), ActionReadRuns, false, "default-deny"},
		{"no email", Subject{Email: "", Claims: map[string]string{"department": "eng"}}, repoOf("acme", "web", "public"), ActionReadRuns, false, "default-deny"},
		{"email on private repo", Subject{Email: "x@corp.example", Claims: map[string]string{"department": "eng"}}, repoOf("acme", "web", "private"), ActionReadRuns, false, "default-deny"},
		{"login match", Subject{Login: "DAVE-gh"}, repoOf("z", "tools", "private"), ActionReadRuns, true, "dave-login"},
		{"login other repo", Subject{Login: "dave-gh"}, repoOf("z", "other", "private"), ActionReadRuns, false, "default-deny"},
		{"viewer cannot act on GitHub", Subject{Groups: []string{"readers"}}, repoOf("acme", "web", "private"), ActionActGitHub, false, "default-deny"},
		{"auditor cannot act on GitHub", Subject{Groups: []string{"auditors"}}, repoOf("acme", "web", "private"), ActionActGitHub, false, "default-deny"},
		{"maintainer acts on GitHub", Subject{Groups: []string{"devs"}}, repoOf("acme", "web", "private"), ActionActGitHub, true, "maintainers"},
		{"admin acts on GitHub", Subject{Groups: []string{"platform"}}, repoOf("acme", "web", "private"), ActionActGitHub, true, "admins"},
		{"viewer cannot share a dashboard", Subject{Groups: []string{"readers"}}, system, ActionShareDashboards, false, "default-deny"},
		{"maintainer of one owner cannot share with the whole server", Subject{Groups: []string{"devs"}}, system, ActionShareDashboards, false, "default-deny"},
		{"admin shares a dashboard", Subject{Groups: []string{"platform"}}, system, ActionShareDashboards, true, "admins"},
		{"auditor cannot share a dashboard", Subject{Groups: []string{"auditors"}}, system, ActionShareDashboards, false, "default-deny"},
		{"deny rule blocks acting", Subject{Groups: []string{"devs"}}, repoOf("acme", "infra-db", "private"), ActionActGitHub, false, "deny-infra"},
		{"unknown action", Subject{Groups: []string{"platform"}}, repoOf("acme", "web", "public"), Action("write"), false, "invalid-action"},
		{"empty action", Subject{Groups: []string{"platform"}}, repoOf("acme", "web", "public"), Action(""), false, "invalid-action"},
	}
	for _, tc := range tests {
		d := p.Decide(tc.sub, tc.res, tc.act)
		if d.Allow != tc.want || d.Rule != tc.rule || d.Reason == "" {
			t.Errorf("%s: %+v, want allow=%v rule=%s", tc.name, d, tc.want, tc.rule)
		}
	}
}

func TestDecideNilPolicyDeniesEverything(t *testing.T) {
	t.Parallel()
	var p *Policy
	if d := p.Decide(Subject{Groups: []string{"platform"}}, repoOf("a", "b", "public"), ActionReadRuns); d.Allow || d.Rule != "no-policy" {
		t.Fatalf("nil policy: %+v", d)
	}
}

func TestDecideIsDeterministicAndFirstAllowNamed(t *testing.T) {
	t.Parallel()
	p := mustPolicy(t, `{"version":1,"rules":[
	  {"id":"first","effect":"allow","subject":{"groups":["g"]},"actions":["read_runs"]},
	  {"id":"second","effect":"allow","subject":{"groups":["g"]},"actions":["read_runs"]}]}`)
	for range 20 {
		if d := p.Decide(Subject{Groups: []string{"g"}}, repoOf("a", "b", "public"), ActionReadRuns); !d.Allow || d.Rule != "first" {
			t.Fatalf("decision = %+v", d)
		}
	}
}

func TestDecideIncompleteAttributesFailClosed(t *testing.T) {
	t.Parallel()
	p := mustPolicy(t, tablePolicy)
	unknown := Resource{Owner: "acme", Name: "site", Complete: false}
	contractor := Subject{Groups: []string{"contractors"}}
	if d := p.Decide(contractor, unknown, ActionReadRuns); d.Allow || d.Rule != "deny-private-contractors" {
		t.Fatalf("unknown attributes must trip the deny rule: %+v", d)
	}
	reader := Subject{Groups: []string{"readers"}}
	if d := p.Decide(reader, unknown, ActionReadRuns); !d.Allow || d.Rule != "viewers" {
		t.Fatalf("rules without attribute conditions still apply: %+v", d)
	}
	corp := Subject{Email: "x@corp.example", Claims: map[string]string{"department": "eng"}}
	if d := p.Decide(corp, unknown, ActionReadRuns); d.Allow {
		t.Fatalf("an allow rule on visibility must not match unknown attributes: %+v", d)
	}
}

func TestRolesOfMapsGroups(t *testing.T) {
	t.Parallel()
	p := mustPolicy(t, tablePolicy)
	got := p.RolesOf([]string{"readers", "platform", "x"})
	if strings.Join(got, ",") != "admin,viewer" {
		t.Fatalf("roles = %v", got)
	}
	if len(p.RolesOf(nil)) != 0 {
		t.Fatal("no groups must hold no role")
	}
}

func TestParsePolicyRefusesUnsafeDocuments(t *testing.T) {
	t.Parallel()
	rule := `{"id":"r","effect":"allow","subject":{"groups":["g"]},"actions":["read_runs"]}`
	tests := []struct {
		name, doc, want string
	}{
		{"bad version", `{"version":2,"rules":[` + rule + `]}`, "version"},
		{"no rules", `{"version":1,"rules":[]}`, "rules"},
		{"unknown field", `{"version":1,"rules":[` + rule + `],"extra":1}`, "unknown field"},
		{"unknown role", `{"version":1,"roles":{"root":["g"]},"rules":[` + rule + `]}`, "unknown role"},
		{"duplicate id", `{"version":1,"rules":[` + rule + `,` + rule + `]}`, "duplicate"},
		{"no id", `{"version":1,"rules":[{"effect":"allow","subject":{"groups":["g"]},"actions":["read_runs"]}]}`, "id"},
		{"bad effect", `{"version":1,"rules":[{"id":"r","effect":"permit","subject":{"groups":["g"]},"actions":["read_runs"]}]}`, "effect"},
		{"unknown action", `{"version":1,"rules":[{"id":"r","effect":"allow","subject":{"groups":["g"]},"actions":["delete"]}]}`, "unknown action"},
		{"allow without subject", `{"version":1,"rules":[{"id":"r","effect":"allow","actions":["read_runs"]}]}`, "needs roles"},
		{"allow with only not_groups", `{"version":1,"rules":[{"id":"r","effect":"allow","subject":{"not_groups":["x"]},"actions":["read_runs"]}]}`, "needs roles"},
		{"allow without actions or roles", `{"version":1,"rules":[{"id":"r","effect":"allow","subject":{"groups":["g"]}}]}`, "actions or roles"},
		{"bad glob", `{"version":1,"rules":[{"id":"r","effect":"deny","resource":{"repos":["["]}}]}`, "glob"},
		{"bad visibility", `{"version":1,"rules":[{"id":"r","effect":"deny","resource":{"visibility":["secret"]}}]}`, "visibility"},
		{"rule role unknown", `{"version":1,"rules":[{"id":"r","effect":"allow","subject":{"roles":["boss"]}}]}`, "unknown role"},
		{"not json", `nope`, "policy"},
	}
	for _, tc := range tests {
		_, err := ParsePolicy(strings.NewReader(tc.doc))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want containing %q", tc.name, err, tc.want)
		}
	}
}

func TestParsePolicyNormalizesLinks(t *testing.T) {
	t.Parallel()
	p := mustPolicy(t, `{"version":1,"rules":[{"id":"r","effect":"deny"}],"links":{"Erin@Corp.Example":"Erin-GH"}}`)
	if p.Links["erin@corp.example"] != "erin-gh" {
		t.Fatalf("links = %v", p.Links)
	}
}

func TestLoadPolicyMissingFile(t *testing.T) {
	t.Parallel()
	if _, err := LoadPolicy("/nonexistent/policy.json"); err == nil {
		t.Fatal("missing policy file accepted")
	}
}

func TestDocumentedExamplesParse(t *testing.T) {
	t.Parallel()
	for name, doc := range map[string]string{
		"platform-only infra":   examplePlatformOnlyInfra,
		"contractors read-only": exampleContractors,
		"auditors audit only":   exampleAuditors,
	} {
		p := mustPolicy(t, doc)
		if name == "auditors audit only" {
			if d := p.Decide(Subject{Groups: []string{"auditors"}}, repoOf("acme", "web", "public"), ActionReadRuns); d.Allow {
				t.Errorf("%s: auditor reads runs", name)
			}
			if d := p.Decide(Subject{Groups: []string{"auditors"}}, Resource{Owner: "acme", Complete: true}, ActionAdminAudit); !d.Allow {
				t.Errorf("%s: auditor cannot audit", name)
			}
		}
	}
	p := mustPolicy(t, examplePlatformOnlyInfra)
	if d := p.Decide(Subject{Groups: []string{"platform"}}, repoOf("acme", "infra-db", "private"), ActionReadRuns); !d.Allow {
		t.Errorf("platform denied on infra: %+v", d)
	}
	if d := p.Decide(Subject{Groups: []string{"engineering"}}, repoOf("acme", "infra-db", "private"), ActionReadRuns); d.Allow {
		t.Errorf("engineering allowed on infra: %+v", d)
	}
	if d := p.Decide(Subject{Groups: []string{"engineering"}}, repoOf("acme", "web", "private"), ActionReadRuns); !d.Allow {
		t.Errorf("engineering denied on web: %+v", d)
	}
	c := mustPolicy(t, exampleContractors)
	if d := c.Decide(Subject{Groups: []string{"contractors"}}, repoOf("acme", "site", "public", "public-ci"), ActionExport); d.Allow {
		t.Errorf("contractor exports: %+v", d)
	}
	if d := c.Decide(Subject{Groups: []string{"contractors"}}, repoOf("acme", "site", "public", "public-ci"), ActionReadSamples); !d.Allow {
		t.Errorf("contractor denied on public-ci: %+v", d)
	}
}

const examplePlatformOnlyInfra = `{
  "version": 1,
  "roles": {"maintainer": ["platform", "engineering"]},
  "rules": [
    {"id": "infra-platform-only", "effect": "deny", "subject": {"not_groups": ["platform"]}, "resource": {"repos": ["infra-*", "terraform-*"]}},
    {"id": "engineering", "effect": "allow", "subject": {"roles": ["maintainer"]}, "resource": {"owners": ["acme"]}}
  ]
}`

const exampleContractors = `{
  "version": 1,
  "rules": [
    {"id": "contractors-public-ci", "effect": "allow", "subject": {"groups": ["contractors"]},
     "resource": {"owners": ["acme"], "topics": ["public-ci"]}, "actions": ["read_runs", "read_samples", "read_analysis"]}
  ]
}`

const exampleAuditors = `{
  "version": 1,
  "roles": {"auditor": ["auditors"]},
  "rules": [
    {"id": "audit-only", "effect": "allow", "subject": {"roles": ["auditor"]}, "resource": {"owners": ["acme"]}}
  ]
}`
