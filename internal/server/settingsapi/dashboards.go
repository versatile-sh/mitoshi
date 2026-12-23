package settingsapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/reach"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type dashboardRow struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Version   int64     `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
}

type dashboardList struct {
	CanShare bool           `json:"can_share"`
	List     []dashboardRow `json:"list"`
}

type dashboardPut struct {
	Version int64           `json:"version"`
	Name    string          `json:"name"`
	Root    model.BoardNode `json:"root"`
}

type dashboardDrop struct {
	Version int64 `json:"version"`
}

// MountDashboards registers the routes of the dashboards that everybody on the server sees.
func (s *Handlers) MountDashboards(mux httpx.Router) {
	mux.HandleFunc("GET /api/dashboards", s.handleDashboards)
	mux.HandleFunc("GET /api/dashboards/{id}", s.handleDashboardGet)
	mux.HandleFunc("PUT /api/dashboards/{id}", s.handleDashboardPut)
	mux.HandleFunc("DELETE /api/dashboards/{id}", s.handleDashboardDelete)
}

func (s *Handlers) dashboardStore() store.Dashboards {
	if s.opt.Auth == nil {
		return nil
	}
	d, _ := s.deps.Store.(store.Dashboards)
	return d
}

// SharesDashboards reports whether people on this server can share dashboards; a server without accounts has nobody to share with.
func (s *Handlers) SharesDashboards() bool { return s.dashboardStore() != nil }

func (s *Handlers) dashboards(w http.ResponseWriter, r *http.Request) (store.Dashboards, *auth.Session, bool) {
	st := s.dashboardStore()
	if st == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "this server shares no dashboards")
		return nil, nil, false
	}
	sess, ok := s.admitted(w, r)
	return st, sess, ok
}

func (s *Handlers) dashboardEditor(w http.ResponseWriter, r *http.Request) (st store.Dashboards, actor string, ok bool) {
	st, _, ok = s.dashboards(w, r)
	if !ok {
		return nil, "", false
	}
	if actor, ok = s.G.SessionActor(w, r, rbac.ActionShareDashboards, r.PathValue("id")); !ok || !s.G.MutationAllowed(w, r) {
		return nil, "", false
	}
	if !s.prefLimit.Allow("dashboards\x00" + actor) {
		w.Header().Set("Retry-After", "1")
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return nil, "", false
	}
	reach.AddTenant(r.Context(), rbac.SystemTenant)
	return st, actor, true
}

func (s *Handlers) mayShare(sess *auth.Session) bool {
	if t := sess.APIToken(); t != nil && !t.AllowsAction(rbac.ActionShareDashboards) {
		return false
	}
	return s.G.SystemDecision(s.G.UserOf(sess), rbac.ActionShareDashboards).Allow
}

func (s *Handlers) dashboardFailed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrDashboardChanged):
		httpx.WriteProblem(w, r, http.StatusConflict, "somebody changed this dashboard since you opened it; read it again")
	case errors.Is(err, store.ErrDashboardsFull):
		httpx.WriteValidation(w, r, "at most "+strconv.Itoa(model.MaxSharedBoards)+" dashboards can be shared; delete one first", nil)
	default:
		s.log.Warn("shared dashboards failed", "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the shared dashboards could not be read or saved")
	}
}

func (s *Handlers) readsRepos(r *http.Request) func(repo string) bool {
	known := map[string]bool{}
	return func(repo string) bool {
		key := strings.ToLower(repo)
		if _, asked := known[key]; !asked {
			code, _ := s.G.CheckWith(r, repo, false, rbac.ActionReadRuns)
			known[key] = code == 0
		}
		return known[key]
	}
}

func (s *Handlers) writeDashboard(w http.ResponseWriter, r *http.Request, status int, b model.SharedBoard) {
	reads := s.readsRepos(r)
	b.Root = b.Root.Each("root", func(_ string, p model.BoardNode) model.BoardNode {
		if p.Repo != "" && !reads(p.Repo) {
			p.Repo, p.Hidden = "", true
		}
		return p
	})
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, status, b)
}

func unhidden(n, have model.BoardNode) (named model.BoardNode, kept map[string]bool) {
	names := map[string]string{}
	for _, p := range have.Panels() {
		names[p.ID] = p.Repo
	}
	kept = map[string]bool{}
	named = n.Each("root", func(_ string, p model.BoardNode) model.BoardNode {
		if name := names[p.ID]; p.Hidden && p.Repo == "" && name != "" {
			p.Repo, p.Hidden, kept[p.ID] = name, false, true
		}
		return p
	})
	return named, kept
}

