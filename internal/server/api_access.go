package server

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	maxAccessBody   = 1 << 20
	maxResolveItems = 100
)

type accessUser struct {
	Login    string    `json:"login"`
	Sub      string    `json:"sub,omitempty"`
	Email    string    `json:"email,omitempty"`
	Provider string    `json:"provider"`
	Roles    []string  `json:"roles"`
	Grants   []Grant   `json:"grants"`
	Since    time.Time `json:"since"`
	Expires  time.Time `json:"expires"`
}

type accessPolicy struct {
	Roles map[string][]Action `json:"roles"`
	Rules []Rule              `json:"rules"`
}

type accessDoc struct {
	Providers  []ProviderInfo `json:"providers"`
	Bindings   []Binding      `json:"bindings"`
	Users      []accessUser   `json:"users"`
	Policy     *accessPolicy  `json:"policy,omitempty"`
	RoleNames  []string       `json:"role_names"`
	Editable   bool           `json:"editable"`
	Persistent bool           `json:"persistent"`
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

// PublicProviders lists the sign-in methods the login page offers; it never carries a secret.
func (a *Auth) PublicProviders() []ProviderInfo {
	switch {
	case len(a.Providers) > 0:
		return a.Providers
	case a.IDP != nil:
		return []ProviderInfo{{ID: legacyIDPID, Kind: kindOIDCGeneric, DisplayName: "Single sign-on", LoginURL: "/auth/login/" + legacyIDPID}}
	}
	return []ProviderInfo{{ID: githubProvider, Kind: githubProvider, DisplayName: "GitHub", LoginURL: "/auth/login/" + githubProvider}}
}

func (a *Auth) users() []accessUser {
	a.init()
	now := a.now()
	a.mu.Lock()
	byKey := map[string]accessUser{}
	for _, s := range a.sessions {
		if !now.Before(s.exp) {
			continue
		}
		key := s.provider + "\x00" + s.login + "\x00" + s.sub
		row := accessUser{
			Login: s.login, Sub: s.sub, Email: s.email, Provider: s.provider,
			Roles: RoleSummary(s.grants), Grants: slices.Clone(s.grants), Since: s.since, Expires: s.exp,
		}
		if row.Grants == nil {
			row.Grants = []Grant{}
		}
		if cur, ok := byKey[key]; !ok || row.Since.After(cur.Since) {
			byKey[key] = row
		}
	}
	a.mu.Unlock()
	out := make([]accessUser, 0, len(byKey))
	for _, u := range byKey {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Login != out[j].Login {
			return out[i].Login < out[j].Login
		}
		return out[i].Sub < out[j].Sub
	})
	return out
}

// RevokeLogin drops every session of one GitHub login and forgets its cached permissions.
func (a *Auth) RevokeLogin(login string) int {
	a.init()
	login = strings.ToLower(strings.TrimSpace(login))
	if login == "" {
		return 0
	}
	a.mu.Lock()
	n := 0
	for sid, s := range a.sessions {
		if strings.ToLower(s.login) == login {
			delete(a.sessions, sid)
			n++
		}
	}
	a.mu.Unlock()
	a.PurgeUser(login)
	return n
}

func (s *Server) rolesOf(sess *session) []string {
	roles := RoleSummary(sess.grants)
	if s.opt.Policy != nil {
		for _, r := range s.opt.Policy.RolesOf(sess.groups) {
			if !slices.Contains(roles, r) {
				roles = append(roles, r)
			}
		}
	}
	if roles == nil {
		return []string{}
	}
	return roles
}

func (s *Server) mountAccess(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/providers", s.handleProviders)
	mux.HandleFunc("GET /api/admin/access", s.handleAccess)
	mux.HandleFunc("GET /api/admin/access/resolve", s.handleAccessResolve)
	mux.HandleFunc("PUT /api/admin/access/bindings", s.handleBindingsPut)
	mux.HandleFunc("POST /api/admin/access/revoke", s.handleAccessRevoke)
	if s.opt.Auth.Device != nil && s.opt.Auth.githubLoginAllowed() {
		mux.HandleFunc("POST /auth/device/start", s.handleDeviceStart)
		mux.HandleFunc("POST /auth/device/poll", s.handleDevicePoll)
	}
}

func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.opt.Auth.PublicProviders())
}

