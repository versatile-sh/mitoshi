package auth

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	defaultRefreshEvery = 5 * time.Minute
	membershipRetry     = 30 * time.Second
	membershipStaleMax  = 30 * time.Minute
)

func (a *Auth) refreshEvery() time.Duration {
	if a.RefreshEvery > 0 {
		return a.RefreshEvery
	}
	return defaultRefreshEvery
}

func (a *Auth) refreshDue(s *Session) bool {
	if a.Bindings == nil {
		return false
	}
	now := a.now()
	return s.gen != a.grantGen() || (!now.Before(s.refreshed.Add(a.refreshEvery())) && !now.Before(s.retryAt))
}

func (a *Auth) dropSID(ctx context.Context, sid, login string) {
	_, _, _ = a.State.Sessions.Delete(ctx, sid)
	if login != "" {
		a.PurgeUser(login)
	}
}

// Refresh re-reads the GitHub membership of one session and re-resolves its bindings.
// It drops the session and reports false when the token was revoked, no binding matches any more or the membership stayed unreadable for too long.
func (a *Auth) Refresh(ctx context.Context, sid string) (*Session, bool, string) {
	return a.refresh(ctx, sid, false)
}

func (a *Auth) refresh(ctx context.Context, sid string, rotate bool) (*Session, bool, string) {
	a.Init()
	sctx, cancel := a.stateCtx(ctx)
	defer cancel()
	old, ok := a.load(sctx, sid)
	if !ok {
		return nil, false, "session gone"
	}
	next := *old
	now := a.now()
	if !now.Before(old.refreshed.Add(a.refreshEvery())) && !now.Before(old.retryAt) {
		err := a.loadMembership(ctx, &next)
		switch {
		case errors.Is(err, ErrTokenRevoked):
			a.dropSID(sctx, old.sid, old.login)
			return nil, false, "github token revoked"
		case err != nil && now.Sub(old.refreshed) > membershipStaleMax:
			a.dropSID(sctx, old.sid, old.login)
			return nil, false, "membership could not be refreshed"
		case err != nil:
			a.logger().Warn("membership refresh failed", "err", err.Error())
			next.retryAt = now.Add(membershipRetry)
		default:
			next.refreshed, next.retryAt = now, time.Time{}
		}
	}
	if a.Bindings != nil {
		next.grants = a.resolveGrants(sctx, &next)
		next.gen = a.grantGen()
		if lostEverything(old, &next) {
			a.dropSID(sctx, old.sid, old.login)
			return nil, false, "no binding matches any more"
		}
	}
	if rotate && !SameGrants(old.grants, next.grants) {
		next.sid = httpx.RandomToken(24)
		rec, err := next.record()
		if err != nil {
			return nil, false, "session unreadable"
		}
		moved, err := a.State.Sessions.Rotate(sctx, old.sid, rec, now.Add(RotateGrace))
		if err != nil || !moved {
			if cur, ok := a.load(sctx, sid); ok {
				return cur, true, ""
			}
			return nil, false, "session gone"
		}
		return &next, true, ""
	}
	rec, err := next.record()
	if err != nil {
		return nil, false, "session unreadable"
	}
	if updated, err := a.State.Sessions.Update(sctx, rec); err != nil || !updated {
		return nil, false, "session gone"
	}
	return &next, true, ""
}

// LiveSession returns the request session after refreshing its membership and bindings when due, and reissues its cookie after a rotation.
func (h *Handlers) LiveSession(r *http.Request) (*Session, bool) {
	if id, ok := TokenIdentityFrom(r.Context()); ok {
		return h.tokenSession(r.Context(), id)
	}
	a := h.Auth
	sess, ok := a.session(r)
	if !ok || !a.refreshDue(sess) {
		if ok {
			sess = h.reissueCookie(r, sess)
		}
		return sess, ok
	}
	if ahead.Miss(r.Context()) {
		return nil, false
	}
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()
	sess, ok = a.session(r)
	if !ok || !a.refreshDue(sess) {
		if ok {
			sess = h.reissueCookie(r, sess)
		}
		return sess, ok
	}
	cur, alive, reason := a.refresh(r.Context(), sess.sid, hasSessionCookie(r))
	if !alive {
		h.Audit.Audit(r.Context(), ActorOf(sess.User()), "session.revoked", "", reason)
		return nil, false
	}
	if cur.sid != sess.sid {
		h.Audit.Audit(r.Context(), ActorOf(cur.User()), "session.rotated", "", "reason=role-change")
	}
	return h.reissueCookie(r, cur), true
}

func hasSessionCookie(r *http.Request) bool {
	_, err := r.Cookie(SessionCookie)
	return err == nil
}

func grantsKey(g []rbac.Grant) string {
	keys := make([]string, len(g))
	for i, x := range g {
		repos := slices.Clone(x.Repos)
		slices.Sort(repos)
		keys[i] = x.Role + "|" + x.Source + "|" + strings.Join(repos, ",") + "|" + strconv.FormatBool(x.WithoutGitHub)
	}
	slices.Sort(keys)
	return strings.Join(keys, ";")
}

// SameGrants reports whether two grant lists hold the same roles, sources and repositories.
func SameGrants(a, b []rbac.Grant) bool {
	return grantsKey(a) == grantsKey(b)
}

func (h *Handlers) reissueCookie(r *http.Request, sess *Session) *Session {
	a := h.Auth
	if !hasSessionCookie(r) || a.requestSID(r) == sess.sid {
		return sess
	}
	if slot, ok := r.Context().Value(httpx.CookieSlotKey{}).(*httpx.CookieSlot); ok {
		value := sess.sid + "|" + strconv.FormatInt(sess.exp.Unix(), 10)
		slot.Set(a.cookie(SessionCookie, a.sign(value), sess.exp.Sub(a.now())))
	}
	return sess
}
