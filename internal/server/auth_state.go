package server

import (
	"encoding/json"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
)

type sessionBody struct {
	Groups    []string          `json:"groups,omitempty"`
	Claims    map[string]string `json:"claims,omitempty"`
	Linked    bool              `json:"linked,omitempty"`
	Cap       time.Time         `json:"cap,omitzero"`
	Provider  string            `json:"provider,omitempty"`
	Grants    []Grant           `json:"grants,omitempty"`
	Orgs      []string          `json:"orgs,omitempty"`
	Teams     []string          `json:"teams,omitempty"`
	Since     time.Time         `json:"since"`
	Refreshed time.Time         `json:"refreshed"`
	Gen       uint64            `json:"gen,omitempty"`
	RetryAt   time.Time         `json:"retry_at,omitzero"`
}

func (s *session) record() (state.Session, error) {
	data, err := json.Marshal(sessionBody{
		Groups: s.groups, Claims: s.claims, Linked: s.linked, Cap: s.cap, Provider: s.provider, Grants: s.grants,
		Orgs: s.orgs, Teams: s.teams, Since: s.since, Refreshed: s.refreshed, Gen: s.gen, RetryAt: s.retryAt,
	})
	if err != nil {
		return state.Session{}, err
	}
	return state.Session{
		ID: s.sid, Login: s.login, Sub: s.sub, Email: s.email, Token: s.token, Data: data, Exp: s.exp, Seen: s.seen,
	}, nil
}

func sessionOf(r state.Session) (*session, error) {
	var b sessionBody
	if err := json.Unmarshal(r.Data, &b); err != nil {
		return nil, err
	}
	return &session{
		sid: r.ID, login: r.Login, token: r.Token, sub: r.Sub, email: r.Email, groups: b.Groups, claims: b.Claims,
		linked: b.Linked, cap: b.Cap, exp: r.Exp, provider: b.Provider, grants: b.Grants, orgs: b.Orgs, teams: b.Teams,
		since: b.Since, refreshed: b.Refreshed, seen: r.Seen, gen: b.Gen, retryAt: b.RetryAt,
	}, nil
}
