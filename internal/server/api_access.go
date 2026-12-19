package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

const (
	maxAccessBody   = 1 << 20
	maxResolveItems = 100
)

type accessPolicy struct {
	Roles map[string][]Action `json:"roles"`
	Rules []Rule              `json:"rules"`
}

type accessDoc struct {
	Providers  []auth.ProviderInfo `json:"providers"`
	Bindings   []Binding           `json:"bindings"`
	Users      []auth.AccessUser   `json:"users"`
	Policy     *accessPolicy       `json:"policy,omitempty"`
	RoleNames  []string            `json:"role_names"`
	Editable   bool                `json:"editable"`
	Persistent bool                `json:"persistent"`
	Version    int                 `json:"version"`
}

type resolveDecision struct {
	Action Action `json:"action"`
	Allow  bool   `json:"allow"`
	Rule   string `json:"rule"`
}

type resolveDoc struct {
	Provider  string            `json:"provider"`
	Grants    []Grant           `json:"grants"`
	Roles     []string          `json:"roles"`
	Access    bool              `json:"access"`
	Repo      string            `json:"repo,omitempty"`
	Decisions []resolveDecision `json:"decisions,omitempty"`
	Note      string            `json:"note"`
}

func (s *Server) mountAccess(mux httpx.Router) {
	mux.HandleFunc("GET /api/auth/providers", s.handleProviders)
	mux.HandleFunc("GET /api/admin/access", s.handleAccess)
	mux.HandleFunc("GET /api/admin/access/resolve", s.handleAccessResolve)
	mux.HandleFunc("PUT /api/admin/access/bindings", s.handleBindingsPut)
	mux.HandleFunc("POST /api/admin/access/revoke", s.handleAccessRevoke)
	if s.opt.Auth.Device != nil && s.opt.Auth.GitHubLoginAllowed() {
		mux.HandleFunc("POST /auth/device/start", s.authH.DeviceStart)
		mux.HandleFunc("POST /auth/device/poll", s.authH.DevicePoll)
	}
}

func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, s.opt.Auth.PublicProviders())
}

func (s *Server) adminAccess(w http.ResponseWriter, r *http.Request) (*session, bool) {
	sess, ok := s.liveSession(r)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
		return nil, false
	}
	if s.opt.Policy == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return nil, false
	}
	user := s.userOf(sess)
	d := s.systemDecision(user, ActionAdminAccess)
	if d.Allow {
		return sess, true
	}
	s.auditDecision(r.Context(), user, ActionAdminAccess, r.URL.Path, d)
	httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	return nil, false
}

func (s *Server) accessDoc() accessDoc {
	a := s.opt.Auth
	doc := accessDoc{Providers: a.PublicProviders(), Users: a.Users(), RoleNames: []string{"viewer", "maintainer", "admin", "auditor"}}
	doc.Bindings = []Binding{}
	if a.Bindings != nil {
		doc.Bindings = a.Bindings.List()
		doc.Editable = true
		doc.Persistent = a.Bindings.Persistent()
		doc.Version = a.Bindings.Version()
	}
	if p := s.opt.Policy; p != nil {
		roles := map[string][]Action{}
		for name, actions := range roleActions {
			roles[name] = actions
		}
		doc.Policy = &accessPolicy{Roles: roles, Rules: p.Rules}
	}
	return doc
}

