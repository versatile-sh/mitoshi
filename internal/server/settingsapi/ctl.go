package settingsapi

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/orgscope"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"maps"
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/retention"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

const (
	probeTTL       = 30 * time.Second
	checkRepoLimit = 8 * time.Second
	// MaxReposPerPatch caps the repositories added or removed in one settings change.
	MaxReposPerPatch = 20
	historyKey       = "history_runs"
)

// Hooks connects the settings API to the running process; a nil hook disables the matching change. File is what the file said when that differs from Config,
// Accept says why the file may not hold a configuration, Pinned lists the repositories that a flag follows, Found those that nobody named and the token brought, Applied puts polling and the GitHub budget to work, Tried says which reads worked with the token, and StartOnly lists what waits for a start.
type Hooks struct {
	Path            string
	ManagedReason   string
	Env             config.Env
	Config          *config.Config
	Follow          func(repo string) bool
	Unfollow        func(repo string) bool
	Followed        func() []string
	Found           func() []string
	CheckRepo       func(ctx context.Context, repo string) error
	Intervals       func() (fast, slow time.Duration)
	SetIntervals    func(fast, slow time.Duration)
	Reconfigure     func(*config.Config) error
	TokenSource     string
	Probe           func(ctx context.Context) (TokenProbe, error)
	Tried           func() []github.ReadTried
	StoreDSN        string
	Retention       *retention.Sweeper
	PublishToken    func(token string) (path string, err error)
	IngestTokenPath string
	App             *AppInfo
	Store           settings.Store
	Base            *config.Config
	Versions        map[string]int
	Notify          state.Notifier
	OrgScope        *orgscope.Scope
	OrgPinnedBy     string
	OrgPersisted    bool
	OrgOwners       func(r *http.Request, sess *auth.Session) (discover.Owners, error)

	Open    func() (*config.Config, error)
	Accept  func(*config.Config) error
	File    *config.Config
	Pinned  []string
	Flags   []FlagWins
	Applied func(*config.Config)

	StartOnly func() []config.Restart

	Extensions *Extensions
	Alerting   Alerting
}

// FlagWins is a key of the file that a flag of this process overrides, so a change of the file waits for a start without the flag.
type FlagWins struct {
	Key  string `json:"key"`
	Flag string `json:"flag"`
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
	NoLimit     bool
}

