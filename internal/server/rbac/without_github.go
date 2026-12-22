package rbac

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

// RuleWithoutGitHub is the rule a refusal names when only a GitHub account could lift it.
const RuleWithoutGitHub = "without-github"

const (
	roleViewer  = "viewer"
	roleAuditor = "auditor"
	githubID    = "github"
)

func (b Binding) validateWithoutGitHub() error {
	switch {
	case !b.WithoutGitHub:
		return nil
	case b.Provider == githubID || b.GitHubTeam != "" || b.GitHubOrg != "":
		return errors.New("binding: without_github is for a group or an email_domain of a company provider")
	case b.Role == roleAuditor && len(b.Repos) == 0:
		return nil
	case b.Role == roleAuditor:
		return errors.New("binding: an auditor without_github reads the audit log and no repository; leave repos out")
	case b.Role != roleViewer:
		return errors.New("binding: without_github gives the role viewer or auditor and no other")
	case len(b.Repos) == 0:
		return errors.New("binding: without_github needs repos, each repository by its full name")
	}
	for _, r := range b.Repos {
		if !httpx.ValidRepo(r) {
			return fmt.Errorf("binding: without_github opens repositories by their full name; %q is not owner/name", r)
		}
	}
	return nil
}

// Opens reports whether the grant lets a person without a GitHub account read owner/name; only a repository that it names in full counts.
func (g Grant) Opens(owner, name string) bool {
	return g.WithoutGitHub && g.Role == roleViewer && slices.ContainsFunc(g.Repos, func(r string) bool {
		return strings.EqualFold(r, owner+"/"+name)
	})
}

func (g Grant) opensAudit() bool { return g.WithoutGitHub && g.Role == roleAuditor }

func (g Grant) needsGitHub() bool { return !g.WithoutGitHub }

// OnlyWithoutGitHub returns the grants that hold for a person who has no GitHub account.
func OnlyWithoutGitHub(grants []Grant) []Grant {
	return slices.DeleteFunc(slices.Clone(grants), Grant.needsGitHub)
}

// OpenedRepos lists the repositories that grants open to a person without a GitHub account, each one once.
func OpenedRepos(grants []Grant) []string {
	var out []string
	for _, g := range OnlyWithoutGitHub(grants) {
		for _, r := range g.Repos {
			if !slices.ContainsFunc(out, func(have string) bool { return strings.EqualFold(have, r) }) {
				out = append(out, r)
			}
		}
	}
	return out
}

// OpenedBy is the source of the first grant that opens owner/name without a GitHub account, or empty.
func OpenedBy(grants []Grant, owner, name string) string {
	i := slices.IndexFunc(grants, func(g Grant) bool { return g.Opens(owner, name) })
	if i < 0 {
		return ""
	}
	return grants[i].Source
}

func (s Subject) reaches(r Resource, a Action) bool {
	switch a {
	case ActionReadRuns, ActionReadSamples, ActionReadAnalysis:
		return slices.ContainsFunc(s.Grants, func(g Grant) bool { return g.Opens(r.Owner, r.Name) })
	case ActionAdminAudit:
		return slices.ContainsFunc(s.Grants, Grant.opensAudit)
	}
	return false
}
