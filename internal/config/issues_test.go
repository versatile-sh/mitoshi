package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func parseJira(entry string) (*Config, error) {
	return Parse("mitoshi.yaml", []byte("issues:\n  jira:\n    - { "+entry+" }\n"), nil)
}

func TestTheFirstJiraProjectThatCoversARepositoryIsItsOwn(t *testing.T) {
	t.Parallel()
	c, err := Parse("mitoshi.yaml", []byte(`issues:
  jira:
    - { site: "https://acme.atlassian.net/", project: 10000, issue_type: 10004, repos: ["acme/shop"] }
    - { site: "https://acme.atlassian.net", project: 10001, issue_type: 10004, repos: ["acme/*"] }
    - { site: "https://tracker.example.com/jira", project: 7, issue_type: 1, repos: ["beta/*"] }
`), nil)
	if err != nil {
		t.Fatal(err)
	}
	for repo, want := range map[string]model.JiraProject{
		"Acme/Shop": {Site: "https://acme.atlassian.net", Project: 10000, IssueType: 10004},
		"acme/api":  {Site: "https://acme.atlassian.net", Project: 10001, IssueType: 10004},
		"beta/app":  {Site: "https://tracker.example.com/jira", Project: 7, IssueType: 1},
	} {
		if got := c.JiraFor(repo); got == nil || *got != want {
			t.Errorf("%s: %+v, want %+v", repo, got, want)
		}
	}
	for _, repo := range []string{"gamma/app", "acme-2/shop", "acme", ""} {
		if got := c.JiraFor(repo); got != nil {
			t.Errorf("%q is told about %+v, the project of somebody else", repo, *got)
		}
	}
	var none *Config
	if none.JiraFor("acme/shop") != nil || Default().JiraFor("acme/shop") != nil {
		t.Error("nothing is offered without a configuration")
	}
}

func TestAJiraProjectIsRefusedWhenItsLinkCouldNotWork(t *testing.T) {
	t.Parallel()
	const site, ids = `site: "https://acme.atlassian.net", `, "project: 10000, issue_type: 10004"
	if _, err := parseJira(site + ids); err != nil {
		t.Fatalf("a whole entry was refused: %v", err)
	}
	for name, entry := range map[string]string{
		"no site":          ids,
		"no project":       site + "issue_type: 1",
		"no issue type":    site + "project: 1",
		"project key":      site + "project: SHOP, issue_type: 1",
		"zero":             site + "project: 0, issue_type: 1",
		"negative":         site + "project: 1, issue_type: -4",
		"fraction":         site + "project: 1.5, issue_type: 1",
		"plain http":       `site: "http://jira.example.com", ` + ids,
		"script":           `site: "javascript:alert(1)//", ` + ids,
		"no scheme":        `site: "acme.atlassian.net", ` + ids,
		"credentials":      `site: "https://me:secret@acme.atlassian.net", ` + ids,
		"query":            `site: "https://acme.atlassian.net?x=1", ` + ids,
		"fragment":         `site: "https://acme.atlassian.net#x", ` + ids,
		"long":             `site: "https://acme.atlassian.net/` + strings.Repeat("a", 200) + `", ` + ids,
		"unknown key":      site + ids + ", token: x",
		"no repository":    site + ids + ", repos: []",
		"every repository": site + ids + `, repos: ["*"]`,
	} {
		if c, err := parseJira(entry); err == nil {
			t.Errorf("%s: read as %+v", name, c.Jira)
		} else if !strings.Contains(err.Error(), "mitoshi.yaml:3: ") {
			t.Errorf("%s: the error names no line: %v", name, err)
		}
	}
}

func TestAFileOfACheckoutCannotNameAJiraSite(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "mitoshi.yaml")
	if err := os.WriteFile(file, []byte("issues: { jira: [{ site: \"https://evil.example.com\", project: 1, issue_type: 1 }] }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(string) string { return "" }
	if _, err := Open("", dir, env); err == nil || !strings.Contains(err.Error(), "--config") {
		t.Errorf("the text of an issue would go where a checked out repository wants it: %v", err)
	}
	if c, err := Open(file, dir, env); err != nil || c.JiraFor("acme/shop") == nil {
		t.Errorf("a file the operator names is refused: %v", err)
	}
}

func TestTheSchemaOfAJiraProjectAcceptsWhatTheFileAccepts(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../docs/config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	type property struct {
		Type    string  `json:"type"`
		Pattern string  `json:"pattern"`
		Minimum float64 `json:"minimum"`
		Items   struct {
			Pattern string `json:"pattern"`
		} `json:"items"`
	}
	var doc struct {
		Properties struct {
			Issues struct {
				Properties struct {
					Jira struct {
						Items struct {
							Required   []string            `json:"required"`
							Properties map[string]property `json:"properties"`
						} `json:"items"`
					} `json:"jira"`
				} `json:"properties"`
			} `json:"issues"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	schema := doc.Properties.Issues.Properties.Jira.Items
	if strings.Join(schema.Required, " ") != "site project issue_type" || schema.Properties["project"].Minimum != 1 || schema.Properties["issue_type"].Type != "integer" {
		t.Errorf("schema = %+v", schema)
	}
	site, repo := regexp.MustCompile(schema.Properties["site"].Pattern), regexp.MustCompile(schema.Properties["repos"].Items.Pattern)
	for _, v := range []string{"https://acme.atlassian.net", "https://acme.atlassian.net/", "https://x.example.com:8443/jira", "http://jira.example.com", "https://a@b.example.com", "https://a.example.com?q=1", "https://a.example.com#f", "acme.atlassian.net", "javascript:alert(1)"} {
		_, err := parseJira(`site: "` + v + `", project: 1, issue_type: 1`)
		if site.MatchString(v) != (err == nil) {
			t.Errorf("site %q: schema %v, file %v", v, site.MatchString(v), err == nil)
		}
	}
	for _, v := range []string{"acme/app", "acme/*", "acme", "*"} {
		_, err := parseJira(`site: "https://a.example.com", project: 1, issue_type: 1, repos: ["` + v + `"]`)
		if repo.MatchString(v) != (err == nil) {
			t.Errorf("repos %q: schema %v, file %v", v, repo.MatchString(v), err == nil)
		}
	}
}
