package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

const (
	probeTTL         = 30 * time.Second
	checkRepoLimit   = 8 * time.Second
	maxReposPerPatch = 20
	historyKey       = "history_runs"
)

// SettingsHooks connects the settings API to the running process; a nil hook disables the matching change.
type SettingsHooks struct {
	Path            string
	ManagedReason   string
	Env             config.Env
	Config          *config.Config
	Follow          func(repo string) bool
	Unfollow        func(repo string) bool
	Followed        func() []string
	CheckRepo       func(ctx context.Context, repo string) error
	Intervals       func() (fast, slow time.Duration)
	SetIntervals    func(fast, slow time.Duration)
	Reconfigure     func(*config.Config) error
	TokenSource     string
	Probe           func(ctx context.Context) (TokenProbe, error)
	StoreDSN        string
	Retention       *Sweeper
	PublishToken    func(token string) (path string, err error)
	IngestTokenPath string
	App             *AppInfo
	Store           settings.Store
	Base            *config.Config
	Versions        map[string]int
	Notify          state.Notifier
}

// AppInfo names the GitHub App of a team server; it holds no key and no secret.
type AppInfo struct {
	AppID          int64
	InstallationID int64
}

// TokenProbe is what GitHub reports about the token in use.
type TokenProbe struct {
	Scopes      []string
	ScopesKnown bool
	Limit       int
	Remaining   int
	Reset       time.Time
}

type fieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type settingsPatch struct {
	General   *generalPatch            `json:"general"`
	Detectors map[string]detectorPatch `json:"detectors"`
}

type generalPatch struct {
	Repos       *reposPatch   `json:"repos"`
	Polling     *pollingPatch `json:"polling"`
	HistoryRuns *float64      `json:"history_runs"`
}

type reposPatch struct {
	Add    []string `json:"add"`
	Remove []string `json:"remove"`
}

type pollingPatch struct {
	FastS *int `json:"fast_s"`
	SlowS *int `json:"slow_s"`
}

type detectorPatch struct {
	Enabled    *bool               `json:"enabled"`
	Thresholds map[string]*float64 `json:"thresholds"`
}

type settingsCtl struct {
	h   SettingsHooks
	now func() time.Time
	db  *settingsDB

	mu  sync.Mutex
	cfg *config.Config

	probeMu  sync.Mutex
	probeAt  time.Time
	probeVal TokenProbe
	probeErr error
}

func newSettingsCtl(h *SettingsHooks, now func() time.Time) *settingsCtl {
	c := &settingsCtl{now: now}
	if h != nil {
		c.h = *h
	}
	c.cfg = c.h.Config
	if c.cfg == nil {
		c.cfg = config.Default()
	}
	if c.h.Store != nil {
		c.db = newSettingsDB(c.h)
	}
	return c
}

func (c *settingsCtl) canFollow() bool {
	return c != nil && c.h.Follow != nil && c.h.Followed != nil
}

func (c *settingsCtl) followed() []string {
	if !c.canFollow() {
		return nil
	}
	return c.h.Followed()
}

func (c *settingsCtl) filePath() string {
	switch {
	case c.h.Path != "":
		return c.h.Path
	case c.cfg.Path != "":
		return c.cfg.Path
	}
	return config.UserPath(c.h.Env)
}

func (c *settingsCtl) readOnlyReason() string {
	if c.db != nil {
		return ""
	}
	if c.h.ManagedReason != "" {
		return c.h.ManagedReason
	}
	path := c.filePath()
	if path == "" {
		return "no configuration file location: pass --config or set HOME"
	}
	if st, err := os.Stat(path); err == nil {
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return "the configuration file " + path + " is read only; change it in the file"
		}
		_ = f.Close()
		if st.IsDir() {
			return path + " is a directory"
		}
	}
	return ""
}

func (c *settingsCtl) probe(ctx context.Context) (TokenProbe, error) {
	if c.h.Probe == nil {
		return TokenProbe{}, errors.New("no token")
	}
	c.probeMu.Lock()
	defer c.probeMu.Unlock()
	if !c.probeAt.IsZero() && c.now().Sub(c.probeAt) < probeTTL {
		return c.probeVal, c.probeErr
	}
	pctx, cancel := context.WithTimeout(ctx, checkRepoLimit)
	defer cancel()
	c.probeVal, c.probeErr = c.h.Probe(pctx)
	c.probeAt = c.now()
	return c.probeVal, c.probeErr
}

func historyInfo() detect.ThresholdInfo {
	for _, d := range detect.Describe() {
		if d.ID == "REG001" {
			for _, t := range d.Thresholds {
				if t.Key == historyKey {
					return t
				}
			}
		}
	}
	return detect.ThresholdInfo{Key: historyKey, Default: 10, Min: 1, Max: 100, Integer: true}
}

