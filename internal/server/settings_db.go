package server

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
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

const (
	settingsCheckEvery = 30 * time.Second
	settingsKeyTimeout = 10 * time.Second
)

type actorCtxKey struct{}

func withActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, actorCtxKey{}, actor)
}

func actorFrom(ctx context.Context) string {
	if a, ok := ctx.Value(actorCtxKey{}).(string); ok && a != "" {
		return a
	}
	return "system"
}

// SettingsValidators returns the validator of every settings key, so the database accepts exactly what the file path accepts.
func SettingsValidators(env config.Env) map[string]func(scope string, body []byte) error {
	check := map[string]func(string, []byte) error{
		settings.KeyBindings: ValidateBindingsDocument,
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

func newSettingsDB(h SettingsHooks) *settingsDB {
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

// LoadSettings reads the stored detector, polling and dashboard documents and overlays them on the file configuration; a key the file already sets stays the file's.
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

func (c *settingsCtl) dbManaged(keys ...string) string {
	for _, k := range keys {
		if c.db.managed[k] {
			return k
		}
	}
	return ""
}

func detectorsBody(cfg *config.Config, current []byte) ([]byte, error) {
	doc := map[string]any{"disable": append([]string{}, cfg.Disable...), "thresholds": cfg.Thresholds}
	if cfg.Thresholds == nil {
		doc["thresholds"] = map[string]map[string]float64{}
	}
	if len(current) > 0 {
		var old map[string]json.RawMessage
		if json.Unmarshal(current, &old) == nil {
			if rules, ok := old["rules"]; ok {
				doc["rules"] = rules
			}
		}
	}
	return json.Marshal(doc)
}

func pollingBody(p config.Polling) ([]byte, error) {
	doc := map[string]int{}
	for k, v := range map[string]int{"fast_s": p.FastS, "slow_s": p.SlowS, "reconcile_s": p.ReconcileS, "idle_max_s": p.IdleMaxS} {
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

func (c *settingsCtl) commitDB(ctx context.Context, next *config.Config, res *applyResult, repos []string, actor string, audit func(res applyResult) error) {
	db := c.db
	var writes []settings.Write
	if changedWith(res.changed, "detectors.", "general.history_runs") {
		if k := c.dbManaged(settings.KeyDetectors); k != "" {
			res.status, res.detail = http.StatusConflict, "detectors are managed by the file: change them in the configuration file"
			return
		}
		cur, _, err := db.store.Get(ctx, settings.GlobalScope, settings.KeyDetectors)
		if err != nil {
			res.status, res.detail = http.StatusInternalServerError, "the settings could not be read"
			return
		}
		body, err := detectorsBody(next, cur.Body)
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
	if len(writes) == 0 {
		res.status, res.detail = http.StatusConflict, "these settings are managed by the file"
		return
	}
	res.after = settingsDigest(next, repos)
	if audit != nil {
		writes[0].Record = func(_, _ settings.Record) error {
			if err := audit(*res); err != nil {
				return errAuditFailed
			}
			res.audited = true
			return nil
		}
	}
	recs, err := db.store.PutAll(ctx, writes)
	switch {
	case errors.Is(err, errAuditFailed):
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
	c.cfg = next
}

func (c *settingsCtl) reloadLocked(ctx context.Context) error {
	db := c.db
	eff, versions, err := LoadSettings(ctx, db.store, db.base, db.env)
	if err != nil {
		return err
	}
	if sameVersions(versions, db.versions) {
		return nil
	}
	db.versions = versions
	c.applyLive(eff, nil, nil)
	c.cfg = eff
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
func (c *settingsCtl) Reload(ctx context.Context) error {
	if c.db == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reloadLocked(ctx)
}

// Watch reloads on a notification and every 30 seconds until ctx ends, so a missed notification costs at most one check.
func (c *settingsCtl) Watch(ctx context.Context, log func(error)) {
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
	t := time.NewTicker(settingsCheckEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-t.C:
		}
		rctx, cancel := context.WithTimeout(ctx, settingsKeyTimeout)
		if err := c.Reload(rctx); err != nil && log != nil {
			log(err)
		}
		cancel()
	}
}

func (c *settingsCtl) dbView() (versions map[string]int, managed []string) {
	versions = map[string]int{}
	for k, v := range c.db.versions {
		versions[k] = v
	}
	managed = c.db.base.ManagedByFile()
	return versions, managed
}

func (c *settingsCtl) liveDashboard() (config.Dashboard, bool) {
	if c == nil || c.db == nil {
		return config.Dashboard{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.Dashboard, true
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

func (s *Server) handleSettingsVersions(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.settingsActor(w, r); !ok {
		return
	}
	db := s.settings.db
	key := r.URL.Query().Get("key")
	if db == nil || !slices.Contains(config.SettingKeys(), key) {
		writeProblem(w, r, http.StatusNotFound, "no versioned settings for this key")
		return
	}
	hist, err := db.store.History(r.Context(), settings.GlobalScope, key, 50)
	if err != nil {
		writeProblem(w, r, http.StatusInternalServerError, "the history could not be read")
		return
	}
	out := versionsView{Key: key, Versions: make([]versionRow, len(hist))}
	for i, h := range hist {
		out.Versions[i] = versionRow{Version: h.Version, Digest: h.Digest, Actor: h.Actor, CreatedAt: h.CreatedAt}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSettingsRollback(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.settingsActor(w, r)
	if !ok || !s.mutationAllowed(w, r) {
		return
	}
	var body struct {
		Key             string `json:"key"`
		Version         int    `json:"version"`
		ExpectedVersion int    `json:"expected_version"`
	}
	if !decodeJSON(w, r, maxSettingsBody, true, &body, "the body is not a valid rollback") {
		return
	}
	c := s.settings
	if c.db == nil || !slices.Contains(config.SettingKeys(), body.Key) {
		writeProblem(w, r, http.StatusNotFound, "no versioned settings for this key")
		return
	}
	if c.db.managed[body.Key] {
		writeProblem(w, r, http.StatusConflict, "settings are managed by the file: change them in the configuration file")
		return
	}
	ctx := context.WithoutCancel(r.Context())
	c.mu.Lock()
	rec, err := c.db.store.Rollback(ctx, settings.GlobalScope, body.Key, body.Version, settings.Write{
		Expected: body.ExpectedVersion, Actor: actor,
		Record: func(prev, next settings.Record) error {
			detail := "key=" + body.Key + " from=" + strconv.Itoa(body.Version) + " version=" + strconv.Itoa(next.Version) +
				" before_digest=" + prev.Digest + " after_digest=" + next.Digest
			if s.auditErr(ctx, actor, "settings.rollback", "settings", detail) != nil {
				return errAuditFailed
			}
			return nil
		},
	})
	if err == nil {
		err = c.reloadLocked(ctx)
	}
	c.mu.Unlock()
	switch {
	case errors.Is(err, errAuditFailed):
		s.metrics.auditFailed.Add(1)
		writeProblem(w, r, http.StatusInternalServerError, "the change could not be recorded in the audit log")
	case errors.Is(err, settings.ErrConflict):
		writeProblem(w, r, http.StatusConflict, "the settings were changed by someone else; reload and try again")
	case errors.Is(err, settings.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "that version does not exist")
	case err != nil:
		writeProblem(w, r, http.StatusInternalServerError, "the rollback could not be applied")
	default:
		if c.db.notify != nil {
			c.db.notify.Publish(state.TopicSettings, settings.GlobalScope+"/"+rec.Key)
		}
		writeJSON(w, http.StatusOK, s.settings.view(r.Context(), s.opt.Mode, s.caches()))
	}
}
