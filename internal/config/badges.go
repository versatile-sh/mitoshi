package config

import (
	"slices"
	"strings"
	"unicode"
)

const (
	maxBadges     = 200
	maxBadgeNames = 20
	maxBadgeName  = 255
)

// Badge opens how the newest browser tests of Repo ended to anybody who has the address, without a login.
// Branches and Workflows are the only names a request may ask about.
type Badge struct {
	Repo      string   `json:"repo"`
	Branches  []string `json:"branches"`
	Workflows []string `json:"workflows"`
}

// BadgeFor returns the badge of repo, or nil when the file does not list exactly that repository.
func (c *Config) BadgeFor(repo string) *Badge {
	if c == nil || !repoName.MatchString(repo) {
		return nil
	}
	for i := range c.Badges {
		if strings.EqualFold(c.Badges[i].Repo, repo) {
			return &c.Badges[i]
		}
	}
	return nil
}

// Names returns the workflow and the branch a request asks about in the spelling of the file, and false when the file does not list one of them.
// An empty name asks about no workflow in particular, or about the default branch.
func (b *Badge) Names(workflow, branch string) (listedWorkflow, listedBranch string, ok bool) {
	if workflow != "" {
		i := slices.IndexFunc(b.Workflows, func(n string) bool { return strings.EqualFold(n, workflow) })
		if i < 0 {
			return "", "", false
		}
		listedWorkflow = b.Workflows[i]
	}
	if branch != "" && !slices.Contains(b.Branches, branch) {
		return "", "", false
	}
	return listedWorkflow, branch, true
}

func (d *decoder) badges(p pair, c *Config) {
	items, ok := d.list(p, "badges")
	if !ok {
		return
	}
	if len(items) > maxBadges {
		d.fail(p.line, "badges holds %d entries, the limit is %d", len(items), maxBadges)
		return
	}
	for _, it := range items {
		f := d.fields(it, "badges", "repo", "branches", "workflows")
		b := Badge{Branches: d.badgeNames(f, "branches"), Workflows: d.badgeNames(f, "workflows")}
		rp, ok := f["repo"]
		if !ok {
			d.fail(it.line, "badges needs repo, the owner/name of the repository")
			continue
		}
		if b.Repo, ok = d.text(rp, "badges repo"); !ok {
			continue
		}
		switch {
		case !repoName.MatchString(b.Repo):
			d.fail(rp.line, "badges: %q must be one repository, as owner/name", b.Repo)
		case c.BadgeFor(b.Repo) != nil:
			d.fail(rp.line, "badges: %q is listed twice", b.Repo)
		default:
			c.Badges = append(c.Badges, b)
		}
	}
}

func (d *decoder) badgeNames(f map[string]pair, key string) []string {
	p, ok := f[key]
	if !ok {
		return []string{}
	}
	names := append([]string{}, d.texts(p, "badges "+key)...)
	if len(names) > maxBadgeNames {
		d.fail(p.line, "badges: %s holds %d names, the limit is %d", key, len(names), maxBadgeNames)
	}
	for _, n := range names {
		if n == "" || len(n) > maxBadgeName || strings.TrimSpace(n) != n || strings.ContainsFunc(n, unicode.IsControl) {
			d.fail(p.line, "badges: %s must hold names of 1 to %d characters", key, maxBadgeName)
			break
		}
	}
	return names
}
