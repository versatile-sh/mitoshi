// Package tokenapi serves the API token endpoints: a person's own tokens, the admin view of every token and service account administration.
package tokenapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/tokens"
)

const maxBody = 1 << 14

// Handlers serves the token routes.
type Handlers struct {
	G        *guard.Guard
	sessions *auth.Handlers
	auth     *auth.Auth
	svc      *tokens.Service
	log      *slog.Logger
	now      func() time.Time
}

// Config carries what the token handlers read from the composition root.
type Config struct {
	Guard    *guard.Guard
	Sessions *auth.Handlers
	Auth     *auth.Auth
	Tokens   *tokens.Service
	Log      *slog.Logger
	Now      func() time.Time
}

// New builds Handlers from cfg.
func New(cfg Config) *Handlers {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &Handlers{G: cfg.Guard, sessions: cfg.Sessions, auth: cfg.Auth, svc: cfg.Tokens, log: cfg.Log, now: now}
}

// Mount registers the token routes.
func (s *Handlers) Mount(mux httpx.Router) {
	mux.HandleFunc("GET /api/tokens", s.handleList)
	mux.HandleFunc("POST /api/tokens", s.handleCreate)
	mux.HandleFunc("DELETE /api/tokens/{id}", s.handleRevoke)
	mux.HandleFunc("GET /api/admin/tokens", s.handleAdminList)
	mux.HandleFunc("DELETE /api/admin/tokens/{id}", s.handleAdminRevoke)
	mux.HandleFunc("GET /api/admin/service-accounts", s.handleAccountList)
	mux.HandleFunc("PUT /api/admin/service-accounts/{name}", s.handleAccountPut)
	mux.HandleFunc("DELETE /api/admin/service-accounts/{name}", s.handleAccountDelete)
	mux.HandleFunc("POST /api/admin/service-accounts/{name}/tokens", s.handleAccountToken)
}