func (s *Server) handleAccess(w http.ResponseWriter, r *http.Request) {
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

func (s *Server) handleAccessResolve(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.adminAccess(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	p := Principal{
		Provider: q.Get("provider"), Login: strings.TrimSpace(q.Get("login")),
		Email: strings.ToLower(strings.TrimSpace(q.Get("email"))), EmailVerified: q.Get("email_verified") == "true",
		Groups: queryList(r, "group"), Orgs: lowerAll(queryList(r, "org")), Teams: lowerAll(queryList(r, "team")),
	}
	if !providerID.MatchString(p.Provider) || len(p.Login) > core.MaxClaimLen || len(p.Email) > core.MaxClaimLen {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid principal")
		return
	}
	var bindings []Binding
	if s.opt.Auth.Bindings != nil {
		bindings = s.opt.Auth.Bindings.List()
	}
	doc := resolveDoc{
		Provider: p.Provider, Grants: ResolveBindings(bindings, p),
		Note: "Bindings and policy only. GitHub still decides per request whether the person can read each repository.",
	}
	if doc.Grants == nil {
		doc.Grants = []Grant{}
	}
	doc.Roles = RoleSummary(doc.Grants)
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
		subj := Subject{Login: p.Login, Groups: p.Groups, Grants: doc.Grants}
		if p.EmailVerified {
			subj.Email = p.Email
		}
		doc.Repo = repo
		for _, act := range []Action{ActionReadRuns, ActionReadSamples, ActionReadAnalysis, ActionExport} {
			d := s.opt.Policy.Decide(subj, Resource{Owner: strings.ToLower(owner), Name: name}, act)
			doc.Decisions = append(doc.Decisions, resolveDecision{Action: act, Allow: d.Allow, Rule: d.Rule})
		}
	}
	s.audit(r.Context(), auth.ActorOf(s.userOf(sess)), "access.resolve", p.Provider, "login="+strconv.Quote(p.Login))
	httpx.WriteJSON(w, http.StatusOK, doc)
}

func (s *Server) handleBindingsPut(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.adminAccess(w, r)
	if !ok {
		return
	}
	if !s.csrfOK(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
		return
	}
	a := s.opt.Auth
	if a.Bindings == nil {
		httpx.WriteProblem(w, r, http.StatusConflict, "bindings are not enabled on this server")
		return
	}
	var body struct {
		Bindings        []Binding `json:"bindings"`
		ExpectedVersion *int      `json:"expected_version"`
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
	if err := validateBindings(body.Bindings); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, err.Error())
		return
	}
	if hasRole(sess.Grants(), "admin") && !hasRole(ResolveBindings(body.Bindings, a.Principal(sess)), "admin") {
		httpx.WriteProblem(w, r, http.StatusConflict, "this change would remove your own admin binding")
		return
	}
	expected := -1
	if body.ExpectedVersion != nil {
		expected = *body.ExpectedVersion
	}
	prior := a.Bindings.List()
	actor := auth.ActorOf(s.userOf(sess))
	_, err := a.Bindings.Edit(context.WithoutCancel(r.Context()), body.Bindings, expected, actor, func(before, after settings.Record) error {
		detail := "before=" + strconv.Itoa(len(prior)) + " after=" + strconv.Itoa(len(body.Bindings)) +
			" before_digest=" + httpx.DigestOf(prior) + " after_digest=" + httpx.DigestOf(body.Bindings) +
			" persisted=" + strconv.FormatBool(a.Bindings.Persistent()) + " version=" + strconv.Itoa(after.Version)
		if s.auditErr(r.Context(), actor, "access.bindings.replace", "", detail) != nil {
			return errAuditFailed
		}
		return nil
	})
	switch {
	case errors.Is(err, errAuditFailed):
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

func hasRole(grants []Grant, role string) bool {
	return slices.ContainsFunc(grants, func(g Grant) bool { return g.Role == role })
}

func (s *Server) handleAccessRevoke(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.adminAccess(w, r)
	if !ok {
		return
	}
	if !s.csrfOK(r) {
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
		n, target = s.opt.Auth.RevokeSubject(body.Sub), body.Sub
	} else {
		n = s.opt.Auth.RevokeLogin(body.Login)
	}
	if !s.auditRequired(w, r, r.Context(), auth.ActorOf(s.userOf(sess)), "access.revoke", target, "sessions="+strconv.Itoa(n)) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]int{"revoked": n})
}
