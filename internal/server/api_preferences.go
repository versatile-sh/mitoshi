package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	preferencesRate  = 2
	preferencesBurst = 20
	localUserKey     = "local"
)

func (s *Server) registerPreferences(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/me/preferences", s.handlePreferencesGet)
	mux.HandleFunc("PUT /api/me/preferences", s.handlePreferencesPut)
}

func (s *Server) preferenceStore() store.Preferences {
	if s.opt.Auth == nil && s.opt.Mode != ModeLocal {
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

func (s *Server) preferencesAvailable() bool { return s.preferenceStore() != nil }

type preferenceOwner struct {
	store store.Preferences
	key   string
	actor string
}

func (s *Server) preferenceOwner(w http.ResponseWriter, r *http.Request) (preferenceOwner, bool) {
	st := s.preferenceStore()
	if st == nil {
		writeProblem(w, r, http.StatusNotFound, "preferences are not stored by this server")
		return preferenceOwner{}, false
	}
	if s.opt.Auth == nil {
		return preferenceOwner{store: st, key: localUserKey, actor: localUserKey}, true
	}
	sess, ok := s.liveSession(r)
	switch {
	case !ok:
		writeProblem(w, r, http.StatusUnauthorized, "login required")
		return preferenceOwner{}, false
	case !sess.linked:
		writeProblemCode(w, r, http.StatusForbidden, model.CodeNotLinked, msgLinkRequired)
		return preferenceOwner{}, false
	}
	subject := sess.sub
	if subject == "" {
		subject = strings.ToLower(sess.login)
	}
	return preferenceOwner{
		store: st,
		key:   sess.provider + "\x00" + subject,
		actor: actorOf(s.userOf(sess)),
	}, true
}

func decodePreferences(raw []byte) model.Preferences {
	p := model.EmptyPreferences()
	if json.Unmarshal(raw, &p) != nil {
		return model.EmptyPreferences()
	}
	if p.Favourites == nil {
		p.Favourites = []string{}
	}
	if p.Categories == nil {
		p.Categories = []model.Category{}
	}
	return p
}

func preferencesDigest(p model.Preferences) string {
	p.UpdatedAt = nil
	raw, _ := json.Marshal(p)
	return fingerprint(string(raw))
}

func (s *Server) loadPreferences(ctx context.Context, o preferenceOwner) (model.Preferences, bool, error) {
	raw, found, err := o.store.GetPreferences(ctx, o.key)
	if err != nil || !found {
		return model.EmptyPreferences(), false, err
	}
	return decodePreferences(raw), true, nil
}

func (s *Server) handlePreferencesGet(w http.ResponseWriter, r *http.Request) {
	o, ok := s.preferenceOwner(w, r)
	if !ok {
		return
	}
	p, _, err := s.loadPreferences(r.Context(), o)
	if err != nil {
		s.log.Warn("preferences read failed", "err", err.Error())
		writeProblem(w, r, http.StatusInternalServerError, "preferences could not be read")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handlePreferencesPut(w http.ResponseWriter, r *http.Request) {
	o, ok := s.preferenceOwner(w, r)
	if !ok || !s.mutationAllowed(w, r) {
		return
	}
	if !s.prefLimit.allow(o.key) {
		w.Header().Set("Retry-After", "1")
		writeProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	var in model.Preferences
	if !decodeJSON(w, r, model.MaxPreferencesBytes, true, &in, "the body is not a valid preferences document") {
		return
	}
	next, issues := in.Normalize()
	if len(issues) > 0 {
		errs := make([]fieldError, len(issues))
		for i, is := range issues {
			errs[i] = fieldError{Field: is.Field, Message: is.Message}
		}
		s.writeValidation(w, r, applyResult{detail: "the preferences are not valid", errs: errs})
		return
	}
	ctx := context.WithoutCancel(r.Context())
	prev, found, err := s.loadPreferences(ctx, o)
	if err != nil {
		s.log.Warn("preferences read failed", "err", err.Error())
		writeProblem(w, r, http.StatusInternalServerError, "preferences could not be read")
		return
	}
	before, after := preferencesDigest(prev), preferencesDigest(next)
	if found && before == after {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, prev)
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
		writeProblem(w, r, http.StatusInternalServerError, "preferences could not be saved")
		return
	}
	detail := "favourites=" + strconv.Itoa(len(next.Favourites)) + " categories=" + strconv.Itoa(len(next.Categories)) +
		" before_digest=" + before + " after_digest=" + after
	if !s.auditRequired(w, r, ctx, o.actor, "preferences.update", "preferences", detail) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, next)
}
