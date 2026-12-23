package settingsapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
	"github.com/versatile-sh/mitoshi/internal/server/retention"
)

// MaxSettingsBody caps a settings request body in bytes.
const MaxSettingsBody = 64 << 10

type settingsView struct {
	Mode           string         `json:"mode"`
	Writable       bool           `json:"writable"`
	ReadOnlyReason string         `json:"read_only_reason,omitempty"`
	File           string         `json:"file"`
	FileExists     bool           `json:"file_exists"`
	Source         string         `json:"source"`
	Versions       map[string]int `json:"versions,omitempty"`
	Managed        []string       `json:"managed,omitempty"`
	Config         fileView       `json:"config"`
	General        generalView    `json:"general"`
	Detectors      []detectorView `json:"detectors"`
	Data           dataView       `json:"data"`
	Tokens         tokensView     `json:"tokens"`
}

type generalView struct {
	Repos       []string    `json:"repos"`
	Found       []string    `json:"found,omitempty"`
	CanFollow   bool        `json:"can_follow"`
	Polling     pollingView `json:"polling"`
	HistoryRuns numView     `json:"history_runs"`
}

type pollingView struct {
	FastS int `json:"fast_s"`
	SlowS int `json:"slow_s"`
	MaxS  int `json:"max_s"`
}