func (c *settingsCtl) polling() (fast, slow int) {
	if c.h.Intervals != nil {
		f, s := c.h.Intervals()
		return int(f / time.Second), int(s / time.Second)
	}
	return c.cfg.Polling.FastS, c.cfg.Polling.SlowS
}

func (c *settingsCtl) effective(cfg *config.Config, id, key string, def float64) (float64, bool) {
	if v, ok := cfg.Thresholds[id][key]; ok {
		return v, true
	}
	return def, false
}

func (c *settingsCtl) detectors(cfg *config.Config) []detectorView {
	off := map[string]bool{}
	for _, id := range cfg.Disable {
		off[id] = true
	}
	infos := detect.Describe()
	out := make([]detectorView, 0, len(infos))
	for _, d := range infos {
		dv := detectorView{ID: d.ID, Name: d.Name, Enabled: !off[d.ID], Thresholds: make([]thresholdView, 0, len(d.Thresholds))}
		for _, t := range d.Thresholds {
			v, custom := c.effective(cfg, d.ID, t.Key, t.Default)
			dv.Thresholds = append(dv.Thresholds, thresholdView{ThresholdInfo: t, Value: v, Custom: custom})
		}
		out = append(out, dv)
	}
	return out
}

func cloneThresholds(in map[string]map[string]float64) map[string]map[string]float64 {
	out := make(map[string]map[string]float64, len(in))
	for id, m := range in {
		out[id] = make(map[string]float64, len(m))
		for k, v := range m {
			out[id][k] = v
		}
	}
	return out
}

func validateRepoName(repo string) string {
	switch {
	case !validRepo(repo):
		return "must look like owner/name"
	case isLocalRepo(repo):
		return "local runs are discovered, not followed"
	}
	return ""
}

type applyResult struct {
	before      string
	after       string
	changed     []string
	errs        []fieldError
	status      int
	detail      string
	audited     bool
	auditFailed bool
}

func (r *applyResult) bad(field, msg string) {
	r.errs = append(r.errs, fieldError{Field: field, Message: msg})
}

func (c *settingsCtl) apply(ctx context.Context, p settingsPatch, actor string, audit func(applyResult) error) applyResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	var res applyResult
	if reason := c.readOnlyReason(); reason != "" {
		res.status, res.detail = http.StatusConflict, "settings are managed by the file: "+reason
		return res
	}
	next := *c.cfg
	next.Thresholds = cloneThresholds(c.cfg.Thresholds)
	next.Disable = slices.Clone(c.cfg.Disable)
	followed := c.followed()
	res.before = settingsDigest(c.cfg, followed)
	var follow, unfollow []string
	if g := p.General; g != nil {
		follow, unfollow = c.planRepos(ctx, g.Repos, followed, &res)
		c.planPolling(g.Polling, &next, &res)
		if g.HistoryRuns != nil {
			c.setThreshold(&next, "REG001", historyKey, g.HistoryRuns, "general.history_runs", &res)
		}
	}
	ids := make([]string, 0, len(p.Detectors))
	for id := range p.Detectors {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	known := map[string]bool{}
	for _, d := range detect.Describe() {
		known[d.ID] = true
	}
	for _, id := range ids {
		dp := p.Detectors[id]
		field := "detectors." + id
		if !known[id] {
			res.bad(field, "unknown detector")
			continue
		}
		if dp.Enabled != nil {
			next.Disable = setEnabled(next.Disable, id, *dp.Enabled)
			res.changed = append(res.changed, field+".enabled")
		}
		keys := make([]string, 0, len(dp.Thresholds))
		for k := range dp.Thresholds {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			c.setThreshold(&next, id, k, dp.Thresholds[k], field+".thresholds."+k, &res)
		}
	}
	if len(res.errs) > 0 {
		res.status, res.detail = http.StatusUnprocessableEntity, "some settings are not valid"
		return res
	}
	if len(res.changed) == 0 {
		return res
	}
	repos := mergeFollowed(followed, follow, unfollow)
	if c.canFollow() {
		next.Repos = repos
	}
	if _, err := next.DetectorSet(); err != nil {
		res.status, res.detail = http.StatusUnprocessableEntity, err.Error()
		return res
	}
	if c.db != nil {
		c.commitDB(ctx, &next, &res, repos, actor, audit)
		return res
	}
	patch := config.Patch{Disable: &next.Disable, Thresholds: &next.Thresholds}
	if c.canFollow() {
		patch.Repos = &next.Repos
	}
	if next.Polling != c.cfg.Polling {
		patch.Polling = &next.Polling
	}
	if err := config.Save(c.filePath(), patch, c.h.Env); err != nil {
		res.status = http.StatusConflict
		res.detail = "the configuration file could not be written: " + saveReason(err)
		return res
	}
	c.applyLive(&next, follow, unfollow)
	c.cfg = &next
	res.after = settingsDigest(&next, repos)
	return res
}

