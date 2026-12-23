package tokenapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/tokens"
)

type accountView struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Role        string    `json:"role"`
	Repos       []string  `json:"repos"`
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
}

type accountList struct {
	Accounts []accountView `json:"accounts"`
	Roles    []string      `json:"roles"`
}

func accountOf(sa model.ServiceAccount) accountView {
	repos := sa.Repos
	if repos == nil {
		repos = []string{}
	}
	return accountView{Name: sa.Name, Description: sa.Description, Role: sa.Role, Repos: repos, CreatedBy: sa.CreatedBy, CreatedAt: sa.CreatedAt}
}

func (s *Handlers) handleAccountList(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.admin(w, r, false); !ok {
		return
	}
	list, err := s.svc.ListServiceAccounts(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := accountList{Accounts: make([]accountView, len(list)), Roles: []string{"viewer", "maintainer", "admin", "auditor"}}
	for i, sa := range list {
		out.Accounts[i] = accountOf(sa)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type accountBody struct {
	Description string   `json:"description"`
	Role        string   `json:"role"`
	Repos       []string `json:"repos"`
}

func (s *Handlers) handleAccountPut(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.admin(w, r, true)
	if !ok {
		return
	}
	var body accountBody
	if !httpx.DecodeJSON(w, r, maxBody, true, &body, "invalid service account") {
		return
	}
	sa, created, err := s.svc.PutServiceAccount(r.Context(), tokens.AccountInput{
		Name: r.PathValue("name"), Description: body.Description, Role: body.Role, Repos: body.Repos, CreatedBy: actor,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	action, status := "serviceaccount.update", http.StatusOK
	if created {
		action, status = "serviceaccount.create", http.StatusCreated
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	if !s.G.Required(w, r, ctx, actor, action, sa.Name, "role="+sa.Role+" repos="+strings.Join(sa.Repos, ",")) {
		return
	}
	httpx.WriteJSON(w, status, accountOf(sa))
}

func (s *Handlers) handleAccountDelete(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.admin(w, r, true)
	if !ok {
		return
	}
	name := strings.ToLower(r.PathValue("name"))
	if err := s.svc.DeleteServiceAccount(r.Context(), name); err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	if !s.G.Required(w, r, ctx, actor, "serviceaccount.delete", name, "tokens=revoked") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Handlers) handleAccountToken(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.admin(w, r, true)
	if !ok {
		return
	}
	var body createBody
	if !httpx.DecodeJSON(w, r, maxBody, true, &body, "invalid token request") {
		return
	}
	ttl, ok := body.ttl()
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "expires_in_days cannot be negative")
		return
	}
	issued, err := s.svc.Create(r.Context(), tokens.CreateInput{
		Name: body.Name, OwnerKind: model.OwnerService, Owner: strings.ToLower(r.PathValue("name")), CreatedBy: actor,
		Scopes: body.Scopes, Repos: body.Repos, TTL: ttl,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.audited(w, r, actor, issued.Token) {
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, issuedView{tokenView: s.view(issued.Token), Secret: issued.Secret})
}
