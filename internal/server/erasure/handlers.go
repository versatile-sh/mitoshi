package erasure

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/reach"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/store"
)

// RunTimeout is how long one erasure may take.
const RunTimeout = 15 * time.Minute

const maxBody = 1 << 12

// Config carries what the erasure handlers read from the composition root.
type Config struct {
	Guard    *guard.Guard
	Sessions *auth.Handlers
	Policy   *rbac.Policy
	Service  *Service
	Log      *slog.Logger
}

// Handlers serve the admin erasure endpoints.
type Handlers struct {
	g        *guard.Guard
	sessions *auth.Handlers
	policy   *rbac.Policy
	svc      *Service
	log      *slog.Logger
	running  sync.Mutex
}

// New builds Handlers from cfg.
func New(cfg Config) *Handlers {
	return &Handlers{g: cfg.Guard, sessions: cfg.Sessions, policy: cfg.Policy, svc: cfg.Service, log: cfg.Log}
}

// Mount registers the erasure routes.
func (h *Handlers) Mount(mux httpx.Router) {
	mux.HandleFunc("POST /api/admin/erasure/user", h.handle(ScopeUser))
	mux.HandleFunc("POST /api/admin/erasure/repo", h.handle(ScopeRepo))
	mux.HandleFunc("POST /api/admin/erasure/org", h.handle(ScopeOrg))
}

type request struct {
	Login   string `json:"login"`
	Sub     string `json:"sub"`
	Repo    string `json:"repo"`
	Owner   string `json:"owner"`
	DryRun  bool   `json:"dry_run"`
	Confirm string `json:"confirm"`
}

type response struct {
	Report
	Confirm string `json:"confirm"`
}

func (h *Handlers) admin(w http.ResponseWriter, r *http.Request) (*auth.Session, bool) {
	sess, ok := h.sessions.LiveSession(r)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
		return nil, false
	}
	if h.policy == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return nil, false
	}
	user := h.g.UserOf(sess)
	d := h.g.SystemDecision(user, rbac.ActionAdminErasure)
	if d.Allow {
		reach.AddAll(r.Context())
		return sess, true
	}
	h.g.AuditDecision(r.Context(), user, rbac.ActionAdminErasure, r.URL.Path, d)
	httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	return nil, false
}

func targetOf(scope Scope, b request) Target {
	return Target{Scope: scope, Login: b.Login, Sub: b.Sub, Repo: b.Repo, Owner: b.Owner}
}

func auditTarget(t Target) string {
	if t.Scope != ScopeUser {
		return t.Name()
	}
	sum := sha256.Sum256([]byte(t.Name()))
	return "user:" + hex.EncodeToString(sum[:6])
}

func isSelf(sess *auth.Session, t Target) bool {
	if t.Scope != ScopeUser {
		return false
	}
	return (t.Login != "" && strings.EqualFold(strings.TrimSpace(t.Login), sess.Login())) ||
		(t.Sub != "" && sess.Sub() != "" && strings.EqualFold(strings.TrimSpace(t.Sub), sess.Sub()))
}

func (h *Handlers) handle(scope Scope) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, ok := h.admin(w, r)
		if !ok {
			return
		}
		if !h.sessions.CSRFOK(r) {
			httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
			return
		}
		var body request
		if !httpx.DecodeJSON(w, r, maxBody, true, &body, "invalid body") {
			return
		}
		t := targetOf(scope, body)
		if err := t.Validate(); err != nil {
			httpx.WriteProblem(w, r, http.StatusBadRequest, strings.TrimPrefix(err.Error(), "erasure: invalid target: "))
			return
		}
		if isSelf(sess, t) {
			httpx.WriteProblem(w, r, http.StatusConflict, "you cannot erase the account you are signed in with")
			return
		}
		actor := auth.ActorOf(h.g.UserOf(sess))
		if body.DryRun {
			h.preview(w, r, actor, t)
			return
		}
		if !strings.EqualFold(strings.TrimSpace(body.Confirm), t.Name()) {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "confirm must equal "+t.Name())
			return
		}
		h.execute(w, r, actor, t)
	}
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrUnsupported), errors.Is(err, store.ErrErasureUnsupported):
		httpx.WriteProblem(w, r, http.StatusNotImplemented, err.Error())
	case errors.Is(err, ErrInvalidTarget), errors.Is(err, store.ErrInvalidRef):
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid target")
	default:
		h.log.Warn("erasure failed", "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "erasure did not finish; repeat the request to continue")
	}
}

func (h *Handlers) preview(w http.ResponseWriter, r *http.Request, actor string, t Target) {
	rep, err := h.svc.Run(r.Context(), t, true)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.g.Audit(r.Context(), actor, "erasure."+string(t.Scope)+".preview", auditTarget(t), rep.Summary())
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, response{Report: rep, Confirm: t.Name()})
}

func (h *Handlers) execute(w http.ResponseWriter, r *http.Request, actor string, t Target) {
	if !h.running.TryLock() {
		httpx.WriteProblem(w, r, http.StatusConflict, "another erasure is running on this server")
		return
	}
	defer h.running.Unlock()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), RunTimeout)
	defer cancel()
	action, target := "erasure."+string(t.Scope), auditTarget(t)
	if !h.g.Required(w, r, ctx, actor, action+".start", target, "") {
		return
	}
	rep, err := h.svc.Run(ctx, t, false)
	if err != nil {
		_ = h.g.Err(ctx, actor, action+".failed", target, rep.Summary())
		h.fail(w, r, err)
		return
	}
	if h.g.Err(ctx, actor, action+".done", target, rep.Summary()) != nil {
		rep.Notes = append(rep.Notes, "the completion entry could not be written to the audit log; the start entry exists")
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, response{Report: rep, Confirm: t.Name()})
}
