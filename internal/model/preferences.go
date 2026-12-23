package model

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Limits of one person's preferences document.
const (
	MaxPreferencesBytes = 64 << 10
	MaxFavourites       = 500
)

const maxOwnerLen = 100

var (
	ownerPattern   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)
	repoRefPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
)

// Preferences is what one person keeps in the portal: the organization they work in, their favourite repositories and the boards they made.
type Preferences struct {
	Org        string     `json:"org"`
	Favourites []string   `json:"favourites"`
	Boards     *Boards    `json:"boards,omitempty"`
	UpdatedAt  *time.Time `json:"updated_at,omitempty"`
}

// PreferenceIssue names one field of a preferences document, or of a shared dashboard, that failed validation.
type PreferenceIssue struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// EmptyPreferences is the document of a person who has saved nothing.
func EmptyPreferences() Preferences {
	return Preferences{Favourites: []string{}}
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

// Normalize returns the document cleaned (repeated favourites dropped, nil lists made empty) and every issue found; an issue means the document must not be stored.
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
	out.Boards = p.Boards.normalize(bad)
	if len(issues) == 0 {
		raw, err := json.Marshal(out)
		if err != nil || len(raw) > MaxPreferencesBytes {
			bad("", "the document is larger than %d KiB", MaxPreferencesBytes>>10)
		}
	}
	return out, issues
}
