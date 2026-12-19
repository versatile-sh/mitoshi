package settingsapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/orgscope"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

const maxOrgsBody = 8 << 10

type orgOwnerView struct {
	Login string `json:"login"`
	Repos int    `json:"repos"`
}

type orgsView struct {
	Owners       []orgOwnerView `json:"owners"`
	Partial      bool           `json:"partial"`
	OwnersError  string         `json:"owners_error,omitempty"`
	Selected     []string       `json:"selected"`
	Chosen       bool           `json:"chosen"`
	Version      int            `json:"version"`
	Persisted    bool           `json:"persisted"`
	Pinned       bool           `json:"pinned"`
	PinnedReason string         `json:"pinned_reason,omitempty"`
}

type orgsPut struct {
	Version int      `json:"version"`
	Owners  []string `json:"owners"`
}

// MountOrgs registers the organization scope endpoints; both need the settings administrator action.
func (s *Handlers) MountOrgs(mux httpx.Router) {
	mux.HandleFunc("GET /api/settings/orgs", s.handleOrgsGet)
	mux.HandleFunc("PUT /api/settings/orgs", s.handleOrgsPut)
}

func (s *Handlers) orgScope() *orgscope.Scope {
	if s.Ctl == nil {
		return nil
	}
	return s.Ctl.h.OrgScope
}

func (s *Handlers) orgsViewOf(r *http.Request) orgsView {
	sc := s.orgScope()
	v := sc.View()
	out := orgsView{Owners: []orgOwnerView{}, Selected: append([]string{}, v.Owners...), Chosen: v.Chosen, Version: v.Version, Pinned: v.Pinned, Persisted: s.Ctl.h.OrgPersisted}
	if v.Pinned {
		out.PinnedReason = s.Ctl.h.OrgPinnedBy
	}
	if s.Ctl.h.OrgOwners == nil {
		out.OwnersError = "this server does not discover repositories, so there is no organization list"
		return out
	}
	var sess *auth.Session
	if s.opt.Auth != nil {
		sess, _ = s.sessions.LiveSession(r)
	}
	owners, err := s.Ctl.h.OrgOwners(r, sess)
	if err != nil {
		out.OwnersError = "GitHub did not return the organization list; try again in a moment"
	}
	for _, o := range owners.List {
		out.Owners = append(out.Owners, orgOwnerView{Login: o.Login, Repos: o.Repos})
	}
	out.Partial = owners.Partial
	return out
}

func (s *Handlers) handleOrgsGet(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.G.SettingsActor(w, r); !ok {
		return
	}
	if s.orgScope() == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, s.orgsViewOf(r))
}

func (s *Handlers) handleOrgsPut(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.G.SettingsActor(w, r)
	if !ok || !s.G.MutationAllowed(w, r) {
		return
	}
	sc := s.orgScope()
	if sc == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	var body orgsPut
	if !httpx.DecodeJSON(w, r, maxOrgsBody, true, &body, "the body is not a valid organization choice") {
		return
	}
	ctx := guard.WithActor(context.WithoutCancel(r.Context()), actor)
	var auditFailed bool
	_, err := sc.Set(ctx, actor, body.Owners, body.Version, func(before, after settings.Record) error {
		detail := "org_scope version=" + strconv.Itoa(after.Version) + " before_digest=" + before.Digest + " after_digest=" + after.Digest
		if err := s.G.Err(ctx, actor, "settings.update", "settings", detail); err != nil {
			auditFailed = true
			return err
		}
		return nil
	})
	switch {
	case errors.Is(err, orgscope.ErrPinned):
		httpx.WriteProblem(w, r, http.StatusConflict, "the organization scope is fixed by the server configuration")
	case errors.Is(err, settings.ErrConflict):
		httpx.WriteProblem(w, r, http.StatusConflict, "the organization choice changed since you loaded it; reload and retry")
	case auditFailed:
		s.metrics.AuditFailed.Add(1)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the change could not be recorded in the audit log")
	case err != nil && errors.Is(err, orgscope.ErrInvalid):
		httpx.WriteValidation(w, r, "the organization choice is not valid", []httpx.FieldError{{Field: "owners", Message: err.Error()}})
	case err != nil:
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the organization choice could not be saved")
	default:
		httpx.WriteJSON(w, http.StatusOK, s.orgsViewOf(r))
	}
}
