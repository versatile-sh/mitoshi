package settingsapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/extension"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/orgscope"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

// Validators returns the validator of every settings key, so the database accepts exactly what the file path accepts.
func Validators(env config.Env) map[string]func(scope string, body []byte) error {
	check := map[string]func(string, []byte) error{
		settings.KeyBindings: rbac.ValidateBindingsDocument,
		settings.KeyCost:     cost.ValidateDocument,
		settings.KeyOrgScope: orgscope.ValidateDocument,

		settings.KeyExtensions: extension.ValidateSwitches,
	}
	for _, key := range config.SettingKeys() {
		check[key] = func(_ string, body []byte) error { return config.ValidateSetting(key, body, env) }
	}
	return check
}

type settingsDB struct {
	store    settings.Store
	base     *config.Config
	env      config.Env
	notify   state.Notifier
	managed  map[string]bool
	versions map[string]int
}

func newSettingsDB(h Hooks) *settingsDB {
	base := h.Base
	if base == nil {
		base = config.Default()
	}
	d := &settingsDB{store: h.Store, base: base, env: h.Env, notify: h.Notify, managed: map[string]bool{}, versions: map[string]int{}}
	for _, k := range base.ManagedByFile() {
		d.managed[k] = true
	}
	for k, v := range h.Versions {
		d.versions[k] = v
	}
	return d
}

// LoadSettings reads the stored detector, polling, dashboard and sinks documents and overlays them on the file configuration; a key the file already sets stays the file's.
func LoadSettings(ctx context.Context, st settings.Store, base *config.Config, env config.Env) (*config.Config, map[string]int, error) {
	managed := map[string]bool{}
	for _, k := range base.ManagedByFile() {
		managed[k] = true
	}
	versions, err := st.Versions(ctx, settings.GlobalScope, config.SettingKeys()...)
	if err != nil {
		return nil, nil, err
	}
	docs := map[string][]byte{}
	for _, key := range config.SettingKeys() {
		if versions[key] == 0 || managed[key] {
			continue
		}
		rec, ok, err := st.Get(ctx, settings.GlobalScope, key)
		if err != nil {
			return nil, nil, err
		}
		if ok {
			docs[key] = rec.Body
			versions[key] = rec.Version
		}
	}
	eff, err := base.Overlay(docs, env)
	if err != nil {
		return nil, nil, err
	}
	return eff, versions, nil
}

func detectorsBody(cfg *config.Config) ([]byte, error) {
	doc := map[string]any{"disable": append([]string{}, cfg.Disable...), "thresholds": cfg.Thresholds}
	if cfg.Thresholds == nil {
		doc["thresholds"] = map[string]map[string]float64{}
	}
	if len(cfg.Rules) > 0 {
		doc["rules"] = cfg.Rules
	}
	return json.Marshal(doc)
}

func pollingBody(p config.Polling) ([]byte, error) {
	doc := map[string]any{}
	if p.Sync != "" {
		doc["sync"] = p.Sync
	}
	for k, v := range map[string]int{"fast_s": p.FastS, "slow_s": p.SlowS, "reconcile_s": p.ReconcileS, "idle_max_s": p.IdleMaxS, "hook_window_s": p.HookWindowS} {
		if v > 0 {
			doc[k] = v
		}
	}
	return json.Marshal(doc)
}

func changedWith(changed []string, prefixes ...string) bool {
	return slices.ContainsFunc(changed, func(c string) bool {
		for _, p := range prefixes {
			if strings.HasPrefix(c, p) {
				return true
			}
		}
		return false
	})
}