func (s *Handlers) checkedDashboard(r *http.Request, next, have model.SharedBoard) (model.SharedBoard, []httpx.FieldError) {
	root, kept := unhidden(next.Root, have.Root)
	next.Root = root
	next, issues := next.Normalize()
	errs := make([]httpx.FieldError, 0, len(issues))
	for _, is := range issues {
		errs = append(errs, httpx.FieldError{Field: is.Field, Message: is.Message})
	}
	if len(errs) > 0 {
		return next, errs
	}
	reads := s.readsRepos(r)
	next.Root.Each("root", func(at string, p model.BoardNode) model.BoardNode {
		if p.Repo != "" && !kept[p.ID] && !reads(p.Repo) {
			errs = append(errs, httpx.FieldError{Field: at + ".repo", Message: "must be a repository that you can read"})
		}
		return p
	})
	return next, errs
}

func dashboardDigest(b model.SharedBoard) string {
	if b.ID == "" {
		return httpx.Fingerprint("")
	}
	raw, _ := json.Marshal(b.Root)
	return httpx.Fingerprint(b.Name + "\x00" + string(raw))
}

func (s *Handlers) handleDashboards(w http.ResponseWriter, r *http.Request) {
	st, sess, ok := s.dashboards(w, r)
	if !ok {
		return
	}
	all, err := st.Dashboards(r.Context())
	if err != nil {
		s.dashboardFailed(w, r, err)
		return
	}
	out := dashboardList{CanShare: s.mayShare(sess), List: make([]dashboardRow, len(all))}
	for i, b := range all {
		out.List[i] = dashboardRow{ID: b.ID, Name: b.Name, Version: b.Version, UpdatedAt: b.UpdatedAt}
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Handlers) handleDashboardGet(w http.ResponseWriter, r *http.Request) {
	st, _, ok := s.dashboards(w, r)
	if !ok {
		return
	}
	b, found, err := st.Dashboard(r.Context(), r.PathValue("id"))
	switch {
	case err != nil:
		s.dashboardFailed(w, r, err)
	case !found:
		httpx.WriteProblem(w, r, http.StatusNotFound, "there is no shared dashboard with this id")
	default:
		s.writeDashboard(w, r, http.StatusOK, b)
	}
}

func (s *Handlers) handleDashboardPut(w http.ResponseWriter, r *http.Request) {
	st, actor, ok := s.dashboardEditor(w, r)
	if !ok {
		return
	}
	var body dashboardPut
	if !httpx.DecodeJSON(w, r, model.MaxSharedBoardBytes, true, &body, "the body is not a valid dashboard") {
		return
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	have, _, err := st.Dashboard(ctx, r.PathValue("id"))
	if err == nil && have.Version != body.Version {
		err = store.ErrDashboardChanged
	}
	if err != nil {
		s.dashboardFailed(w, r, err)
		return
	}
	next, errs := s.checkedDashboard(r, model.SharedBoard{ID: r.PathValue("id"), Name: body.Name, Root: body.Root, UpdatedAt: s.now()}, have)
	if len(errs) > 0 {
		httpx.WriteValidation(w, r, "the dashboard is not valid", errs)
		return
	}
	before, after := dashboardDigest(have), dashboardDigest(next)
	if before == after {
		s.writeDashboard(w, r, http.StatusOK, have)
		return
	}
	action, status := "dashboard.update", http.StatusOK
	if body.Version == 0 {
		action, status = "dashboard.share", http.StatusCreated
	}
	detail := "panels=" + strconv.Itoa(len(next.Root.Panels())) + " before_digest=" + before + " after_digest=" + after
	if !s.G.Required(w, r, ctx, actor, action, next.ID, detail) {
		return
	}
	if next, err = st.PutDashboard(ctx, next, body.Version); err != nil {
		s.dashboardFailed(w, r, err)
		return
	}
	s.writeDashboard(w, r, status, next)
}

func (s *Handlers) handleDashboardDelete(w http.ResponseWriter, r *http.Request) {
	st, actor, ok := s.dashboardEditor(w, r)
	if !ok {
		return
	}
	var body dashboardDrop
	if !httpx.DecodeJSON(w, r, model.MaxSharedBoardBytes, true, &body, "the body is not the version of a dashboard") {
		return
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	have, found, err := st.Dashboard(ctx, r.PathValue("id"))
	switch {
	case err != nil:
		s.dashboardFailed(w, r, err)
		return
	case !found:
		httpx.WriteProblem(w, r, http.StatusNotFound, "there is no shared dashboard with this id")
		return
	case have.Version != body.Version:
		s.dashboardFailed(w, r, store.ErrDashboardChanged)
		return
	}
	if !s.G.Required(w, r, ctx, actor, "dashboard.delete", have.ID, "before_digest="+dashboardDigest(have)) {
		return
	}
	if err := st.DropDashboard(ctx, have.ID, body.Version); err != nil {
		s.dashboardFailed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
