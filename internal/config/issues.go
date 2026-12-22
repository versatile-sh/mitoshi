package config

import (
	"net/url"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

const (
	maxJiraProjects = 50
	maxJiraSite     = 200
)

// Jira is a Jira project offered for the issues about failed tests; Repos limits it to those repositories, and none means every one.
type Jira struct {
	model.JiraProject
	Repos []string
}

// JiraFor returns the first Jira project of the file that is for repo, or nil.
func (c *Config) JiraFor(repo string) *model.JiraProject {
	if c == nil {
		return nil
	}
	for _, j := range c.Jira {
		if notify.Covers(j.Repos, repo) {
			return &j.JiraProject
		}
	}
	return nil
}

func (d *decoder) issues(p pair, c *Config) {
	jp, ok := d.fields(p.val, "issues", "jira")["jira"]
	if !ok {
		return
	}
	items, ok := d.list(jp, "issues.jira")
	if !ok {
		return
	}
	if len(items) > maxJiraProjects {
		d.fail(jp.line, "issues.jira holds %d entries, the limit is %d", len(items), maxJiraProjects)
		return
	}
	for _, it := range items {
		if j, ok := d.jira(it); ok {
			c.Jira = append(c.Jira, j)
		}
	}
}

func (d *decoder) jira(it *node) (Jira, bool) {
	var j Jira
	before := len(d.errs)
	f := d.fields(it, "issues.jira", "site", "project", "issue_type", "repos")
	if sp, ok := f["site"]; !ok {
		d.fail(it.line, "issues.jira needs site, the address of the Jira site")
	} else if v, ok := d.text(sp, "issues.jira site"); ok {
		if j.Site = strings.TrimRight(v, "/"); !jiraSite(j.Site) {
			d.fail(sp.line, "issues.jira site must be the https address of a Jira site, without credentials, query or fragment")
		}
	}
	j.Project = d.jiraNumber(it, f, "project")
	j.IssueType = d.jiraNumber(it, f, "issue_type")
	if fp, ok := f["repos"]; ok {
		if j.Repos = d.texts(fp, "issues.jira repos"); len(j.Repos) == 0 {
			d.fail(fp.line, "issues.jira: repos must list at least one owner/name or owner/*")
		} else if err := notify.CheckRepos(j.Repos); err != nil {
			d.fail(fp.line, "issues.jira: %v", err)
		}
	}
	return j, len(d.errs) == before
}

func (d *decoder) jiraNumber(it *node, f map[string]pair, key string) int {
	p, ok := f[key]
	if !ok {
		d.fail(it.line, "issues.jira needs %s, its number in Jira", key)
		return 0
	}
	v, ok := d.integer(p, "issues.jira "+key)
	if ok && v < 1 {
		d.fail(p.line, "issues.jira %s must be its number in Jira", key)
	}
	return v
}

func jiraSite(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && len(raw) <= maxJiraSite && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && notify.CheckURL(raw) == nil
}
