package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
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

func (a *Auth) refreshDue(s *session) bool {
	if a.Bindings == nil {
		return false
	}
	now := a.now()
	return s.gen != a.Bindings.Gen() || (!now.Before(s.refreshed.Add(a.refreshEvery())) && !now.Before(s.retryAt))
}

func (a *Auth) dropSID(ctx context.Context, sid, login string) {
	_, _, _ = a.State.Sessions.Delete(ctx, sid)
	if login != "" {
		a.PurgeUser(login)
	}
}

// Refresh re-reads the GitHub membership of one session and re-resolves its bindings.
// It drops the session and reports false when the token was revoked, no binding matches any more or the membership stayed unreadable for too long.
func (a *Auth) Refresh(ctx context.Context, sid string) (*session, bool, string) {
	return a.refresh(ctx, sid, false)
}

func (a *Auth) refresh(ctx context.Context, sid string, rotate bool) (*session, bool, string) {
	a.init()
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
		case errors.Is(err, errTokenRevoked):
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
		next.grants = a.resolveGrants(&next)
		next.gen = a.Bindings.Gen()
		if len(next.grants) == 0 && old.linked {
			a.dropSID(sctx, old.sid, old.login)
			return nil, false, "no binding matches any more"
		}
	}
	if rotate && !sameGrants(old.grants, next.grants) {
		next.sid = httpx.RandomToken(24)
		rec, err := next.record()
		if err != nil {
			return nil, false, "session unreadable"
		}
		moved, err := a.State.Sessions.Rotate(sctx, old.sid, rec, now.Add(rotateGrace))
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

func (s *Server) liveSession(r *http.Request) (*session, bool) {
	a := s.opt.Auth
	sess, ok := a.session(r)
	if !ok || !a.refreshDue(sess) {
		if ok {
			sess = s.reissueCookie(r, sess)
		}
		return sess, ok
	}
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()
	sess, ok = a.session(r)
	if !ok || !a.refreshDue(sess) {
		if ok {
			sess = s.reissueCookie(r, sess)
		}
		return sess, ok
	}
	cur, alive, reason := a.refresh(r.Context(), sess.sid, hasSessionCookie(r))
	if !alive {
		s.audit(r.Context(), actorOf(s.userOf(sess)), "session.revoked", "", reason)
		return nil, false
	}
	if cur.sid != sess.sid {
		s.audit(r.Context(), actorOf(s.userOf(cur)), "session.rotated", "", "reason=role-change")
	}
	return s.reissueCookie(r, cur), true
}

func hasSessionCookie(r *http.Request) bool {
	_, err := r.Cookie(sessionCookie)
	return err == nil
}

func grantsKey(g []Grant) string {
	keys := make([]string, len(g))
	for i, x := range g {
		repos := slices.Clone(x.Repos)
		slices.Sort(repos)
		keys[i] = x.Role + "|" + x.Source + "|" + strings.Join(repos, ",")
	}
	slices.Sort(keys)
	return strings.Join(keys, ";")
}

func sameGrants(a, b []Grant) bool {
	return grantsKey(a) == grantsKey(b)
}

func (s *Server) reissueCookie(r *http.Request, sess *session) *session {
	a := s.opt.Auth
	if !hasSessionCookie(r) || a.requestSID(r) == sess.sid {
		return sess
	}
	if slot, ok := r.Context().Value(httpx.CookieSlotKey{}).(*httpx.CookieSlot); ok {
		value := sess.sid + "|" + strconv.FormatInt(sess.exp.Unix(), 10)
		slot.Set(a.cookie(sessionCookie, a.sign(value), sess.exp.Sub(a.now())))
	}
	return sess
}
