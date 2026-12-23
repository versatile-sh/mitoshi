// Package accessapi serves the admin access API: users, bindings, resolve, revoke and the links to GitHub accounts.
package accessapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"log/slog"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

const (
	maxAccessBody   = 1 << 20
	maxResolveItems = 100
)

// Handlers serves the admin access API.
type Handlers struct {
	G        *guard.Guard
	sessions *auth.Handlers
	auth     *auth.Auth
	policy   *rbac.Policy
	repos    httpx.Allowlist
	metrics  *obs.Metrics
	log      *slog.Logger
}

// Config carries what the access handlers read from the composition root.
type Config struct {
	Guard    *guard.Guard
	Sessions *auth.Handlers
	Auth     *auth.Auth
	Policy   *rbac.Policy
	Repos    httpx.Allowlist
	Metrics  *obs.Metrics
	Log      *slog.Logger
}

// New builds Handlers from cfg.
func New(cfg Config) *Handlers {
	return &Handlers{G: cfg.Guard, sessions: cfg.Sessions, auth: cfg.Auth, policy: cfg.Policy, repos: cfg.Repos, metrics: cfg.Metrics, log: cfg.Log}
}

type accessPolicy struct {
	Roles map[string][]rbac.Action `json:"roles"`
	Rules []rbac.Rule              `json:"rules"`
}

// AccessDoc is the admin access document.
type AccessDoc struct {
	Providers  []auth.ProviderInfo `json:"providers"`
	Bindings   []rbac.Binding      `json:"bindings"`
	Users      []auth.AccessUser   `json:"users"`
	Policy     *accessPolicy       `json:"policy,omitempty"`
	RoleNames  []string            `json:"role_names"`
	Editable   bool                `json:"editable"`
	Persistent bool                `json:"persistent"`
	Version    int                 `json:"version"`
	AppReads   bool                `json:"app_reads"`
}

type resolveDecision struct {
	Action rbac.Action `json:"action"`
	Allow  bool        `json:"allow"`
	Rule   string      `json:"rule"`
}

// ResolveDoc is the answer of the access resolver.
type ResolveDoc struct {
	Provider  string            `json:"provider"`
	Grants    []rbac.Grant      `json:"grants"`
	Roles     []string          `json:"roles"`
	Access    bool              `json:"access"`
	Repo      string            `json:"repo,omitempty"`
	Decisions []resolveDecision `json:"decisions,omitempty"`
	Note      string            `json:"note"`

	WithoutGitHub bool `json:"without_github,omitempty"`
}

// Mount registers the access routes in their fixed order, device flow last.
func (s *Handlers) Mount(mux httpx.Router) {
	mux.HandleFunc("GET /api/auth/providers", s.handleProviders)
	mux.HandleFunc("GET /api/admin/access", s.handleAccess)
	mux.HandleFunc("GET /api/admin/access/resolve", s.handleAccessResolve)
	mux.HandleFunc("PUT /api/admin/access/bindings", s.handleBindingsPut)
	mux.HandleFunc("POST /api/admin/access/revoke", s.handleAccessRevoke)
	mux.HandleFunc("GET /api/admin/access/links", s.handleLinks)
	mux.HandleFunc("POST /api/admin/access/release", s.handleRelease)
	if s.auth.Device != nil && s.auth.GitHubLoginAllowed() {
		mux.HandleFunc("POST /auth/device/start", s.sessions.DeviceStart)
		mux.HandleFunc("POST /auth/device/poll", s.sessions.DevicePoll)
	}
}

func (s *Handlers) handleProviders(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, s.auth.PublicProviders())
}

func (s *Handlers) adminAccess(w http.ResponseWriter, r *http.Request) (*auth.Session, bool) {
	sess, ok := s.sessions.LiveSession(r)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
		return nil, false
	}
	if s.policy == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return nil, false
	}
	user := s.G.UserOf(sess)
	d := s.G.SystemDecision(user, rbac.ActionAdminAccess)
	if d.Allow {
		return sess, true
	}
	s.G.AuditDecision(r.Context(), user, rbac.ActionAdminAccess, r.URL.Path, d)
	httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	return nil, false
}