type tokenView struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	OwnerKind  string     `json:"owner_kind"`
	Owner      string     `json:"owner"`
	Scopes     []string   `json:"scopes"`
	Repos      []string   `json:"repos"`
	Hint       string     `json:"hint"`
	Status     string     `json:"status"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

type limitsView struct {
	DefaultDays int      `json:"default_days"`
	MaxDays     int      `json:"max_days"`
	MaxTokens   int      `json:"max_tokens"`
	Scopes      []string `json:"scopes"`
}

type tokenList struct {
	Tokens []tokenView `json:"tokens"`
	Limits limitsView  `json:"limits"`
}

type issuedView struct {
	tokenView
	Secret string `json:"secret"`
}

func (s *Handlers) view(t model.APIToken) tokenView {
	status := "active"
	switch {
	case t.RevokedAt != nil:
		status = "revoked"
	case !s.now().Before(t.ExpiresAt):
		status = "expired"
	}
	repos := t.Repos
	if repos == nil {
		repos = []string{}
	}
	return tokenView{
		ID: t.ID, Name: t.Name, OwnerKind: t.OwnerKind, Owner: t.Owner, Scopes: t.Scopes, Repos: repos, Hint: t.Hint, Status: status,
		CreatedBy: t.CreatedBy, CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt, LastUsedAt: t.LastUsedAt, RevokedAt: t.RevokedAt,
	}
}

func (s *Handlers) views(ts []model.APIToken) []tokenView {
	out := make([]tokenView, len(ts))
	for i, t := range ts {
		out[i] = s.view(t)
	}
	return out
}

func (s *Handlers) limits() limitsView {
	def, maxTTL := s.svc.Limits()
	return limitsView{DefaultDays: int(def.Hours() / 24), MaxDays: int(maxTTL.Hours() / 24), MaxTokens: model.MaxTokensPerOwner, Scopes: []string{model.ScopeRead, model.ScopeIngest, model.ScopeMetrics, model.ScopeAdmin}}
}

func (s *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	var bad *tokens.InvalidError
	switch {
	case errors.As(err, &bad):
		httpx.WriteProblem(w, r, http.StatusBadRequest, bad.Msg)
	case errors.Is(err, tokens.ErrNotFound):
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	default:
		s.log.Warn("token store failed", "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "token store unavailable")
	}
}

func (s *Handlers) mutationOK(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") && r.Method != http.MethodDelete {
		httpx.WriteProblem(w, r, http.StatusUnsupportedMediaType, "send application/json")
		return false
	}
	if !s.sessions.CSRFOK(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
		return false
	}
	return true
}

func (s *Handlers) person(w http.ResponseWriter, r *http.Request) (*auth.Session, bool) {
	sess, ok := s.sessions.LiveSession(r)
	switch {
	case !ok:
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
	case sess.APIToken() != nil:
		httpx.WriteProblem(w, r, http.StatusForbidden, "manage tokens from a signed-in session, not with a token")
	case !sess.Linked() || sess.Login() == "":
		httpx.WriteProblem(w, r, http.StatusForbidden, guard.MsgLinkRequired)
	default:
		return sess, true
	}
	return nil, false
}

func ownerOf(sess *auth.Session) model.TokenOwner {
	return model.TokenOwner{Kind: model.OwnerUser, Name: strings.ToLower(sess.Login())}
}

func (s *Handlers) handleList(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.person(w, r)
	if !ok {
		return
	}
	ts, err := s.svc.List(r.Context(), ownerOf(sess))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, tokenList{Tokens: s.views(ts), Limits: s.limits()})
}

type createBody struct {
	Name          string   `json:"name"`
	Scopes        []string `json:"scopes"`
	Repos         []string `json:"repos"`
	ExpiresInDays int      `json:"expires_in_days"`
}

func (b createBody) ttl() (time.Duration, bool) {
	if b.ExpiresInDays < 0 {
		return 0, false
	}
	return time.Duration(b.ExpiresInDays) * 24 * time.Hour, true
}

func (s *Handlers) audited(w http.ResponseWriter, r *http.Request, actor string, t model.APIToken) bool {
	detail := "name=" + t.Name + " owner=" + t.OwnerKind + ":" + t.Owner + " scopes=" + strings.Join(t.Scopes, ",") +
		" repos=" + strings.Join(t.Repos, ",") + " expires=" + t.ExpiresAt.Format(time.RFC3339)
	ctx, done := httpx.Finish(r.Context())
	defer done()
	if s.G.Required(w, r, ctx, actor, "token.create", t.ID, detail) {
		return true
	}
	back, cancel := context.WithTimeout(context.WithoutCancel(ctx), core.StateTimeout)
	defer cancel()
	_, _ = s.svc.Revoke(back, t.ID, model.TokenOwner{})
	return false
}

func (s *Handlers) handleCreate(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.person(w, r)
	if !ok || !s.mutationOK(w, r) {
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
	owner := ownerOf(sess)
	issued, err := s.svc.Create(r.Context(), tokens.CreateInput{
		Name: body.Name, OwnerKind: owner.Kind, Owner: owner.Name, CreatedBy: auth.ActorOf(sess.User()),
		Scopes: body.Scopes, Repos: body.Repos, TTL: ttl,
		Bind: func(ctx context.Context, secret string, exp time.Time) (func(), error) {
			if err := s.auth.IssueTokenSession(ctx, sess, secret, exp); err != nil {
				return nil, err
			}
			return func() { s.auth.DropTokenSession(context.WithoutCancel(ctx), secret) }, nil
		},
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.audited(w, r, auth.ActorOf(sess.User()), issued.Token) {
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, issuedView{tokenView: s.view(issued.Token), Secret: issued.Secret})
}

func (s *Handlers) handleRevoke(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.person(w, r)
	if !ok || !s.mutationOK(w, r) {
		return
	}
	s.revoke(w, r, auth.ActorOf(sess.User()), r.PathValue("id"), ownerOf(sess))
}

func (s *Handlers) revoke(w http.ResponseWriter, r *http.Request, actor, id string, owner model.TokenOwner) {
	t, err := s.svc.Revoke(r.Context(), id, owner)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	detail := "name=" + t.Name + " owner=" + t.OwnerKind + ":" + t.Owner
	ctx, done := httpx.Finish(r.Context())
	defer done()
	if !s.G.Required(w, r, ctx, actor, tokens.ActionRevoke, t.ID, detail) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s.view(t))
}

func (s *Handlers) admin(w http.ResponseWriter, r *http.Request, mutates bool) (string, bool) {
	if _, viaToken := auth.TokenIdentityFrom(r.Context()); viaToken {
		httpx.WriteProblem(w, r, http.StatusForbidden, "manage tokens from a signed-in session, not with a token")
		return "", false
	}
	actor, status := s.G.AdminDecision(r, rbac.ActionAdminAccess, r.URL.Path)
	switch status {
	case 0:
		if mutates && !s.mutationOK(w, r) {
			return "", false
		}
		return actor, true
	case http.StatusUnauthorized:
		httpx.WriteProblem(w, r, status, "login required")
	default:
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	}
	return "", false
}

func (s *Handlers) handleAdminList(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.admin(w, r, false); !ok {
		return
	}
	ts, err := s.svc.List(r.Context(), model.TokenOwner{})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, tokenList{Tokens: s.views(ts), Limits: s.limits()})
}

func (s *Handlers) handleAdminRevoke(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.admin(w, r, true)
	if !ok {
		return
	}
	s.revoke(w, r, actor, r.PathValue("id"), model.TokenOwner{})
}
