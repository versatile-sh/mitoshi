package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const defaultRefreshEvery = 5 * time.Minute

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
	return s.gen != a.Bindings.Gen() || !a.now().Before(s.refreshed.Add(a.refreshEvery()))
}

func (a *Auth) dropSID(sid, login string) {
	a.mu.Lock()
	delete(a.sessions, sid)
	a.mu.Unlock()
	if login != "" {
		a.PurgeUser(login)
	}
}

// Refresh re-reads the GitHub membership of one session and re-resolves its bindings.
// It drops the session and reports false when the token was revoked or no binding matches any more.
func (a *Auth) Refresh(ctx context.Context, sid string) (*session, bool, string) {
	return a.refresh(ctx, sid, false)
}

func (a *Auth) refresh(ctx context.Context, sid string, rotate bool) (*session, bool, string) {
	a.init()
	a.mu.Lock()
	old := a.sessions[sid]
	var next session
	if old != nil {
		next = *old
	}
	a.mu.Unlock()
	if old == nil {
		return nil, false, "session gone"
	}
	intervalDue := !a.now().Before(old.refreshed.Add(a.refreshEvery()))
	if intervalDue {
		if err := a.loadMembership(ctx, &next); err != nil && errors.Is(err, errTokenRevoked) {
			a.dropSID(sid, old.login)
			return nil, false, "github token revoked"
		}
		next.refreshed = a.now()
	}
	if a.Bindings != nil {
		next.grants = a.resolveGrants(&next)
		next.gen = a.Bindings.Gen()
		if len(next.grants) == 0 && old.linked {
			a.dropSID(sid, old.login)
			return nil, false, "no binding matches any more"
		}
	}
	rotated := rotate && !sameGrants(old.grants, next.grants)
	a.mu.Lock()
	if a.sessions[sid] == old {
		next.seen = old.seen
		if rotated {
			next.sid = randomToken(24)
			delete(a.sessions, sid)
			now := a.now()
			for k, v := range a.rotated {
				if !now.Before(v.until) {
					delete(a.rotated, k)
				}
			}
			a.rotated[sid] = rotation{sid: next.sid, until: now.Add(rotateGrace)}
		}
		a.sessions[next.sid] = &next
	}
	a.mu.Unlock()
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
	if slot, ok := r.Context().Value(cookieSlotKey{}).(*cookieSlot); ok {
		value := sess.sid + "|" + strconv.FormatInt(sess.exp.Unix(), 10)
		slot.set(a.cookie(sessionCookie, a.sign(value), sess.exp.Sub(a.now())))
	}
	return sess
}