func settingsDigest(cfg *config.Config, followed []string) string {
	repos := slices.Clone(followed)
	sort.Strings(repos)
	return digestOf(struct {
		Disable    []string
		Thresholds map[string]map[string]float64
		Polling    config.Polling
		Repos      []string
	}{cfg.Disable, cfg.Thresholds, cfg.Polling, repos})
}

func saveReason(err error) string {
	switch {
	case errors.Is(err, config.ErrFlowRoot):
		return "it is written as one flow mapping; edit it by hand"
	case errors.Is(err, os.ErrPermission):
		return "permission denied"
	}
	return "check the directory and the file mode"
}

func (c *settingsCtl) applyLive(next *config.Config, follow, unfollow []string) {
	for _, r := range follow {
		c.h.Follow(r)
	}
	for _, r := range unfollow {
		c.h.Unfollow(r)
	}
	if c.h.SetIntervals != nil && (next.Polling.FastS > 0 || next.Polling.SlowS > 0) {
		c.h.SetIntervals(time.Duration(next.Polling.FastS)*time.Second, time.Duration(next.Polling.SlowS)*time.Second)
	}
	if c.h.Reconfigure != nil {
		_ = c.h.Reconfigure(next)
	}
}

func setEnabled(disable []string, id string, enabled bool) []string {
	out := slices.DeleteFunc(slices.Clone(disable), func(x string) bool { return x == id })
	if !enabled {
		out = append(out, id)
	}
	return out
}

func mergeFollowed(current, add, remove []string) []string {
	drop := map[string]bool{}
	for _, r := range remove {
		drop[strings.ToLower(r)] = true
	}
	var out []string
	for _, r := range append(slices.Clone(current), add...) {
		if !drop[strings.ToLower(r)] && !slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, r) }) {
			out = append(out, r)
		}
	}
	sort.Strings(out)
	return out
}

func (c *settingsCtl) planRepos(ctx context.Context, rp *reposPatch, followed []string, res *applyResult) (add, remove []string) {
	if rp == nil || (len(rp.Add) == 0 && len(rp.Remove) == 0) {
		return nil, nil
	}
	if !c.canFollow() {
		res.bad("general.repos", "the repository list is managed by the server configuration file")
		return nil, nil
	}
	if len(rp.Add) > maxReposPerPatch || len(rp.Remove) > maxReposPerPatch {
		res.bad("general.repos", fmt.Sprintf("at most %d repositories per change", maxReposPerPatch))
		return nil, nil
	}
	has := func(r string) bool {
		return slices.ContainsFunc(followed, func(x string) bool { return strings.EqualFold(x, r) })
	}
	for i, r := range rp.Add {
		field := fmt.Sprintf("general.repos.add[%d]", i)
		switch {
		case validateRepoName(r) != "":
			res.bad(field, validateRepoName(r))
		case has(r) || slices.ContainsFunc(add, func(x string) bool { return strings.EqualFold(x, r) }):
			res.bad(field, "already followed")
		case c.h.CheckRepo == nil:
			res.bad(field, "GitHub access is not configured: set MITOSHI_TOKEN or run gh auth login")
		default:
			cctx, cancel := context.WithTimeout(ctx, checkRepoLimit)
			err := c.h.CheckRepo(cctx, r)
			cancel()
			if err != nil {
				res.bad(field, "GitHub cannot read this repository with the current token")
				continue
			}
			add = append(add, r)
		}
	}
	for i, r := range rp.Remove {
		if !has(r) {
			res.bad(fmt.Sprintf("general.repos.remove[%d]", i), "not followed")
			continue
		}
		remove = append(remove, r)
	}
	if len(followed)+len(add)-len(remove) > config.MaxFollowed {
		res.bad("general.repos", fmt.Sprintf("at most %d repositories can be followed", config.MaxFollowed))
	}
	if len(add)+len(remove) > 0 {
		res.changed = append(res.changed, "general.repos")
	}
	return add, remove
}

func (c *settingsCtl) planPolling(pp *pollingPatch, next *config.Config, res *applyResult) {
	if pp == nil || (pp.FastS == nil && pp.SlowS == nil) {
		return
	}
	fast, slow := c.polling()
	if pp.FastS != nil {
		fast = *pp.FastS
	}
	if pp.SlowS != nil {
		slow = *pp.SlowS
	}
	ok := true
	for field, v := range map[string]int{"general.polling.fast_s": fast, "general.polling.slow_s": slow} {
		if v < 1 || v > config.MaxPollS {
			res.bad(field, fmt.Sprintf("must be between 1 and %d seconds", config.MaxPollS))
			ok = false
		}
	}
	if ok && fast > slow {
		res.bad("general.polling.fast_s", "must not exceed the slow interval")
		ok = false
	}
	if ok {
		next.Polling.FastS, next.Polling.SlowS = fast, slow
		res.changed = append(res.changed, "general.polling")
	}
}

