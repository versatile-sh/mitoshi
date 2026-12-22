package auth

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const (
	kindLogout     = "logout"
	logoutTTL      = 2 * time.Minute
	logoutSkew     = 60 * time.Second
	maxLogoutBody  = 64 << 10
	maxLogoutHint  = 6 << 10
	logoutContinue = "/auth/logout/continue"
)

// LogoutNotice is a verified message of a provider that a session of one of its people ended.
type LogoutNotice struct {
	Subject  string
	SID      string
	IssuedAt time.Time
}

func hintOf(token string) string {
	if len(token) > maxLogoutHint {
		return ""
	}
	return token
}

type logoutAnswer struct {
	Status   string `json:"status"`
	Redirect string `json:"redirect,omitempty"`
}

// Logout drops the session and clears its cookie; with a provider that ends its own session too, the answer names where the browser goes on to.
func (h *Handlers) Logout(w http.ResponseWriter, r *http.Request) {
	if !h.CSRFOK(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
		return
	}
	a := h.Auth
	next := a.leaveProvider(r)
	if actor, login := a.dropSession(r); actor != "" {
		if login != "" {
			a.PurgeUser(login)
		}
		h.Audit.Audit(r.Context(), actor, "logout", "", "")
	}
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.Secure})
	httpx.WriteJSON(w, http.StatusOK, logoutAnswer{Status: "ok", Redirect: next})
}

func (a *Auth) leaveProvider(r *http.Request) string {
	sid := a.requestSID(r)
	if sid == "" {
		return ""
	}
	a.Init()
	ctx, cancel := a.stateCtx(r.Context())
	defer cancel()
	s, ok := a.load(ctx, sid)
	if !ok || !s.attached {
		return ""
	}
	idp, ok := a.idpOf(s.provider)
	if !ok {
		return ""
	}
	target, err := idp.LogoutURL(ctx, s.hint)
	if err != nil {
		a.logger().Warn("the provider did not say where to sign out", "provider", s.provider, "err", err.Error())
	}
	if err != nil || target == "" {
		return ""
	}
	ticket := httpx.RandomToken(24)
	if err := a.State.Logins.Put(ctx, ticket, state.LoginState{Kind: kindLogout, Provider: s.provider, Target: target}, a.now().Add(logoutTTL)); err != nil {
		a.logger().Warn("the sign-out at the provider was not prepared", "err", err.Error())
		return ""
	}
	return logoutContinue + "?ticket=" + ticket
}

// LogoutContinue sends the browser to the sign-out of its provider, once for each ticket that Logout gave.
// The address of the provider holds the ID token, so it never reaches a script of the page.
func (h *Handlers) LogoutContinue(w http.ResponseWriter, r *http.Request) {
	a := h.Auth
	a.Init()
	ctx, cancel := a.stateCtx(r.Context())
	defer cancel()
	target := "/"
	if ticket := r.URL.Query().Get("ticket"); ticket != "" {
		st, ok, err := a.State.Logins.Take(ctx, ticket, a.now())
		if err != nil {
			a.logger().Warn("login state read failed", "err", err.Error())
		}
		if ok && st.Kind == kindLogout {
			target = st.Target
		}
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

type logoutError struct {
	Error       string `json:"error"`
	Description string `json:"error_description"`
}

// BackchannelLogout ends the sessions that a provider names in a signed logout token (OpenID Connect Back-Channel Logout 1.0).
// API tokens stay: they are not sessions of the provider, and SCIM or a revocation ends them.
func (h *Handlers) BackchannelLogout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := r.PathValue("provider")
	idp, ok := h.Auth.idpOf(id)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusNotFound, "unknown provider")
		return
	}
	refuse := func(err error) {
		h.Log.Warn("logout token refused", "provider", id, "err", err.Error())
		h.Audit.Denied(r, "anonymous", "logout.refused", id, "reason="+ReasonOf(err))
		httpx.WriteJSON(w, http.StatusBadRequest, logoutError{Error: "invalid_request", Description: ReasonOf(err)})
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxLogoutBody)
	if err := r.ParseForm(); err != nil {
		refuse(&Refusal{Code: ReasonToken, Detail: "the body is not a form"})
		return
	}
	notice, err := idp.VerifyLogout(r.Context(), r.PostForm.Get("logout_token"))
	if err != nil {
		refuse(err)
		return
	}
	n, err := h.Auth.endAtProvider(r.Context(), id, notice)
	if err != nil {
		refuse(&Refusal{Code: ReasonStore, Detail: err.Error()})
		return
	}
	actor := notice.Subject
	if actor == "" {
		actor = "provider"
	}
	h.Audit.Audit(r.Context(), actor, "logout.provider", id, "sessions="+strconv.Itoa(n))
	w.WriteHeader(http.StatusOK)
}

func (a *Auth) endAtProvider(ctx context.Context, id string, notice LogoutNotice) (int, error) {
	a.Init()
	sctx, cancel := a.stateCtx(ctx)
	defer cancel()
	gone, err := a.State.Sessions.EndAtProvider(sctx, state.ProviderEnd{
		Provider: id, SID: notice.SID, Subject: notice.Subject, Before: notice.IssuedAt.Add(logoutSkew),
	})
	for _, s := range gone {
		if s.Login != "" {
			a.PurgeUser(s.Login)
		}
	}
	return len(gone), err
}