type numView struct {
	Value   float64 `json:"value"`
	Default float64 `json:"default"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
}

type thresholdView struct {
	detect.ThresholdInfo
	Value  float64 `json:"value"`
	Custom bool    `json:"custom"`
}

type detectorView struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Category   string          `json:"category"`
	Summary    string          `json:"summary"`
	Samples    bool            `json:"samples,omitempty"`
	Describes  bool            `json:"describes,omitempty"`
	Fixed      string          `json:"fixed,omitempty"`
	Enabled    bool            `json:"enabled"`
	Thresholds []thresholdView `json:"thresholds"`
}

type storeView struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
}

type cacheView struct {
	Name    string `json:"name"`
	Entries int    `json:"entries"`
	TTLS    int    `json:"ttl_s"`
}

type dataView struct {
	Store     storeView       `json:"store"`
	Retention *retention.View `json:"retention"`
	Caches    []cacheView     `json:"caches"`
}

type githubTokenView struct {
	Source        string             `json:"source"`
	Configured    bool               `json:"configured"`
	Scopes        []string           `json:"scopes"`
	ScopesKnown   bool               `json:"scopes_known"`
	Reads         []github.ReadTried `json:"reads,omitempty"`
	RateRemaining *int               `json:"rate_remaining"`
	RateLimit     *int               `json:"rate_limit"`
	RateResetAt   *time.Time         `json:"rate_reset_at"`
	NoLimit       bool               `json:"no_limit,omitempty"`
	Error         string             `json:"error,omitempty"`
}

type ingestView struct {
	Configured bool   `json:"configured"`
	Path       string `json:"path"`
	CanRotate  bool   `json:"can_rotate"`
}

type tokensView struct {
	GitHub githubTokenView `json:"github"`
	Ingest ingestView      `json:"ingest"`
}

// Mount registers the settings routes.
func (s *Handlers) Mount(mux httpx.Router) {
	mux.HandleFunc("GET /api/settings", s.handleSettings)
	mux.HandleFunc("PATCH /api/settings", s.handleSettingsPatch)
	mux.HandleFunc("GET /api/settings/versions", s.handleSettingsVersions)
	mux.HandleFunc("POST /api/settings/rollback", s.handleSettingsRollback)
	mux.HandleFunc("POST /api/settings/ingest-token/rotate", s.handleRotateToken)
	mux.HandleFunc("POST /api/settings/cache/clear", s.handleClearCache)
	mux.HandleFunc("POST /api/settings/sinks/{name}/test", s.handleSinkTest)
	s.MountCost(mux)
	s.MountOrgs(mux)
	s.MountExtensions(mux)
}

func (s *Handlers) caches() []cacheView {
	return []cacheView{
		{Name: "Pull requests", Entries: s.cache.PRList.Size(), TTLS: int(memo.APICacheTTL / time.Second)},
		{Name: "Repository metadata", Entries: s.cache.Meta.Size(), TTLS: int(memo.APICacheTTL / time.Second)},
		{Name: "Runs", Entries: s.cache.Run.Size(), TTLS: int(memo.RunCacheTTL / time.Second)},
	}
}

func (s *Handlers) handleSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.G.SettingsActor(w, r); !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s.Ctl.view(r.Context(), s.opt.Mode, s.caches()))
}

func (s *Handlers) handleSettingsPatch(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.G.SettingsActor(w, r)
	if !ok || !s.G.MutationAllowed(w, r) {
		return
	}
	var p settingsPatch
	if !httpx.DecodeJSON(w, r, MaxSettingsBody, true, &p, "the body is not a valid settings patch") {
		return
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	var audit func(applyResult) error
	if s.Ctl.db != nil {
		audit = func(res applyResult) error {
			return s.G.Err(ctx, actor, "settings.update", "settings",
				strings.Join(res.changed, ",")+" before_digest="+res.before+" after_digest="+res.after)
		}
	}
	if err := s.catchUp(ctx); err != nil {
		httpx.WriteProblem(w, r, http.StatusConflict, "the configuration file has an error, so nothing was changed: "+fileErrors(err)[0].text())
		return
	}
	res := s.Ctl.apply(r.Context(), p, actor, audit)
	switch {
	case res.auditFailed:
		s.metrics.AuditFailed.Add(1)
		httpx.WriteProblem(w, r, res.status, res.detail)
		return
	case res.status == http.StatusUnprocessableEntity:
		httpx.WriteValidation(w, r, res.detail, res.errs)
		return
	case res.status != 0:
		httpx.WriteProblem(w, r, res.status, res.detail)
		return
	}
	s.syncAllowlist(p)
	if len(res.changed) > 0 && !res.audited {
		if !s.G.Required(w, r, ctx, actor, "settings.update", "settings",
			strings.Join(res.changed, ",")+" before_digest="+res.before+" after_digest="+res.after) {
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, s.Ctl.view(r.Context(), s.opt.Mode, s.caches()))
}

func (s *Handlers) syncAllowlist(p settingsPatch) {
	if p.General == nil || p.General.Repos == nil {
		return
	}
	followed := map[string]bool{}
	for _, r := range s.Ctl.Followed() {
		followed[strings.ToLower(r)] = true
	}
	for _, r := range p.General.Repos.Add {
		if followed[strings.ToLower(r)] {
			s.repos.Add(r)
		}
	}
	for _, r := range p.General.Repos.Remove {
		if !followed[strings.ToLower(r)] {
			s.repos.Remove(r)
		}
	}
}

func (s *Handlers) handleRotateToken(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.G.SettingsActor(w, r)
	if !ok || !s.G.MutationAllowed(w, r) {
		return
	}
	h := s.Ctl.h
	if h.PublishToken == nil {
		httpx.WriteProblem(w, r, http.StatusConflict, "the sampler ingest token is managed outside this process")
		return
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	before := httpx.Fingerprint(s.G.IngestToken())
	if !s.G.RotateIngestToken(h.PublishToken) {
		s.G.Audit(ctx, actor, "settings.ingest_token.rotate", "settings", "outcome=failed before_digest="+before)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the new token could not be written")
		return
	}
	if !s.G.Required(w, r, ctx, actor, "settings.ingest_token.rotate", "settings",
		"outcome=ok before_digest="+before+" after_digest="+httpx.Fingerprint(s.G.IngestToken())) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s.Ctl.view(r.Context(), s.opt.Mode, s.caches()))
}

func (s *Handlers) handleClearCache(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.G.SettingsActor(w, r)
	if !ok || !s.G.MutationAllowed(w, r) {
		return
	}
	entries := s.cache.Size()
	s.cache.Clear()
	ctx, done := httpx.Finish(r.Context())
	defer done()
	if !s.G.Required(w, r, ctx, actor, "settings.cache.clear", "settings", "entries_before="+strconv.Itoa(entries)+" entries_after=0") {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]cacheView{"caches": s.caches()})
}