func (c *Ctl) commitDB(ctx context.Context, next *config.Config, res *applyResult, repos []string, actor string, audit func(res applyResult) error) {
	db := c.db
	var writes []settings.Write
	if changedWith(res.changed, "detectors.", "general.history_runs", "rules.") {
		if db.managed[settings.KeyDetectors] {
			res.status, res.detail = http.StatusConflict, "detectors are managed by the file: change them in the configuration file"
			return
		}
		body, err := detectorsBody(next)
		if err != nil {
			res.status, res.detail = http.StatusInternalServerError, "the settings could not be encoded"
			return
		}
		writes = append(writes, settings.Write{Scope: settings.GlobalScope, Key: settings.KeyDetectors, Expected: db.versions[settings.KeyDetectors], Body: body, Actor: actor})
	}
	if changedWith(res.changed, "general.polling") {
		if db.managed[settings.KeyPolling] {
			res.status, res.detail = http.StatusConflict, "polling is managed by the file: change it in the configuration file"
			return
		}
		body, err := pollingBody(next.Polling)
		if err != nil {
			res.status, res.detail = http.StatusInternalServerError, "the settings could not be encoded"
			return
		}
		writes = append(writes, settings.Write{Scope: settings.GlobalScope, Key: settings.KeyPolling, Expected: db.versions[settings.KeyPolling], Body: body, Actor: actor})
	}
	if changedWith(res.changed, "sinks.") {
		if db.managed[settings.KeySinks] {
			res.status, res.detail = http.StatusConflict, "sinks are managed by the file: change them in the configuration file"
			return
		}
		body, err := json.Marshal(map[string]any{"sinks": append([]notify.Spec{}, next.Sinks...)})
		if err != nil {
			res.status, res.detail = http.StatusInternalServerError, "the settings could not be encoded"
			return
		}
		writes = append(writes, settings.Write{Scope: settings.GlobalScope, Key: settings.KeySinks, Expected: db.versions[settings.KeySinks], Body: body, Actor: actor})
	}
	if len(writes) == 0 {
		res.status, res.detail = http.StatusConflict, "these settings are managed by the file"
		return
	}
	res.after = settingsDigest(next, repos)
	if audit != nil {
		writes[0].Record = func(_, _ settings.Record) error {
			if err := audit(*res); err != nil {
				return guard.ErrAuditFailed
			}
			res.audited = true
			return nil
		}
	}
	recs, err := db.store.PutAll(ctx, writes)
	switch {
	case errors.Is(err, guard.ErrAuditFailed):
		res.status, res.detail, res.auditFailed = http.StatusInternalServerError, "the change could not be recorded in the audit log", true
		return
	case errors.Is(err, settings.ErrConflict):
		_ = c.reloadLocked(ctx)
		res.status, res.detail = http.StatusConflict, "the settings were changed by someone else; reload and try again"
		return
	case err != nil:
		res.status, res.detail = http.StatusInternalServerError, "the settings could not be saved"
		return
	}
	for _, r := range recs {
		db.versions[r.Key] = r.Version
		if db.notify != nil {
			db.notify.Publish(state.TopicSettings, r.Scope+"/"+r.Key)
		}
	}
	c.applyLive(next, nil, nil)
	c.put(next)
}

func (c *Ctl) reloadLocked(ctx context.Context) error {
	db := c.db
	eff, versions, err := LoadSettings(ctx, db.store, db.base, db.env)
	if err != nil {
		return err
	}
	if sameVersions(versions, db.versions) {
		return nil
	}
	db.versions = versions
	c.reconfigure(eff)
	c.applyLive(eff, nil, nil)
	c.put(eff)
	return nil
}

func sameVersions(a, b map[string]int) bool {
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	for k, v := range b {
		if a[k] != v {
			return false
		}
	}
	return true
}

// Reload re-reads the stored settings and applies them when another replica saved a newer version.
func (c *Ctl) Reload(ctx context.Context) error {
	if c.db == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reloadLocked(ctx)
}

// Watch reloads on a notification and every 30 seconds until ctx ends, so a missed notification costs at most one check.
func (c *Ctl) Watch(ctx context.Context, log func(error)) {
	if c.db == nil {
		return
	}
	wake := make(chan struct{}, 1)
	if c.db.notify != nil {
		stop := c.db.notify.Subscribe(state.TopicSettings, func(string) {
			select {
			case wake <- struct{}{}:
			default:
			}
		})
		defer stop()
	}
	t := time.NewTicker(rbac.SettingsCheckEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-t.C:
		}
		rctx, cancel := context.WithTimeout(ctx, rbac.SettingsKeyTimeout)
		if err := c.Reload(rctx); err != nil && log != nil {
			log(err)
		}
		cancel()
	}
}

