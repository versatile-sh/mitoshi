package model

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits of one person's preferences document.
const (
	MaxPreferencesBytes  = 64 << 10
	MaxFavourites        = 500
	MaxCategories        = 64
	MaxCategoriesPerOrg  = 24
	MaxReposPerCategory  = 300
	MaxCategoryNameRunes = 40
)

const maxOwnerLen = 100

var (
	ownerPattern      = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)
	repoRefPattern    = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	categoryIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	iconNamePattern   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,23}$`)
)

// Category is a personal group of the repositories of one organization, shown as an icon in the workspace rail.
type Category struct {
	ID    string   `json:"id"`
	Org   string   `json:"org"`
	Name  string   `json:"name"`
	Icon  string   `json:"icon"`
	Repos []string `json:"repos"`
}

// Preferences is what one person keeps in the portal: the organization they work in, their favourite repositories and their own categories.
type Preferences struct {
	Org        string     `json:"org"`
	Favourites []string   `json:"favourites"`
	Categories []Category `json:"categories"`
	UpdatedAt  *time.Time `json:"updated_at,omitempty"`
}

// PreferenceIssue names one field of a preferences document that failed validation.
type PreferenceIssue struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// EmptyPreferences is the document of a person who has saved nothing.
func EmptyPreferences() Preferences {
	return Preferences{Favourites: []string{}, Categories: []Category{}}
}

func validOwner(s string) bool {
	return ownerPattern.MatchString(s) && s != "." && s != ".."
}

func validRepoRef(s string) bool {
	if len(s) > 2*maxOwnerLen+1 || !repoRefPattern.MatchString(s) {
		return false
	}
	owner, name, _ := strings.Cut(s, "/")
	return validOwner(owner) && name != "." && name != ".."
}

func ownerOfRepo(repo string) string {
	owner, _, _ := strings.Cut(repo, "/")
	return strings.ToLower(owner)
}

func cleanName(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func hasControl(s string) bool {
	return strings.IndexFunc(s, unicode.IsControl) >= 0
}

func dedupeRepos(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, r := range in {
		k := strings.ToLower(r)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, r)
	}
	return out
}

// Normalize returns the document cleaned (names trimmed, repeated repositories dropped, nil lists made empty) and every issue found; an issue means the document must not be stored.
func (p Preferences) Normalize() (Preferences, []PreferenceIssue) {
	var issues []PreferenceIssue
	bad := func(field, format string, args ...any) {
		issues = append(issues, PreferenceIssue{Field: field, Message: fmt.Sprintf(format, args...)})
	}
	out := EmptyPreferences()
	if p.Org != "" && !validOwner(p.Org) {
		bad("org", "must be an organization name or empty")
	} else {
		out.Org = p.Org
	}
	out.Favourites = dedupeRepos(p.Favourites)
	if len(out.Favourites) > MaxFavourites {
		bad("favourites", "at most %d favourites", MaxFavourites)
	}
	for i, r := range out.Favourites {
		if !validRepoRef(r) {
			bad(fmt.Sprintf("favourites[%d]", i), "must be a repository as owner/name")
		}
	}
	if len(p.Categories) > MaxCategories {
		bad("categories", "at most %d categories", MaxCategories)
	}
	ids := map[string]struct{}{}
	names := map[string]struct{}{}
	perOrg := map[string]int{}
	for i, c := range p.Categories {
		field := fmt.Sprintf("categories[%d]", i)
		c.Name = cleanName(c.Name)
		okOrg := validOwner(c.Org)
		if !okOrg {
			bad(field+".org", "must be an organization name")
		}
		if !categoryIDPattern.MatchString(c.ID) {
			bad(field+".id", "must be 1 to 32 letters, digits, dash or underscore")
		} else if _, dup := ids[c.ID]; dup {
			bad(field+".id", "must be unique")
		}
		ids[c.ID] = struct{}{}
		switch n := utf8.RuneCountInString(c.Name); {
		case n == 0:
			bad(field+".name", "must not be empty")
		case n > MaxCategoryNameRunes:
			bad(field+".name", "at most %d characters", MaxCategoryNameRunes)
		case hasControl(c.Name) || !utf8.ValidString(c.Name):
			bad(field+".name", "must be plain text")
		default:
			key := strings.ToLower(c.Org) + "\x00" + strings.ToLower(c.Name)
			if _, dup := names[key]; dup {
				bad(field+".name", "another category of this organization has this name")
			}
			names[key] = struct{}{}
		}
		if !iconNamePattern.MatchString(c.Icon) {
			bad(field+".icon", "must be an icon name")
		}
		if okOrg {
			perOrg[strings.ToLower(c.Org)]++
			if perOrg[strings.ToLower(c.Org)] > MaxCategoriesPerOrg {
				bad(field, "at most %d categories per organization", MaxCategoriesPerOrg)
			}
		}
		c.Repos = dedupeRepos(c.Repos)
		if len(c.Repos) > MaxReposPerCategory {
			bad(field+".repos", "at most %d repositories", MaxReposPerCategory)
		}
		for j, r := range c.Repos {
			switch {
			case !validRepoRef(r):
				bad(fmt.Sprintf("%s.repos[%d]", field, j), "must be a repository as owner/name")
			case okOrg && ownerOfRepo(r) != strings.ToLower(c.Org):
				bad(fmt.Sprintf("%s.repos[%d]", field, j), "must belong to the category's organization")
			}
		}
		out.Categories = append(out.Categories, c)
	}
	if len(issues) == 0 {
		raw, err := json.Marshal(out)
		if err != nil || len(raw) > MaxPreferencesBytes {
			bad("", "the document is larger than %d KiB", MaxPreferencesBytes>>10)
		}
	}
	return out, issues
}
