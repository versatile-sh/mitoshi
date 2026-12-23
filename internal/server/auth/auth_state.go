package auth

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

type sessionBody struct {
	Groups    []string          `json:"groups,omitempty"`
	Claims    map[string]string `json:"claims,omitempty"`
	Linked    bool              `json:"linked,omitempty"`
	Cap       time.Time         `json:"cap,omitzero"`
	Provider  string            `json:"provider,omitempty"`
	Issuer    string            `json:"issuer,omitempty"`
	Grants    []rbac.Grant      `json:"grants,omitempty"`
	Orgs      []string          `json:"orgs,omitempty"`
	Teams     []string          `json:"teams,omitempty"`
	Since     time.Time         `json:"since"`
	Refreshed time.Time         `json:"refreshed"`
	Gen       uint64            `json:"gen,omitempty"`
	RetryAt   time.Time         `json:"retry_at,omitzero"`
	ACR       string            `json:"acr,omitempty"`
	AMR       []string          `json:"amr,omitempty"`
	AuthAt    time.Time         `json:"auth_at,omitzero"`
}

func (s *Session) record() (state.Session, error) {
	data, err := json.Marshal(sessionBody{
		Groups: s.groups, Claims: s.claims, Linked: s.linked, Cap: s.cap, Provider: s.provider, Grants: s.grants,
		Orgs: s.orgs, Teams: s.teams, Since: s.since, Refreshed: s.refreshed, Gen: s.gen, RetryAt: s.retryAt,
		Issuer: s.issuer, ACR: s.acr, AMR: s.amr, AuthAt: s.authAt,
	})
	if err != nil {
		return state.Session{}, err
	}
	rec := state.Session{
		ID: s.sid, Login: s.login, Sub: s.sub, Email: s.email, Token: s.token, Data: data, Exp: s.exp, Seen: s.seen, Opened: s.since,
	}
	if s.attached {
		rec.Provider, rec.ProviderSID, rec.Hint = s.provider, s.idpSID, s.hint
	}
	return rec, nil
}

func sessionOf(r state.Session) (*Session, error) {
	var b sessionBody
	if err := json.Unmarshal(r.Data, &b); err != nil {
		return nil, err
	}
	return &Session{
		sid: r.ID, login: r.Login, token: r.Token, sub: r.Sub, email: r.Email, groups: b.Groups, claims: b.Claims,
		linked: b.Linked, cap: b.Cap, exp: r.Exp, provider: b.Provider, grants: b.Grants, orgs: b.Orgs, teams: b.Teams,
		since: b.Since, refreshed: b.Refreshed, seen: r.Seen, gen: b.Gen, retryAt: b.RetryAt,
		issuer: b.Issuer, acr: b.ACR, amr: b.AMR, authAt: b.AuthAt, idpSID: r.ProviderSID, hint: r.Hint, attached: r.Provider != "",
	}, nil
}

// SID is the opaque session id.
func (s *Session) SID() string { return s.sid }

// Login is the GitHub login of the session, empty before an identity provider session is linked.
func (s *Session) Login() string { return s.login }

// Token is the GitHub token of the session.
func (s *Session) Token() string { return s.token }

// Person names who signed in, the same at every sign-in: the sign-in method and the subject there, or the login where there is no subject.
func (s *Session) Person() string {
	subject := s.sub
	if subject == "" {
		subject = strings.ToLower(s.login)
	}
	return s.provider + "\x00" + subject
}

// Sub is the identity provider subject of the session.
func (s *Session) Sub() string { return s.sub }

// Email is the identity provider email of the session.
func (s *Session) Email() string { return s.email }

// Groups are the identity provider groups of the session.
func (s *Session) Groups() []string { return s.groups }

// Claims are the allow-listed identity provider claims of the session.
func (s *Session) Claims() map[string]string { return s.claims }

// Grants are the roles the session holds.
func (s *Session) Grants() []rbac.Grant { return s.grants }

// Linked reports whether the session carries a GitHub identity.
func (s *Session) Linked() bool { return s.linked }

// Exp is when the session expires.
func (s *Session) Exp() time.Time { return s.exp }

// NewSession builds a session value from the identity fields; Auth issues the stored ones.
func NewSession(login, token, sub string, linked bool) *Session {
	return &Session{login: login, token: token, sub: sub, linked: linked}
}