func (s *Handlers) accessDoc() AccessDoc {
	a := s.auth
	doc := AccessDoc{Providers: a.PublicProviders(), Users: a.Users(), RoleNames: []string{"viewer", "maintainer", "admin", "auditor"}, AppReads: a.AppReader != nil}
	doc.Bindings = []rbac.Binding{}
	if a.Bindings != nil {
		doc.Bindings = a.Bindings.List()
		doc.Editable = true
		doc.Persistent = a.Bindings.Persistent()
		doc.Version = a.Bindings.Version()
	}
	if p := s.policy; p != nil {
		roles := map[string][]rbac.Action{}
		for name, actions := range rbac.RoleActions {
			roles[name] = actions
		}
		doc.Policy = &accessPolicy{Roles: roles, Rules: p.Rules}
	}
	return doc
}

func (s *Handlers) handleAccess(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.adminAccess(w, r); !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s.accessDoc())
}

func queryList(r *http.Request, name string) []string {
	var out []string
	for _, raw := range r.URL.Query()[name] {
		for _, v := range strings.Split(raw, ",") {
			if v = strings.TrimSpace(v); v != "" && len(out) < maxResolveItems && len(v) <= core.MaxClaimLen {
				out = append(out, v)
			}
		}
	}
	return out
}

func (s *Handlers) handleAccessResolve(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.adminAccess(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	p := rbac.Principal{
		Provider: q.Get("provider"), Login: strings.TrimSpace(q.Get("login")),
		Email: strings.ToLower(strings.TrimSpace(q.Get("email"))), EmailVerified: q.Get("email_verified") == "true",
		Groups: queryList(r, "group"), Orgs: rbac.LowerAll(queryList(r, "org")), Teams: rbac.LowerAll(queryList(r, "team")),
	}
	if !rbac.ProviderID.MatchString(p.Provider) || len(p.Login) > core.MaxClaimLen || len(p.Email) > core.MaxClaimLen {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid principal")
		return
	}
	var bindings []rbac.Binding
	if s.auth.Bindings != nil {
		bindings = s.auth.Bindings.List()
	}
	doc := ResolveDoc{
		Provider: p.Provider, Grants: rbac.ResolveBindings(bindings, p),
		Note: "Bindings and policy only. GitHub still decides per request whether the person can read each repository.",
	}
	if doc.Grants == nil {
		doc.Grants = []rbac.Grant{}
	}
	doc.Roles = rbac.RoleSummary(doc.Grants)
	if doc.Roles == nil {
		doc.Roles = []string{}
	}
	doc.Access = len(doc.Grants) > 0
	if repo := q.Get("repo"); repo != "" {
		if !httpx.ValidRepo(repo) {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid repo")
			return
		}
		owner, name, _ := strings.Cut(repo, "/")
		subj := rbac.Subject{Login: p.Login, Groups: p.Groups, Grants: doc.Grants}
		if p.EmailVerified {
			subj.Email = p.Email
		}
		doc.Repo = repo
		if by := rbac.OpenedBy(doc.Grants, owner, name); by != "" && p.Login == "" {
			subj.WithoutGitHub, doc.WithoutGitHub = true, true
			doc.Note = "Without a GitHub account this person reads the repository through the GitHub App, opened by " + by + "."
		}
		for _, act := range []rbac.Action{rbac.ActionReadRuns, rbac.ActionReadSamples, rbac.ActionReadAnalysis, rbac.ActionExport} {
			d := s.policy.Decide(subj, rbac.Resource{Owner: strings.ToLower(owner), Name: name}, act)
			doc.Decisions = append(doc.Decisions, resolveDecision{Action: act, Allow: d.Allow, Rule: d.Rule})
		}
	}
	s.G.Audit(r.Context(), auth.ActorOf(s.G.UserOf(sess)), "access.resolve", p.Provider, "login="+strconv.Quote(p.Login))
	httpx.WriteJSON(w, http.StatusOK, doc)
}

func (s *Handlers) handleBindingsPut(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.adminAccess(w, r)
	if !ok {
		return
	}
	if !s.sessions.CSRFOK(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
		return
	}
	a := s.auth
	if a.Bindings == nil {
		httpx.WriteProblem(w, r, http.StatusConflict, "bindings are not enabled on this server")
		return
	}
	var body struct {
		Bindings        []rbac.Binding `json:"bindings"`
		ExpectedVersion *int           `json:"expected_version"`
	}
	if !httpx.DecodeJSON(w, r, maxAccessBody, true, &body, "invalid body") {
		return
	}
	known := a.PublicProviders()
	for i, b := range body.Bindings {
		if !slices.ContainsFunc(known, func(p auth.ProviderInfo) bool { return p.ID == b.Provider }) {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "binding "+strconv.Itoa(i+1)+": unknown provider")
			return
		}
	}
	if err := rbac.ValidateBindings(body.Bindings); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, err.Error())
		return
	}
	if hasRole(sess.Grants(), "admin") && !hasRole(rbac.ResolveBindings(body.Bindings, a.Principal(sess)), "admin") {
		httpx.WriteProblem(w, r, http.StatusConflict, "this change would remove your own admin binding")
		return
	}
	expected := -1
	if body.ExpectedVersion != nil {
		expected = *body.ExpectedVersion
	}
	prior := a.Bindings.List()
	actor := auth.ActorOf(s.G.UserOf(sess))
	if status, why := s.openingsRefused(r, sess, prior, body.Bindings); status != 0 {
		s.G.Denied(r, actor, "access.bindings.refused", "", "reason=without_github")
		httpx.WriteProblem(w, r, status, why)
		return
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	_, err := a.Bindings.Edit(ctx, body.Bindings, expected, actor, func(before, after settings.Record) error {
		detail := "before=" + strconv.Itoa(len(prior)) + " after=" + strconv.Itoa(len(body.Bindings)) +
			" before_digest=" + httpx.DigestOf(prior) + " after_digest=" + httpx.DigestOf(body.Bindings) +
			" persisted=" + strconv.FormatBool(a.Bindings.Persistent()) + " version=" + strconv.Itoa(after.Version)
		if s.G.Err(r.Context(), actor, "access.bindings.replace", "", detail) != nil {
			return guard.ErrAuditFailed
		}
		return nil
	})
	switch {
	case errors.Is(err, guard.ErrAuditFailed):
		s.metrics.AuditFailed.Add(1)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the change could not be recorded in the audit log")
		return
	case errors.Is(err, settings.ErrConflict):
		httpx.WriteProblem(w, r, http.StatusConflict, "the bindings were changed by someone else; reload and try again")
		return
	case err != nil:
		s.log.Warn("bindings not saved", "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "bindings could not be saved")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s.accessDoc())
}

func hasRole(grants []rbac.Grant, role string) bool {
	return slices.ContainsFunc(grants, func(g rbac.Grant) bool { return g.Role == role })
}

func (s *Handlers) handleAccessRevoke(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.adminAccess(w, r)
	if !ok {
		return
	}
	if !s.sessions.CSRFOK(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
		return
	}
	var body struct {
		Login string `json:"login"`
		Sub   string `json:"sub"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<12))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil || (body.Login == "") == (body.Sub == "") {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "send exactly one of login or sub")
		return
	}
	n, target := 0, body.Login
	if body.Sub != "" {
		n, target = s.auth.RevokeSubject(body.Sub), body.Sub
	} else {
		n = s.auth.RevokeLogin(body.Login)
	}
	if !s.G.Required(w, r, r.Context(), auth.ActorOf(s.G.UserOf(sess)), "access.revoke", target, "sessions="+strconv.Itoa(n)) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]int{"revoked": n})
}