type settingsPatch struct {
	General   *generalPatch               `json:"general"`
	Detectors map[string]detectorPatch    `json:"detectors"`
	Rules     map[string]*detect.RuleSpec `json:"rules"`
	Sinks     map[string]*sinkPatch       `json:"sinks"`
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

// Ctl is the live settings controller: it reads, validates and applies configuration changes.
type Ctl struct {
	h   Hooks
	now func() time.Time
	db  *settingsDB

	force atomic.Pointer[config.Config]

	mu     sync.Mutex
	cfg    *config.Config
	file   *config.Config
	boot   *config.Config
	loaded fileState

	probeMu  sync.Mutex
	probeAt  time.Time
	probeVal TokenProbe
	probeErr error
}

// NewCtl builds the controller from the process hooks; nil hooks give a read-only one.
func NewCtl(h *Hooks, now func() time.Time) *Ctl {
	c := &Ctl{now: now}
	if h != nil {
		c.h = *h
	}
	c.cfg = c.h.Config
	if c.cfg == nil {
		c.cfg = config.Default()
	}
	c.put(c.cfg)
	c.file = cmp.Or(c.h.File, c.cfg)
	if c.h.Store != nil {
		c.db = newSettingsDB(c.h)
		c.file = c.db.base
	}
	c.boot, c.loaded = c.file, fileState{LoadedAt: now()}
	return c
}

func (c *Ctl) put(cfg *config.Config) {
	c.cfg = cfg
	c.force.Store(cfg)
}

// Config returns the configuration in force; nobody may change it.
func (c *Ctl) Config() *config.Config { return c.force.Load() }

// CanFollow reports whether the process can follow and unfollow repositories.
func (c *Ctl) CanFollow() bool {
	return c != nil && c.h.Follow != nil && c.h.Followed != nil
}

// Followed lists the repositories currently followed, or nil when the process cannot follow.
func (c *Ctl) Followed() []string {
	if !c.CanFollow() {
		return nil
	}
	return c.h.Followed()
}

func (c *Ctl) filePath() string {
	switch {
	case c.h.Path != "":
		return c.h.Path
	case c.cfg.Path != "":
		return c.cfg.Path
	}
	return config.UserPath(c.h.Env)
}

func (c *Ctl) readOnlyReason() string {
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

func (c *Ctl) probe(ctx context.Context) (TokenProbe, error) {
	if c.h.Probe == nil {
		return TokenProbe{}, errors.New("no token")
	}
	if !c.probeMu.TryLock() {
		if ahead.Miss(ctx) {
			return TokenProbe{}, ahead.ErrNotHeld
		}
		c.probeMu.Lock()
	}
	defer c.probeMu.Unlock()
	if !c.probeAt.IsZero() && c.now().Sub(c.probeAt) < probeTTL {
		return c.probeVal, c.probeErr
	}
	if ahead.Is(ctx) {
		return c.h.Probe(ctx)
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

func (c *Ctl) polling() (fast, slow int) {
	if c.h.Intervals != nil {
		f, s := c.h.Intervals()
		return int(f / time.Second), int(s / time.Second)
	}
	return c.cfg.Polling.FastS, c.cfg.Polling.SlowS
}

func (c *Ctl) effective(cfg *config.Config, id, key string, def float64) (float64, bool) {
	if v, ok := cfg.Thresholds[id][key]; ok {
		return v, true
	}
	return def, false
}

func (c *Ctl) detectors(cfg *config.Config) []detectorView {
	off := map[string]bool{}
	for _, id := range cfg.Disable {
		off[id] = true
	}
	infos := detect.Describe()
	out := make([]detectorView, 0, len(infos))
	for _, d := range infos {
		dv := detectorView{ID: d.ID, Name: d.Name, Category: d.Category, Summary: d.Summary, Samples: d.Samples, Describes: d.Describes, Fixed: d.Fixed, Enabled: !off[d.ID], Thresholds: make([]thresholdView, 0, len(d.Thresholds))}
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

func repoToFollow(word string) (repo, wrong string) {
	repo, ok := httpx.RepoNamed(word)
	switch {
	case !ok:
		return "", "write owner/name, or the address of the repository"
	case sources.IsLocalRepo(repo):
		return "", "local runs are discovered, not followed"
	}
	return repo, ""
}

type applyResult struct {
	before      string
	after       string
	changed     []string
	errs        []httpx.FieldError
	status      int
	detail      string
	audited     bool
	auditFailed bool
}

func (r *applyResult) bad(field, msg string) {
	r.errs = append(r.errs, httpx.FieldError{Field: field, Message: msg})
}

func (c *Ctl) apply(ctx context.Context, p settingsPatch, actor string, audit func(applyResult) error) applyResult {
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
	if c.db == nil && next.Path == "" {
		next.Path = c.filePath()
	}
	followed := c.Followed()
	res.before = settingsDigest(c.cfg, followed)
	var follow, unfollow []string
	if g := p.General; g != nil {
		follow, unfollow = c.planRepos(ctx, g.Repos, followed, &res)
		c.planPolling(g.Polling, &next, &res)
		if g.HistoryRuns != nil {
			c.setThreshold(&next, "REG001", historyKey, g.HistoryRuns, "general.history_runs", &res)
		}
	}
	files := c.planSinks(&next, p.Sinks, &res)
	defer func() { files.settle(res.status == 0) }()
	c.planRules(&next, p.Rules, &res)
	known := c.known(&next)
	for _, id := range slices.Sorted(maps.Keys(p.Detectors)) {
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
	if len(follow)+len(unfollow) > 0 {
		next.Repos = repos
	}
	if _, err := next.DetectorSet(); err != nil {
		res.status, res.detail = http.StatusUnprocessableEntity, err.Error()
		return res
	}
	if !c.usable(&next, &res) {
		return res
	}
	if c.db != nil {
		if c.commitDB(ctx, &next, &res, repos, actor, audit); res.status != 0 {
			c.reconfigure(c.cfg)
		}
		return res
	}
	if err := config.Save(c.filePath(), c.patch(&next), c.h.Env); err != nil {
		c.reconfigure(c.cfg)
		res.status = http.StatusConflict
		res.detail = "the configuration file could not be written: " + saveReason(err)
		return res
	}
	eff := c.savedAs(&next)
	if len(next.Changed(eff)) > 0 {
		c.reconfigure(eff)
	}
	c.applyLive(eff, follow, unfollow)
	c.put(eff)
	res.after = settingsDigest(eff, repos)
	return res
}

func (c *Ctl) known(next *config.Config) map[string]bool {
	known := map[string]bool{}
	for _, d := range detect.Describe() {
		known[d.ID] = true
	}
	for _, r := range next.Rules {
		known[r.ID] = true
	}
	for _, d := range next.Detectors {
		known[d.ID] = true
	}
	if x := c.h.Extensions; x != nil {
		for _, d := range x.Current().Extra.Detectors {
			known[d.ID()] = true
		}
	}
	return known
}

func (c *Ctl) usable(next *config.Config, res *applyResult) bool {
	var err error
	if c.db == nil && c.h.Accept != nil {
		err = c.h.Accept(next)
	}
	if err == nil && c.h.Reconfigure != nil {
		err = c.h.Reconfigure(next)
	}
	if err != nil {
		res.status, res.detail = http.StatusUnprocessableEntity, fileErrors(err)[0].Message
	}
	return err == nil
}

func (c *Ctl) reconfigure(cfg *config.Config) {
	if c.h.Reconfigure == nil {
		return
	}
	if err := c.h.Reconfigure(cfg); err != nil {
		c.loaded.Errors, c.loaded.FailedAt = fileErrors(err), c.now()
	}
}

func (c *Ctl) patch(next *config.Config) config.Patch {
	var p config.Patch
	for _, key := range c.cfg.Changed(next) {
		switch key {
		case "repos":
			p.Repos = &next.Repos
		case "disable":
			p.Disable = &next.Disable
		case "thresholds":
			p.Thresholds = &next.Thresholds
		case "polling":
			polling := next.Polling
			polling.Sync = c.file.Polling.Sync
			p.Polling = &polling
		case "rules":
			p.Rules = &next.Rules
		case "sinks":
			p.Sinks = &next.Sinks
		}
	}
	return p
}

func settingsDigest(cfg *config.Config, followed []string) string {
	repos := slices.Clone(followed)
	sort.Strings(repos)
	return httpx.DigestOf(struct {
		Disable    []string
		Thresholds map[string]map[string]float64
		Polling    config.Polling
		Repos      []string
		Rules      []detect.RuleSpec
		Sinks      []notify.Spec
	}{cfg.Disable, cfg.Thresholds, cfg.Polling, repos, cfg.Rules, cfg.Sinks})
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

func (c *Ctl) applyLive(next *config.Config, follow, unfollow []string) {
	for _, r := range follow {
		c.h.Follow(r)
	}
	for _, r := range unfollow {
		c.h.Unfollow(r)
	}
	switch {
	case c.h.SetIntervals != nil && (next.Polling.FastS > 0 || next.Polling.SlowS > 0):
		c.h.SetIntervals(time.Duration(next.Polling.FastS)*time.Second, time.Duration(next.Polling.SlowS)*time.Second)
	case c.db != nil && c.h.Applied != nil:
		c.h.Applied(next)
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

func (c *Ctl) planRepos(ctx context.Context, rp *reposPatch, followed []string, res *applyResult) (add, remove []string) {
	if rp == nil || (len(rp.Add) == 0 && len(rp.Remove) == 0) {
		return nil, nil
	}
	if !c.CanFollow() {
		res.bad("general.repos", "the repository list is managed by the server configuration file")
		return nil, nil
	}
	if len(rp.Add) > MaxReposPerPatch || len(rp.Remove) > MaxReposPerPatch {
		res.bad("general.repos", fmt.Sprintf("at most %d repositories per change", MaxReposPerPatch))
		return nil, nil
	}
	has := func(r string) bool {
		return slices.ContainsFunc(followed, func(x string) bool { return strings.EqualFold(x, r) })
	}
	for i, word := range rp.Add {
		field := fmt.Sprintf("general.repos.add[%d]", i)
		r, wrong := repoToFollow(word)
		switch {
		case wrong != "":
			res.bad(field, wrong)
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

func (c *Ctl) planPolling(pp *pollingPatch, next *config.Config, res *applyResult) {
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

func (c *Ctl) setThreshold(next *config.Config, id, key string, v *float64, field string, res *applyResult) {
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

func (c *Ctl) view(ctx context.Context, mode string, caches []cacheView) settingsView {
	c.mu.Lock()
	cfg := c.cfg
	reason := c.readOnlyReason()
	path := c.filePath()
	v := settingsView{Mode: mode, Writable: reason == "", ReadOnlyReason: reason, File: path, Source: "file", Config: c.fileView()}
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
		Repos:       append([]string{}, c.Followed()...),
		CanFollow:   c.CanFollow() && reason == "",
		Polling:     pollingView{FastS: fast, SlowS: slow, MaxS: config.MaxPollS},
		HistoryRuns: numView{Value: hv, Default: hist.Default, Min: hist.Min, Max: hist.Max},
	}
	if len(v.General.Repos) == 0 && !c.CanFollow() {
		v.General.Repos = append([]string{}, cfg.Repos...)
	}
	if c.h.Found != nil {
		v.General.Found = c.h.Found()
	}
	v.Data = dataView{Store: storeOf(c.h.StoreDSN), Caches: caches}
	if c.h.Retention != nil {
		rv := c.h.Retention.View()
		v.Data.Retention = &rv
	}
	v.Tokens = c.tokens(ctx)
	return v
}

func (c *Ctl) tokens(ctx context.Context) tokensView {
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
			if !p.ScopesKnown && c.h.Tried != nil {
				gh.Reads = c.h.Tried()
			}
			gh.NoLimit = p.NoLimit
			if p.Limit > 0 {
				gh.RateRemaining, gh.RateLimit = &p.Remaining, &p.Limit
			}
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

// MergeRepos unions repository lists, dropping case-insensitive duplicates.
func MergeRepos(lists ...[]string) []string {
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

// App returns the GitHub App identity of a team server, or nil.
func (c *Ctl) App() *AppInfo { return c.h.App }