func (s *Server) adminAccess(w http.ResponseWriter, r *http.Request) (*session, bool) {
	sess, ok := s.liveSession(r)
	if !ok {
		writeProblem(w, r, http.StatusUnauthorized, "login required")
		return nil, false
	}
	if s.opt.Policy == nil {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return nil, false
	}
	user := s.userOf(sess)
	for _, t := range s.auditTenants() {
		d := s.opt.Policy.Decide(subjectOf(user), Resource{Owner: t, Complete: true}, ActionAdminAccess)
		if d.Allow {
			return sess, true
		}
	}
	s.auditDecision(r.Context(), user, ActionAdminAccess, r.URL.Path, Decision{Rule: "default-deny", Reason: "no rule allows this"})
	writeProblem(w, r, http.StatusNotFound, "not found")
	return nil, false
}

func (s *Server) accessDoc() accessDoc {
	a := s.opt.Auth
	doc := accessDoc{Providers: a.PublicProviders(), Users: a.users(), RoleNames: []string{"viewer", "maintainer", "admin", "auditor"}}
	doc.Bindings = []Binding{}
	if a.Bindings != nil {
		doc.Bindings = a.Bindings.List()
		doc.Editable = true
		doc.Persistent = a.Bindings.Persistent()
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
	writeJSON(w, http.StatusOK, s.accessDoc())
}

func queryList(r *http.Request, name string) []string {
	var out []string
	for _, raw := range r.URL.Query()[name] {
		for _, v := range strings.Split(raw, ",") {
			if v = strings.TrimSpace(v); v != "" && len(out) < maxResolveItems && len(v) <= maxClaimLen {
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
	if !providerID.MatchString(p.Provider) || len(p.Login) > maxClaimLen || len(p.Email) > maxClaimLen {
		writeProblem(w, r, http.StatusBadRequest, "invalid principal")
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
		if !validRepo(repo) {
			writeProblem(w, r, http.StatusBadRequest, "invalid repo")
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
	s.audit(r.Context(), actorOf(s.userOf(sess)), "access.resolve", p.Provider, "login="+p.Login)
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) handleBindingsPut(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.adminAccess(w, r)
	if !ok {
		return
	}
	if !s.csrfOK(r) {
		writeProblem(w, r, http.StatusForbidden, "origin not allowed")
		return
	}
	a := s.opt.Auth
	if a.Bindings == nil {
		writeProblem(w, r, http.StatusConflict, "bindings are not enabled on this server")
		return
	}
	var body bindingsFile
	if !decodeJSON(w, r, maxAccessBody, true, &body, "invalid body") {
		return
	}
	known := a.PublicProviders()
	for i, b := range body.Bindings {
		if !slices.ContainsFunc(known, func(p ProviderInfo) bool { return p.ID == b.Provider }) {
			writeProblem(w, r, http.StatusBadRequest, "binding "+strconv.Itoa(i+1)+": unknown provider")
			return
		}
	}
	if err := validateBindings(body.Bindings); err != nil {
		writeProblem(w, r, http.StatusBadRequest, err.Error())
		return
	}
	if hasRole(sess.grants, "admin") && !hasRole(ResolveBindings(body.Bindings, a.principal(sess)), "admin") {
		writeProblem(w, r, http.StatusConflict, "this change would remove your own admin binding")
		return
	}
	prior := a.Bindings.List()
	if err := a.Bindings.Replace(body.Bindings); err != nil {
		s.log.Warn("bindings not saved", "err", err.Error())
		writeProblem(w, r, http.StatusInternalServerError, "bindings could not be saved")
		return
	}
	if !s.auditRequired(w, r, r.Context(), actorOf(s.userOf(sess)), "access.bindings.replace", "",
		"before="+strconv.Itoa(len(prior))+" after="+strconv.Itoa(len(body.Bindings))+
			" before_digest="+digestOf(prior)+" after_digest="+digestOf(body.Bindings)+" persisted="+strconv.FormatBool(a.Bindings.Persistent())) {
		return
	}
	writeJSON(w, http.StatusOK, s.accessDoc())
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
		writeProblem(w, r, http.StatusForbidden, "origin not allowed")
		return
	}
	var body struct {
		Login string `json:"login"`
		Sub   string `json:"sub"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<12))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil || (body.Login == "") == (body.Sub == "") {
		writeProblem(w, r, http.StatusBadRequest, "send exactly one of login or sub")
		return
	}
	n, target := 0, body.Login
	if body.Sub != "" {
		n, target = s.opt.Auth.RevokeSubject(body.Sub), body.Sub
	} else {
		n = s.opt.Auth.RevokeLogin(body.Login)
	}
	if !s.auditRequired(w, r, r.Context(), actorOf(s.userOf(sess)), "access.revoke", target, "sessions="+strconv.Itoa(n)) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"revoked": n})
}