func (c *Ctl) dbView() (versions map[string]int, managed []string) {
	versions = map[string]int{}
	for k, v := range c.db.versions {
		versions[k] = v
	}
	managed = c.db.base.ManagedByFile()
	return versions, managed
}

// LiveDashboard returns the stored dashboard configuration when settings live in a database.
func (c *Ctl) LiveDashboard() (config.Dashboard, bool) {
	if c == nil || c.db == nil {
		return config.Dashboard{}, false
	}
	return c.Config().Dashboard, true
}

type versionsView struct {
	Key      string       `json:"key"`
	Versions []versionRow `json:"versions"`
}

type versionRow struct {
	Version   int       `json:"version"`
	Digest    string    `json:"digest"`
	Actor     string    `json:"actor"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Handlers) handleSettingsVersions(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.G.SettingsActor(w, r); !ok {
		return
	}
	db := s.Ctl.db
	key := r.URL.Query().Get("key")
	if db == nil || !slices.Contains(config.SettingKeys(), key) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "no versioned settings for this key")
		return
	}
	hist, err := db.store.History(r.Context(), settings.GlobalScope, key, 50)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the history could not be read")
		return
	}
	out := versionsView{Key: key, Versions: make([]versionRow, len(hist))}
	for i, h := range hist {
		out.Versions[i] = versionRow{Version: h.Version, Digest: h.Digest, Actor: h.Actor, CreatedAt: h.CreatedAt}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Handlers) handleSettingsRollback(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.G.SettingsActor(w, r)
	if !ok || !s.G.MutationAllowed(w, r) {
		return
	}
	var body struct {
		Key             string `json:"key"`
		Version         int    `json:"version"`
		ExpectedVersion int    `json:"expected_version"`
	}
	if !httpx.DecodeJSON(w, r, MaxSettingsBody, true, &body, "the body is not a valid rollback") {
		return
	}
	c := s.Ctl
	if c.db == nil || !slices.Contains(config.SettingKeys(), body.Key) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "no versioned settings for this key")
		return
	}
	if c.db.managed[body.Key] {
		httpx.WriteProblem(w, r, http.StatusConflict, "settings are managed by the file: change them in the configuration file")
		return
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	c.mu.Lock()
	rec, err := c.db.store.Rollback(ctx, settings.GlobalScope, body.Key, body.Version, settings.Write{
		Expected: body.ExpectedVersion, Actor: actor,
		Record: func(prev, next settings.Record) error {
			detail := "key=" + body.Key + " from=" + strconv.Itoa(body.Version) + " version=" + strconv.Itoa(next.Version) +
				" before_digest=" + prev.Digest + " after_digest=" + next.Digest
			if s.G.Err(ctx, actor, "settings.rollback", "settings", detail) != nil {
				return guard.ErrAuditFailed
			}
			return nil
		},
	})
	if err == nil {
		err = c.reloadLocked(ctx)
	}
	c.mu.Unlock()
	switch {
	case errors.Is(err, guard.ErrAuditFailed):
		s.metrics.AuditFailed.Add(1)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the change could not be recorded in the audit log")
	case errors.Is(err, settings.ErrConflict):
		httpx.WriteProblem(w, r, http.StatusConflict, "the settings were changed by someone else; reload and try again")
	case errors.Is(err, settings.ErrNotFound):
		httpx.WriteProblem(w, r, http.StatusNotFound, "that version does not exist")
	case err != nil:
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the rollback could not be applied")
	default:
		if c.db.notify != nil {
			c.db.notify.Publish(state.TopicSettings, settings.GlobalScope+"/"+rec.Key)
		}
		httpx.WriteJSON(w, http.StatusOK, s.Ctl.view(r.Context(), s.opt.Mode, s.caches()))
	}
}
