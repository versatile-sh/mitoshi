package settingsapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	preferencesRate  = 2
	preferencesBurst = 20
	// LocalUserKey is the preferences owner of a local, single-user serve.
	LocalUserKey = "local"
)

// MountPreferences registers the per-user preferences routes.
func (s *Handlers) MountPreferences(mux httpx.Router) {
	mux.HandleFunc("GET /api/me/preferences", s.handlePreferencesGet)
	mux.HandleFunc("PUT /api/me/preferences", s.handlePreferencesPut)
}

func (s *Handlers) preferenceStore() store.Preferences {
	if s.opt.Auth == nil && s.opt.Mode != core.ModeLocal {
		return nil
	}
	if s.opt.Auth == nil {
		if p, ok := s.deps.LocalStore.(store.Preferences); ok {
			return p
		}
	}
	p, _ := s.deps.Store.(store.Preferences)
	return p
}

// PreferencesAvailable reports whether this server stores per-user preferences.
func (s *Handlers) PreferencesAvailable() bool { return s.preferenceStore() != nil }

type preferenceOwner struct {
	store store.Preferences
	key   string
	actor string
}

func (s *Handlers) preferenceOwner(w http.ResponseWriter, r *http.Request) (preferenceOwner, bool) {
	st := s.preferenceStore()
	if st == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "preferences are not stored by this server")
		return preferenceOwner{}, false
	}
	if s.opt.Auth == nil {
		return preferenceOwner{store: st, key: LocalUserKey, actor: LocalUserKey}, true
	}
	sess, ok := s.admitted(w, r)
	if !ok {
		return preferenceOwner{}, false
	}
	return preferenceOwner{
		store: st,
		key:   sess.Person(),
		actor: auth.ActorOf(s.G.UserOf(sess)),
	}, true
}

func (s *Handlers) admitted(w http.ResponseWriter, r *http.Request) (*auth.Session, bool) {
	sess, ok := s.sessions.LiveSession(r)
	switch {
	case !ok:
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
		return nil, false
	case !sess.Admitted():
		httpx.WriteProblemCode(w, r, http.StatusForbidden, model.CodeNotLinked, guard.MsgLinkRequired)
		return nil, false
	}
	return sess, true
}

func decodePreferences(raw []byte) model.Preferences {
	p := model.EmptyPreferences()
	if json.Unmarshal(raw, &p) != nil {
		return model.EmptyPreferences()
	}
	if p.Favourites == nil {
		p.Favourites = []string{}
	}
	return p
}

func preferencesDigest(p model.Preferences) string {
	p.UpdatedAt = nil
	raw, _ := json.Marshal(p)
	return httpx.Fingerprint(string(raw))
}

func (s *Handlers) loadPreferences(ctx context.Context, o preferenceOwner) (model.Preferences, bool, error) {
	raw, found, err := o.store.GetPreferences(ctx, o.key)
	if err != nil || !found {
		return model.EmptyPreferences(), false, err
	}
	return decodePreferences(raw), true, nil
}

func (s *Handlers) handlePreferencesGet(w http.ResponseWriter, r *http.Request) {
	o, ok := s.preferenceOwner(w, r)
	if !ok {
		return
	}
	p, _, err := s.loadPreferences(r.Context(), o)
	if err != nil {
		s.log.Warn("preferences read failed", "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "preferences could not be read")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, p)
}

func (s *Handlers) handlePreferencesPut(w http.ResponseWriter, r *http.Request) {
	o, ok := s.preferenceOwner(w, r)
	if !ok || !s.G.MutationAllowed(w, r) {
		return
	}
	if !s.prefLimit.Allow(o.key) {
		w.Header().Set("Retry-After", "1")
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	var in model.Preferences
	if !httpx.DecodeJSON(w, r, model.MaxPreferencesBytes, true, &in, "the body is not a valid preferences document") {
		return
	}
	next, issues := in.Normalize()
	if len(issues) > 0 {
		errs := make([]httpx.FieldError, len(issues))
		for i, is := range issues {
			errs[i] = httpx.FieldError{Field: is.Field, Message: is.Message}
		}
		httpx.WriteValidation(w, r, "the preferences are not valid", errs)
		return
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	prev, found, err := s.loadPreferences(ctx, o)
	if err != nil {
		s.log.Warn("preferences read failed", "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "preferences could not be read")
		return
	}
	if next.Boards == nil {
		next.Boards = prev.Boards
	}
	before, after := preferencesDigest(prev), preferencesDigest(next)
	if found && before == after {
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, prev)
		return
	}
	now := s.now().UTC()
	next.UpdatedAt = &now
	raw, err := json.Marshal(next)
	if err == nil {
		err = o.store.PutPreferences(ctx, o.key, raw)
	}
	if err != nil {
		s.log.Warn("preferences write failed", "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "preferences could not be saved")
		return
	}
	detail := "favourites=" + strconv.Itoa(len(next.Favourites)) + " boards=" + strconv.Itoa(next.Boards.Count()) +
		" before_digest=" + before + " after_digest=" + after
	if !s.G.Required(w, r, ctx, o.actor, "preferences.update", "preferences", detail) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, next)
}
