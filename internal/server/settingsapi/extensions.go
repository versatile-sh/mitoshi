package settingsapi

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/extension"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

const maxSwitchBody = 1 << 10

// Extensions connects the page of the extensions to the ones of this process. View and Current wait for a change that is being applied, so they lack none
// that already works. Look reads the folder again, every file of it when all is set, and Kept says that a switch outlives the process.
type Extensions struct {
	View    func() extension.View
	Current func() *extension.Set
	Kept    bool
	Look    func(all bool) error
	Switch  func(ctx context.Context, actor, name string, on bool, audit func() error) error
}

type extensionView struct {
	extension.Status
	Pinned bool `json:"pinned"`
}

type extensionsView struct {
	Enabled    bool                 `json:"enabled"`
	Dir        string               `json:"dir"`
	Exists     bool                 `json:"exists"`
	Secrets    string               `json:"secrets"`
	Programs   bool                 `json:"programs"`
	PinnedOnly bool                 `json:"pinned_only"`
	Kept       bool                 `json:"kept"`
	LookedAt   time.Time            `json:"looked_at"`
	Problem    string               `json:"problem,omitempty"`
	Extensions []extensionView      `json:"extensions"`
	Templates  []extension.Template `json:"templates"`
}

type extensionPatch struct {
	Enabled *bool `json:"enabled"`
}

// MountExtensions registers the endpoints of the extensions; all of them need the settings administrator action.
func (s *Handlers) MountExtensions(mux httpx.Router) {
	mux.HandleFunc("GET /api/extensions", s.handleExtensions)
	mux.HandleFunc("POST /api/extensions/reload", s.handleExtensionsReload)
	mux.HandleFunc("PATCH /api/extensions/{name}", s.handleExtensionSwitch)
}

func (s *Handlers) extensions(w http.ResponseWriter, r *http.Request) *Extensions {
	if s.Ctl == nil || s.Ctl.h.Extensions == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return nil
	}
	return s.Ctl.h.Extensions
}

func (s *Handlers) readable(r *http.Request) func(repo string) bool {
	if s.opt.Auth == nil {
		return func(string) bool { return true }
	}
	known := map[string]bool{}
	return func(repo string) bool {
		ok, asked := known[repo]
		if !asked {
			code, _ := s.G.CheckWith(r, repo, false, rbac.ActionReadRuns)
			ok = code == 0
			known[repo] = ok
		}
		return ok
	}
}

func (s *Handlers) writeExtensions(w http.ResponseWriter, r *http.Request, x *Extensions) {
	at := x.View()
	v := extensionsView{
		Enabled: at.Dir != "", Dir: at.Dir, Secrets: at.Policy.Secrets, Programs: at.Policy.Programs, PinnedOnly: at.Policy.PinnedOnly, Kept: x.Kept,
		LookedAt: at.LookedAt.UTC(), Problem: at.Problem, Extensions: make([]extensionView, 0, len(at.List)), Templates: extension.Templates(),
	}
	if st, err := os.Stat(at.Dir); err == nil {
		v.Exists = st.IsDir()
	}
	readable := s.readable(r)
	for _, e := range at.List {
		e.Did.Recent = slices.DeleteFunc(e.Did.Recent, func(d extension.Deed) bool { return d.Repo != "" && !readable(d.Repo) })
		v.Extensions = append(v.Extensions, extensionView{Status: e, Pinned: at.Policy.Pins[e.Name] != ""})
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, v)
}

func (s *Handlers) handleExtensions(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.G.SettingsActor(w, r); !ok {
		return
	}
	if x := s.extensions(w, r); x != nil {
		s.writeExtensions(w, r, x)
	}
}

func (s *Handlers) handleExtensionsReload(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.G.SettingsActor(w, r)
	if !ok || !s.G.MutationAllowed(w, r) {
		return
	}
	x := s.extensions(w, r)
	if x == nil {
		return
	}
	if err := x.Look(true); err != nil {
		httpx.WriteProblem(w, r, http.StatusConflict, "the extensions were not applied, the last ones stay: "+fileErrors(err)[0].text())
		return
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	if !s.G.Required(w, r, ctx, actor, "extension.reload", "extensions", "extensions="+strconv.Itoa(len(x.View().List))) {
		return
	}
	s.writeExtensions(w, r, x)
}

func (s *Handlers) handleExtensionSwitch(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.G.SettingsActor(w, r)
	if !ok || !s.G.MutationAllowed(w, r) {
		return
	}
	x := s.extensions(w, r)
	if x == nil {
		return
	}
	var body extensionPatch
	if !httpx.DecodeJSON(w, r, maxSwitchBody, true, &body, "the body is not a valid change of an extension") {
		return
	}
	name := r.PathValue("name")
	at := x.View()
	i := slices.IndexFunc(at.List, func(e extension.Status) bool { return e.Name == name })
	if i < 0 {
		httpx.WriteProblem(w, r, http.StatusNotFound, "there is no such extension in the folder")
		return
	}
	if body.Enabled == nil {
		httpx.WriteValidation(w, r, "nothing was changed", []httpx.FieldError{{Field: "enabled", Message: "is needed: true or false"}})
		return
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	var auditFailed bool
	err := x.Switch(ctx, actor, name, *body.Enabled, func() error {
		err := s.G.Err(ctx, actor, "extension.switch", name, "enabled="+strconv.FormatBool(*body.Enabled)+" digest="+at.List[i].Digest)
		auditFailed = err != nil
		return err
	})
	switch {
	case auditFailed:
		s.metrics.AuditFailed.Add(1)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the change could not be recorded in the audit log")
	case errors.Is(err, settings.ErrConflict):
		httpx.WriteProblem(w, r, http.StatusConflict, "somebody else switched an extension at the same moment; try again")
	case err != nil:
		s.log.Warn("an extension was not switched", "extension", name, "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the switch could not be saved")
	default:
		s.writeExtensions(w, r, x)
	}
}