func (c *settingsCtl) setThreshold(next *config.Config, id, key string, v *float64, field string, res *applyResult) {
	if v == nil {
		if m := next.Thresholds[id]; m != nil {
			delete(m, key)
			if len(m) == 0 {
				delete(next.Thresholds, id)
			}
		}
		res.changed = append(res.changed, field)
		return
	}
	if err := detect.CheckThreshold(id, key, *v); err != nil {
		res.bad(field, err.Error())
		return
	}
	if next.Thresholds[id] == nil {
		next.Thresholds[id] = map[string]float64{}
	}
	next.Thresholds[id][key] = *v
	res.changed = append(res.changed, field)
}

func (c *settingsCtl) view(ctx context.Context, mode string, caches []cacheView) settingsView {
	c.mu.Lock()
	cfg := c.cfg
	reason := c.readOnlyReason()
	path := c.filePath()
	v := settingsView{Mode: mode, Writable: reason == "", ReadOnlyReason: reason, File: path, Source: "file"}
	if c.db != nil {
		v.Source, v.File = "database", ""
		v.Versions, v.Managed = c.dbView()
	}
	v.Detectors = c.detectors(cfg)
	hist := historyInfo()
	hv, _ := c.effective(cfg, "REG001", historyKey, hist.Default)
	fast, slow := c.polling()
	c.mu.Unlock()
	if _, err := os.Stat(path); err == nil && path != "" {
		v.FileExists = true
	}
	v.General = generalView{
		Repos:       append([]string{}, c.followed()...),
		CanFollow:   c.canFollow() && reason == "",
		Polling:     pollingView{FastS: fast, SlowS: slow, MaxS: config.MaxPollS},
		HistoryRuns: numView{Value: hv, Default: hist.Default, Min: hist.Min, Max: hist.Max},
	}
	if len(v.General.Repos) == 0 && !c.canFollow() {
		v.General.Repos = append([]string{}, cfg.Repos...)
	}
	v.Data = dataView{Store: storeOf(c.h.StoreDSN), Caches: caches}
	if c.h.Retention != nil {
		rv := c.h.Retention.view()
		v.Data.Retention = &rv
	}
	v.Tokens = c.tokens(ctx)
	return v
}

func (c *settingsCtl) tokens(ctx context.Context) tokensView {
	gh := githubTokenView{Source: c.h.TokenSource, Configured: c.h.TokenSource != "" && c.h.TokenSource != "none"}
	if gh.Source == "" {
		gh.Source = "none"
	}
	if gh.Configured {
		p, err := c.probe(ctx)
		switch {
		case err != nil:
			gh.Error = "GitHub did not answer the token check"
		default:
			gh.Scopes, gh.ScopesKnown = append([]string{}, p.Scopes...), p.ScopesKnown
			rem, lim := p.Remaining, p.Limit
			gh.RateRemaining, gh.RateLimit = &rem, &lim
			if !p.Reset.IsZero() {
				r := p.Reset.UTC()
				gh.RateResetAt = &r
			}
		}
	}
	if gh.Scopes == nil {
		gh.Scopes = []string{}
	}
	return tokensView{
		GitHub: gh,
		Ingest: ingestView{Configured: c.h.IngestTokenPath != "" || c.h.PublishToken != nil, Path: c.h.IngestTokenPath, CanRotate: c.h.PublishToken != nil},
	}
}

func storeOf(dsn string) storeView {
	switch {
	case dsn == "" || dsn == "memory":
		return storeView{Kind: "memory"}
	case strings.HasPrefix(dsn, "file:"):
		return storeView{Kind: "file", Path: strings.TrimPrefix(dsn, "file:")}
	}
	kind, _, _ := strings.Cut(dsn, ":")
	return storeView{Kind: kind}
}

func tokenSourceOf(getenv func(string) string, hasToken bool) string {
	for _, name := range []string{"MITOSHI_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"} {
		if strings.TrimSpace(getenv(name)) != "" {
			return name
		}
	}
	if hasToken {
		return "gh"
	}
	return "none"
}

func mergeRepos(lists ...[]string) []string {
	var out []string
	for _, l := range lists {
		for _, r := range l {
			if !slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, r) }) {
				out = append(out, r)
			}
		}
	}
	return out
}
