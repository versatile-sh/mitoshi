package model

import "strings"

// ActorMatch selects the audit and ownership strings one person acted under: exact values and suffix or prefix patterns.
// Matching is case-insensitive; Like uses SQL LIKE syntax with a backslash escape.
type ActorMatch struct {
	Exact []string `json:"exact"`
	Like  []string `json:"like"`
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// ActorsOf builds the match for a person known by login, IDP subject or both; the actor of a session is "sub/login", the subject or the login.
func ActorsOf(login, sub string) ActorMatch {
	login, sub = strings.ToLower(strings.TrimSpace(login)), strings.ToLower(strings.TrimSpace(sub))
	var m ActorMatch
	if login != "" {
		m.Exact = append(m.Exact, login)
		m.Like = append(m.Like, "%/"+likeEscape(login))
	}
	if sub != "" {
		m.Exact = append(m.Exact, sub)
		m.Like = append(m.Like, likeEscape(sub)+"/%")
	}
	return m
}

// Empty reports whether the match selects nothing.
func (m ActorMatch) Empty() bool { return len(m.Exact) == 0 && len(m.Like) == 0 }

// Matches reports whether actor is selected by m.
func (m ActorMatch) Matches(actor string) bool {
	a := strings.ToLower(actor)
	for _, e := range m.Exact {
		if a == e {
			return true
		}
	}
	for _, l := range m.Like {
		switch {
		case strings.HasPrefix(l, "%/"):
			if strings.HasSuffix(a, "/"+unescapeLike(l[2:])) {
				return true
			}
		case strings.HasSuffix(l, "/%"):
			if strings.HasPrefix(a, unescapeLike(l[:len(l)-2])+"/") {
				return true
			}
		}
	}
	return false
}

func unescapeLike(s string) string {
	return strings.NewReplacer(`\\`, `\`, `\%`, `%`, `\_`, `_`).Replace(s)
}
