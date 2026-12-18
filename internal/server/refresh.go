package server

import (
	"context"
	"errors"
	"net/http"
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
	a.init()
	a.mu.Lock()
	old := a.sessions[sid]
	a.mu.Unlock()
	if old == nil {
		return nil, false, "session gone"
	}
	next := *old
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
	a.mu.Lock()
	if a.sessions[sid] == old {
		a.sessions[sid] = &next
	}
	a.mu.Unlock()
	return &next, true, ""
}

func (s *Server) liveSession(r *http.Request) (*session, bool) {
	a := s.opt.Auth
	sess, ok := a.session(r)
	if !ok || !a.refreshDue(sess) {
		return sess, ok
	}
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()
	sess, ok = a.session(r)
	if !ok || !a.refreshDue(sess) {
		return sess, ok
	}
	cur, alive, reason := a.Refresh(r.Context(), sess.sid)
	if !alive {
		s.audit(r.Context(), actorOf(s.userOf(sess)), "session.revoked", "", reason)
		return nil, false
	}
	return cur, true
}
