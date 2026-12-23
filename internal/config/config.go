// Package config loads mitoshi.yaml or .json: thresholds, disabled detectors, user rules, external detectors, sinks and the dashboard layout.
// Decoding is strict: an unknown key or a wrong type is an error that names the file and the line.
package config

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/delivery"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

// FileNames are the names Find looks for in a repository root, in order.
var FileNames = []string{"mitoshi.yaml", "mitoshi.yml", "mitoshi.json"}

// Features switches parts of the dashboard on or off; every feature is on unless the file turns it off.
type Features struct {
	PRs       bool `json:"prs"`
	Logs      bool `json:"logs"`
	Diagnosis bool `json:"diagnosis"`
	Graph     bool `json:"graph"`
	Cards     bool `json:"cards"`
}

// Panel is one tile of the dashboard layout.
type Panel struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Repo string `json:"repo,omitempty"`
	Span int    `json:"span"`
}

// Dashboard is the panel layout the UI renders on the overview.
type Dashboard struct {
	Panels []Panel `json:"panels"`
}

// PanelTypes are the panel types the UI knows.
var PanelTypes = []string{"runs", "trend", "repos", "prs", "findings", "stat"}

// Polling holds the poll intervals in seconds; zero means the command-line or built-in default.
// ReconcileS is the slow safety poll of a repository fed by webhooks; IdleMaxS is where the idle poll backoff stops.
// HookWindowS is how long a repository counts as webhook-fed after its last verified delivery.
// Sync is how a local serve reads GitHub: SyncOnDemand (the default) only when asked, SyncBackground on a timer.
type Polling struct {
	FastS      int `json:"fast_s"`
	SlowS      int `json:"slow_s"`
	ReconcileS int `json:"reconcile_s"`
	IdleMaxS   int `json:"idle_max_s"`

	HookWindowS int `json:"hook_window_s"`

	Sync string `json:"sync,omitempty"`
}

// SyncMode returns how a local serve reads GitHub: SyncBackground only when the file or flag asks, else SyncOnDemand.
func (p Polling) SyncMode() string {
	if p.Sync == SyncBackground {
		return SyncBackground
	}
	return SyncOnDemand
}

const (
	SyncOnDemand   = "on-demand"
	SyncBackground = "background"
)

// GitHub holds the GitHub settings of the file: BudgetPercent is the share of the token's hourly request limit Mitoshi may spend, zero meaning the default of 20.
type GitHub struct {
	BudgetPercent int
	Actions       GitHubActions
}

// GitHubActions switches the actions that write to GitHub: Write the runs, dispatch and merge, Approve the pull request approval on top of it; both are off unless the file says true.
type GitHubActions struct {
	Write   bool
	Approve bool
}

func (d *decoder) github(p pair, c *Config) {
	f := d.fields(p.val, "github", "budget_percent", "actions")
	if fp, ok := f["budget_percent"]; ok {
		d.budgetPercent(fp, c)
	}
	if ap, ok := f["actions"]; ok {
		af := d.fields(ap.val, "github.actions", "write", "approve")
		if wp, ok := af["write"]; ok {
			if v, ok := d.boolean(wp, "github.actions.write"); ok {
				c.GitHub.Actions.Write = v
			}
		}
		if wp, ok := af["approve"]; ok {
			if v, ok := d.boolean(wp, "github.actions.approve"); ok {
				c.GitHub.Actions.Approve = v
			}
		}
	}
}

func (d *decoder) budgetPercent(fp pair, c *Config) {
	v, ok := d.integer(fp, "github.budget_percent")
	if !ok {
		return
	}
	if v < 1 || v > 100 {
		d.fail(fp.line, "github.budget_percent must be between 1 and 100")
		return
	}
	c.GitHub.BudgetPercent = v
}

// MaxPollS is the longest poll interval, in seconds, a file may set.
const MaxPollS = 3600

// MaxFollowed is the most repositories a file may list under repos.
const MaxFollowed = 200

// MaxArtifactGlobs is the most patterns a file may list under tests.artifact_globs.
const MaxArtifactGlobs = 16

// DefaultArtifactGlobs are the artifact name patterns read as test reports when a file sets none.
var DefaultArtifactGlobs = []string{"*junit*", "*test-results*", "*playwright*", "*blob-report*", "*cypress*"}

// The values of tests.media.
const (
	MediaOff      = "off"
	MediaOnDemand = "on_demand"
)

// Tests configures per-test reports read from run artifacts.
type Tests struct {
	ArtifactGlobs []string
	Media         string
	Limits        TestLimits
}

// TestMedia reports whether the media of browser tests may be opened; it is on unless the file turns it off.
func (c *Config) TestMedia() bool { return c == nil || c.Tests.Media != MediaOff }

// TestArtifactGlobs returns the artifact name patterns to read as test reports, with the ones With added; a nil receiver gives the defaults.
func (c *Config) TestArtifactGlobs() []string {
	if c == nil {
		return DefaultArtifactGlobs
	}
	globs := c.Tests.ArtifactGlobs
	if len(globs) == 0 {
		globs = DefaultArtifactGlobs
	}
	return append(slices.Clip(globs), c.added.Artifacts...)
}

// External declares one external detector program.
type External struct {
	Exec string
	Args []string
	ID   string
}

// Config is a validated configuration; the zero value is not usable, call Default. Digest is the one of the file that Load read.
type Config struct {
	Path       string
	Digest     string
	Repos      []string
	Polling    Polling
	GitHub     GitHub
	Thresholds map[string]map[string]float64
	Disable    []string
	Detectors  []External
	Rules      []detect.RuleSpec
	Sinks      []notify.Spec
	Exports    export.Spec
	Dashboard  Dashboard
	Features   Features
	CostPrices map[string]float64
	Tests      Tests
	Jira       []Jira
	Badges     []Badge
	Extensions Extensions

	MonthlyBudget *cost.Budget
	Deliveries    map[string]delivery.Definition

	extra []model.Detector
	added Extra
	lines map[string]int

	storedSinks bool
}

// Extra is what the extensions add to a configuration; Digest names the detectors and the prices among it.
type Extra struct {
	Digest    string
	Detectors []model.Detector
	Sinks     []notify.Spec
	Prices    map[string]float64
	Artifacts []string
}

// With returns a copy of c that also has what x adds, in place of what an earlier With added; a price of the file wins over one of x.
func (c *Config) With(x Extra) *Config {
	out := *c
	out.added = x
	return &out
}

// SinkSpecs lists the sinks of the file, with every file they name resolved beside the configuration, and then the ones With added.
func (c *Config) SinkSpecs() []notify.Spec {
	out := make([]notify.Spec, 0, len(c.Sinks)+len(c.added.Sinks))
	for _, s := range c.Sinks {
		out = append(out, s.In(c.Dir()))
	}
	return append(out, c.added.Sinks...)
}

// Prices returns the runner prices of the file over the ones With added.
func (c *Config) Prices() map[string]float64 {
	if len(c.added.Prices) == 0 {
		return c.CostPrices
	}
	out := make(map[string]float64, len(c.added.Prices)+len(c.CostPrices))
	for _, prices := range []map[string]float64{c.added.Prices, c.CostPrices} {
		for label, price := range prices {
			out[strings.ToLower(label)] = price
		}
	}
	return out
}

// Dir is the folder that the relative paths of the file start from; it is empty when no file was read.
func (c *Config) Dir() string {
	if c.Path == "" {
		return ""
	}
	return filepath.Dir(c.Path)
}

// At wraps err with the file and the line of key, such as sinks.0 or exports; a key the file does not have gives only the file.
func (c *Config) At(key string, err error) error {
	if c.Path == "" {
		return err
	}
	return Errors{{File: c.Path, Line: c.lines[key], Msg: err.Error()}}
}

// Default returns the configuration used when no file exists: no overrides, every feature on.
func Default() *Config {
	return &Config{Features: Features{PRs: true, Logs: true, Diagnosis: true, Graph: true, Cards: true}, Dashboard: Dashboard{Panels: []Panel{}}}
}

// Error is one problem of a configuration file.
type Error struct {
	File string
	Line int
	Msg  string
}

// Error formats the problem as file:line: message.
func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Msg)
	}
	return e.File + ": " + e.Msg
}

// Errors is every problem found in one file, in line order.
type Errors []*Error

// Error joins the problems, one per line.
func (es Errors) Error() string {
	parts := make([]string, len(es))
	for i, e := range es {
		parts[i] = e.Error()
	}
	return strings.Join(parts, "\n")
}

// Find returns the configuration file in dir, if there is one.
func Find(dir string) (string, bool) {
	for _, n := range FileNames {
		p := filepath.Join(dir, n)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p, true
		}
	}
	return "", false
}

// Env reads one environment variable; the configuration never reads the process environment itself.
type Env func(string) string

// Open loads path when given, else the file Find returns for dir, else the user file UserPath names, else Default.
// An explicit path that does not exist is an error.
func Open(path, dir string, env Env) (*Config, error) {
	if path != "" {
		return Load(path, env)
	}
	p, ok := Find(dir)
	fromRepo := ok
	if !ok {
		p = UserPath(env)
		if st, err := os.Stat(p); p == "" || err != nil || !st.Mode().IsRegular() {
			return Default(), nil
		}
	}
	c, err := Load(p, env)
	if err != nil {
		return nil, err
	}
	if err := c.found(fromRepo); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Config) found(fromRepo bool) error {
	switch {
	case len(c.Detectors) > 0:
		return fmt.Errorf("config: %s declares external detectors; pass it with --config to allow running programs from it", c.Path)
	case fromRepo && !c.Extensions.zero():
		return fmt.Errorf("config: %s has an extensions section; pass it with --config to let it say which extensions run", c.Path)
	case fromRepo && c.letsDataOut():
		return fmt.Errorf("config: %s declares badges, exports, incident sinks or issue trackers; pass it with --config to let data out because of it", c.Path)
	}
	return nil
}

// Load reads and validates the file at path; .json and .yaml/.yml share one strict decoder.
func Load(path string, env Env) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	c, err := Parse(path, b, env)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	c.Digest = "sha256:" + hex.EncodeToString(sum[:])
	return c, nil
}

type decoder struct {
	file string
	dir  string
	env  Env
	errs Errors
}

func (d *decoder) fail(line int, format string, a ...any) {
	d.errs = append(d.errs, &Error{File: d.file, Line: line, Msg: fmt.Sprintf(format, a...)})
}

// Parse validates src, read from the file called name, and returns the configuration or every Error found.
func Parse(name string, src []byte, env Env) (*Config, error) {
	d := &decoder{file: name, dir: filepath.Dir(name), env: env}
	root, err := parseDocument(src)
	if err != nil {
		d.syntax(err)
		return nil, d.errs
	}
	c := Default()
	c.Path = name
	d.top(root, c)
	if len(d.errs) > 0 {
		d.sorted()
		return nil, d.errs
	}
	return c, nil
}

func (d *decoder) syntax(err error) {
	var se *syntaxError
	if errors.As(err, &se) {
		d.fail(se.line, "%s", se.msg)
		return
	}
	d.fail(0, "%v", err)
}

func (d *decoder) sorted() {
	sort.SliceStable(d.errs, func(i, j int) bool { return d.errs[i].Line < d.errs[j].Line })
}

func (d *decoder) fields(n *node, ctx string, allowed ...string) map[string]pair {
	out := map[string]pair{}
	if n.isNull() {
		return out
	}
	if n.kind != kindMap {
		d.fail(n.line, "%s must be a mapping", ctx)
		return out
	}
	for _, p := range n.pairs {
		ok := false
		for _, a := range allowed {
			ok = ok || a == p.key
		}
		if !ok {
			hint := ""
			if p.key == "url" {
				hint = "; the URL is a secret: put it in an environment variable and name it with url_env"
			}
			d.fail(p.line, "unknown key %q in %s (allowed: %s)%s", p.key, ctx, strings.Join(allowed, ", "), hint)
			continue
		}
		out[p.key] = p
	}
	return out
}

func (d *decoder) text(p pair, ctx string) (string, bool) {
	if p.val.kind != kindScalar || p.val.isNull() {
		d.fail(p.line, "%s must be text", ctx)
		return "", false
	}
	return p.val.str, true
}

func (d *decoder) number(p pair, ctx string) (float64, bool) {
	n := p.val
	if n.kind != kindScalar || n.quoted {
		d.fail(p.line, "%s must be a number", ctx)
		return 0, false
	}
	v, err := parseNumber(n.str)
	if err != nil {
		d.fail(p.line, "%s must be a number, got %q", ctx, n.str)
		return 0, false
	}
	return v, true
}

func (d *decoder) integer(p pair, ctx string) (int, bool) {
	v, ok := d.number(p, ctx)
	if !ok {
		return 0, false
	}
	if v != float64(int(v)) {
		d.fail(p.line, "%s must be a whole number", ctx)
		return 0, false
	}
	return int(v), true
}

func (d *decoder) boolean(p pair, ctx string) (bool, bool) {
	n := p.val
	if n.kind == kindScalar && !n.quoted && (n.str == "true" || n.str == "false") {
		return n.str == "true", true
	}
	d.fail(p.line, "%s must be true or false", ctx)
	return false, false
}

func (d *decoder) list(p pair, ctx string) ([]*node, bool) {
	if p.val.isNull() {
		return nil, true
	}
	if p.val.kind != kindSeq {
		d.fail(p.line, "%s must be a list", ctx)
		return nil, false
	}
	return p.val.items, true
}

func (d *decoder) texts(p pair, ctx string) []string {
	items, ok := d.list(p, ctx)
	if !ok {
		return nil
	}
	var out []string
	for _, it := range items {
		if it.kind != kindScalar || it.isNull() {
			d.fail(it.line, "%s must hold text values", ctx)
			continue
		}
		out = append(out, it.str)
	}
	return out
}

func (d *decoder) top(root *node, c *Config) {
	f := d.fields(root, "the file", topKeys...)
	c.lines = map[string]int{}
	for key, p := range f {
		c.lines[key] = p.line
	}
	if p, ok := f["extensions"]; ok {
		d.extensions(p, c)
	}
	if p, ok := f["cost"]; ok {
		d.cost(p, c)
	}
	if p, ok := f["delivery"]; ok {
		d.delivery(p, c)
	}
	if p, ok := f["repos"]; ok {
		d.repos(p, c)
	}
	if p, ok := f["polling"]; ok {
		d.polling(p, c)
	}
	if p, ok := f["github"]; ok {
		d.github(p, c)
	}
	if p, ok := f["thresholds"]; ok {
		d.thresholds(p, c)
	}
	if p, ok := f["rules"]; ok {
		d.rules(p, c)
	}
	if p, ok := f["detectors"]; ok {
		d.detectors(p, c)
	}
	if p, ok := f["disable"]; ok {
		d.disable(p, c)
	}
	if p, ok := f["sinks"]; ok {
		d.sinks(p, c)
	}
	if p, ok := f["exports"]; ok {
		d.exports(p, c)
	}
	if p, ok := f["dashboard"]; ok {
		d.dashboard(p, c)
	}
	if p, ok := f["features"]; ok {
		d.features(p, c)
	}
	if p, ok := f["tests"]; ok {
		d.tests(p, c)
	}
	if p, ok := f["issues"]; ok {
		d.issues(p, c)
	}
	if p, ok := f["badges"]; ok {
		d.badges(p, c)
	}
}

func (d *decoder) tests(p pair, c *Config) {
	f := d.fields(p.val, "tests", "artifact_globs", "media", "limits")
	if lp, ok := f["limits"]; ok {
		d.testLimits(lp, c)
	}
	if mp, ok := f["media"]; ok {
		if c.Tests.Media, ok = d.text(mp, "tests.media"); ok && c.Tests.Media != MediaOff && c.Tests.Media != MediaOnDemand {
			d.fail(mp.line, "tests.media must be %s or %s", MediaOff, MediaOnDemand)
			return
		}
	}
	gp, ok := f["artifact_globs"]
	if !ok {
		return
	}
	globs := d.texts(gp, "tests.artifact_globs")
	if len(globs) > MaxArtifactGlobs {
		d.fail(gp.line, "tests.artifact_globs lists at most %d patterns", MaxArtifactGlobs)
		return
	}
	for _, g := range globs {
		if g == "" || len(g) > 128 {
			d.fail(gp.line, "tests.artifact_globs patterns must hold 1 to 128 characters")
			return
		}
		if _, err := path.Match(g, ""); err != nil {
			d.fail(gp.line, "tests.artifact_globs: %q is not a valid pattern", g)
			return
		}
	}
	c.Tests.ArtifactGlobs = globs
}

func (d *decoder) cost(p pair, c *Config) {
	f := d.fields(p.val, "cost", "prices", "budget")
	if bp, ok := f["budget"]; ok {
		d.budget(bp, c)
	}
	pp, ok := f["prices"]
	if !ok {
		return
	}
	c.CostPrices = d.priceTable(pp, "cost.prices")
}

func (d *decoder) priceTable(p pair, ctx string) map[string]float64 {
	out := map[string]float64{}
	for _, kp := range d.fields(p.val, ctx, keysOf(p.val)...) {
		name := ctx + "." + kp.key
		v, ok := d.number(kp, name)
		if !ok {
			continue
		}
		if v < 0 {
			d.fail(kp.line, "%s must be >= 0", name)
			continue
		}
		out[kp.key] = v
	}
	return out
}

func (d *decoder) thresholds(p pair, c *Config) {
	c.Thresholds = map[string]map[string]float64{}
	for _, dp := range d.fields(p.val, "thresholds", keysOf(p.val)...) {
		inner := d.fields(dp.val, "thresholds."+dp.key, keysOf(dp.val)...)
		c.Thresholds[dp.key] = map[string]float64{}
		for _, kp := range inner {
			ctx := "thresholds." + dp.key + "." + kp.key
			v, ok := d.number(kp, ctx)
			if !ok {
				continue
			}
			if err := detect.CheckThreshold(dp.key, kp.key, v); err != nil {
				d.fail(kp.line, "%s: %v", ctx, err)
				continue
			}
			c.Thresholds[dp.key][kp.key] = v
		}
	}
}

func (d *decoder) repos(p pair, c *Config) {
	items, ok := d.list(p, "repos")
	if !ok {
		return
	}
	if len(items) > MaxFollowed {
		d.fail(p.line, "repos holds %d entries, the limit is %d", len(items), MaxFollowed)
		return
	}
	seen := map[string]bool{}
	for _, it := range items {
		if it.kind != kindScalar || it.isNull() {
			d.fail(it.line, "repos must hold owner/name values")
			continue
		}
		key := strings.ToLower(it.str)
		switch {
		case !repoName.MatchString(it.str):
			d.fail(it.line, "repos: %q must look like owner/name", it.str)
		case seen[key]:
			d.fail(it.line, "repos: %q is listed twice", it.str)
		default:
			seen[key] = true
			c.Repos = append(c.Repos, it.str)
		}
	}
}

func (d *decoder) polling(p pair, c *Config) {
	f := d.fields(p.val, "polling", "fast_s", "slow_s", "reconcile_s", "idle_max_s", "hook_window_s", "sync")
	if fp, ok := f["sync"]; ok {
		if v, ok := d.text(fp, "polling.sync"); ok {
			if v != SyncOnDemand && v != SyncBackground {
				d.fail(fp.line, "polling.sync must be %s or %s", SyncOnDemand, SyncBackground)
			} else {
				c.Polling.Sync = v
			}
		}
	}
	for key, dst := range map[string]*int{"fast_s": &c.Polling.FastS, "slow_s": &c.Polling.SlowS, "reconcile_s": &c.Polling.ReconcileS, "idle_max_s": &c.Polling.IdleMaxS, "hook_window_s": &c.Polling.HookWindowS} {
		fp, ok := f[key]
		if !ok {
			continue
		}
		v, ok := d.integer(fp, "polling."+key)
		if !ok {
			continue
		}
		if v < 1 || v > MaxPollS {
			d.fail(fp.line, "polling.%s must be between 1 and %d", key, MaxPollS)
			continue
		}
		*dst = v
	}
	if c.Polling.FastS > 0 && c.Polling.SlowS > 0 && c.Polling.FastS > c.Polling.SlowS {
		d.fail(p.line, "polling.fast_s must not exceed polling.slow_s")
	}
	for key, v := range map[string]int{"reconcile_s": c.Polling.ReconcileS, "idle_max_s": c.Polling.IdleMaxS} {
		if v > 0 && c.Polling.FastS > 0 && v < c.Polling.FastS {
			d.fail(p.line, "polling.%s must not be below polling.fast_s", key)
		}
	}
}

func parseNumber(s string) (float64, error) {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, errors.New("not a finite number")
	}
	return v, nil
}

func keysOf(n *node) []string {
	var ks []string
	if n.kind == kindMap {
		for _, p := range n.pairs {
			ks = append(ks, p.key)
		}
	}
	return ks
}

func (d *decoder) disable(p pair, c *Config) {
	known := map[string]bool{}
	for _, det := range detect.Catalog() {
		known[det.ID()] = true
	}
	for _, det := range c.extra {
		known[det.ID()] = true
	}
	items, ok := d.list(p, "disable")
	if !ok {
		return
	}
	for _, it := range items {
		if it.kind != kindScalar || it.isNull() {
			d.fail(it.line, "disable must hold detector ids")
			continue
		}
		if !known[it.str] && !detect.OfExtension(it.str) {
			d.fail(it.line, "cannot disable unknown detector %q", it.str)
			continue
		}
		c.Disable = append(c.Disable, it.str)
	}
}

var ruleWhen = []string{"step_name", "job_name", "conclusion", "duration_s", "pct_of_job", "cpu_p95", "mem_peak_pct", "queue_s"}

func (d *decoder) takenIDs(c *Config) map[string]bool {
	taken := map[string]bool{}
	for _, det := range detect.Catalog() {
		taken[det.ID()] = true
	}
	for _, r := range c.Rules {
		taken[r.ID] = true
	}
	for _, e := range c.Detectors {
		taken[e.ID] = true
	}
	return taken
}

func (d *decoder) rules(p pair, c *Config) {
	items, ok := d.list(p, "rules")
	if !ok {
		return
	}
	taken := d.takenIDs(c)
	for _, it := range items {
		spec := d.ruleSpec(it)
		if it.kind != kindMap {
			continue
		}
		if taken[spec.ID] {
			d.fail(it.line, "rule id %q is already used by a detector or another rule", spec.ID)
			continue
		}
		det, err := detect.CompileRule(spec)
		if err != nil {
			d.fail(it.line, "rule %s: %v", spec.ID, err)
			continue
		}
		taken[spec.ID] = true
		c.Rules = append(c.Rules, spec)
		c.extra = append(c.extra, det)
	}
}

func (d *decoder) ruleSpec(it *node) detect.RuleSpec {
	f := d.fields(it, "a rule", "id", "title", "when", "severity", "action")
	spec := detect.RuleSpec{Numeric: map[string]string{}}
	for key, dst := range map[string]*string{"id": &spec.ID, "title": &spec.Title, "severity": &spec.Severity, "action": &spec.Action} {
		if fp, ok := f[key]; ok {
			if v, ok := d.text(fp, "rule "+key); ok {
				*dst = v
			}
		}
	}
	if wp, ok := f["when"]; ok {
		d.when(wp, &spec)
	} else if it.kind == kindMap {
		d.fail(it.line, "a rule needs a when mapping")
	}
	return spec
}

func (d *decoder) when(p pair, spec *detect.RuleSpec) {
	f := d.fields(p.val, "when", ruleWhen...)
	for _, key := range []string{"step_name", "job_name"} {
		if fp, ok := f[key]; ok {
			if v, ok := d.text(fp, "when."+key); ok {
				if key == "step_name" {
					spec.StepName = v
				} else {
					spec.JobName = v
				}
			}
		}
	}
	if fp, ok := f["conclusion"]; ok {
		if fp.val.kind == kindSeq {
			spec.Conclusion = d.texts(fp, "when.conclusion")
		} else if v, ok := d.text(fp, "when.conclusion"); ok {
			spec.Conclusion = []string{v}
		}
	}
	for _, field := range detect.RuleFields {
		fp, ok := f[field]
		if !ok {
			continue
		}
		if fp.val.kind == kindScalar && !fp.val.quoted && !fp.val.isNull() {
			if _, err := detect.ParseCond(fp.val.str); err != nil {
				d.fail(fp.line, "when.%s: write a comparison as text such as \">120\" (%v)", field, err)
				continue
			}
		}
		if v, ok := d.text(fp, "when."+field); ok {
			spec.Numeric[field] = v
		}
	}
}

func (d *decoder) detectors(p pair, c *Config) {
	items, ok := d.list(p, "detectors")
	if !ok {
		return
	}
	ids := d.takenIDs(c)
	for _, it := range items {
		f := d.fields(it, "a detector", "exec", "args", "id")
		var e External
		if fp, ok := f["exec"]; ok {
			e.Exec, _ = d.text(fp, "detector exec")
		} else if it.kind == kindMap {
			d.fail(it.line, "a detector needs exec")
		}
		if fp, ok := f["args"]; ok {
			e.Args = d.texts(fp, "detector args")
		}
		if fp, ok := f["id"]; ok {
			e.ID, _ = d.text(fp, "detector id")
		}
		if e.Exec == "" {
			continue
		}
		if e.ID == "" {
			e.ID = detect.ExternalID(e.Exec)
		}
		if ids[e.ID] {
			d.fail(it.line, "detector id %q is already used by a built-in detector, a rule or another detector; set id to tell them apart", e.ID)
			continue
		}
		path := e.Exec
		if strings.ContainsRune(path, filepath.Separator) || strings.Contains(path, "/") {
			if !filepath.IsAbs(path) {
				path = filepath.Join(d.dir, path)
			}
		}
		det, err := detect.NewExternal(e.ID, path, e.Args, d.env)
		if err != nil {
			d.fail(it.line, "detector %s: %v", e.ID, err)
			continue
		}
		ids[e.ID] = true
		c.Detectors = append(c.Detectors, e)
		c.extra = append(c.extra, det)
	}
}

func (d *decoder) sinks(p pair, c *Config) {
	items, ok := d.list(p, "sinks")
	if !ok {
		return
	}
	names := map[string]bool{}
	for i, it := range items {
		f := d.fields(it, "a sink", "type", "url_env", "url_file", "secret_env", "secret_file", "token_env", "token_file", "routing_key_env", "routing_key_file", "on", "name", "repos")
		s := d.sinkFields(f)
		if err := s.Validate(); err != nil {
			d.fail(it.line, "sink: %v", err)
			continue
		}
		if names[s.Label(i)] {
			d.fail(it.line, "sink: the name %q is used twice", s.Label(i))
			continue
		}
		names[s.Label(i)] = true
		c.lines["sinks."+strconv.Itoa(len(c.Sinks))] = it.line
		c.Sinks = append(c.Sinks, s)
	}
}

func (d *decoder) sinkFields(f map[string]pair) notify.Spec {
	var s notify.Spec
	for key, dst := range map[string]*string{
		"type": &s.Type, "name": &s.Name, "url_env": &s.URLEnv, "url_file": &s.URLFile, "secret_env": &s.SecretEnv, "secret_file": &s.SecretFile,
		"token_env": &s.TokenEnv, "token_file": &s.TokenFile, "routing_key_env": &s.RoutingKeyEnv, "routing_key_file": &s.RoutingKeyFile,
	} {
		if fp, ok := f[key]; ok {
			if v, ok := d.text(fp, "sink "+key); ok {
				*dst = v
			}
		}
	}
	if fp, ok := f["on"]; ok {
		s.On = d.texts(fp, "sink on")
	}
	if fp, ok := f["repos"]; ok {
		if s.Repos = d.texts(fp, "sink repos"); len(s.Repos) == 0 {
			d.fail(fp.line, "sink: repos must list at least one owner/name or owner/*")
		}
	}
	return s
}

func (d *decoder) exports(p pair, c *Config) {
	f := d.fields(p.val, "exports", "prometheus", "otlp", "grafana_url")
	if gp, ok := f["grafana_url"]; ok {
		if v, ok := d.text(gp, "exports.grafana_url"); ok {
			if err := export.CheckGrafanaURL(v); err != nil {
				d.fail(gp.line, "exports: %v", err)
			} else {
				c.Exports.GrafanaURL = v
			}
		}
	}
	if pp, ok := f["prometheus"]; ok {
		pf := d.fields(pp.val, "exports.prometheus", "enabled")
		if ep, ok := pf["enabled"]; ok {
			if v, ok := d.boolean(ep, "exports.prometheus.enabled"); ok {
				c.Exports.Prometheus = v
			}
		}
	}
	op, ok := f["otlp"]
	if !ok || op.val.isNull() {
		return
	}
	of := d.fields(op.val, "exports.otlp", "endpoint_env", "endpoint_file", "headers_env", "headers_file", "traces", "metrics", "batch", "flush_s")
	spec := export.OTLPSpec{Traces: true, Metrics: true, Batch: export.DefaultBatch, FlushS: export.DefaultFlushS}
	for key, dst := range map[string]*string{"endpoint_env": &spec.EndpointEnv, "endpoint_file": &spec.EndpointFile, "headers_env": &spec.HeadersEnv, "headers_file": &spec.HeadersFile} {
		if fp, ok := of[key]; ok {
			if v, ok := d.text(fp, "exports.otlp."+key); ok {
				*dst = v
			}
		}
	}
	for key, dst := range map[string]*bool{"traces": &spec.Traces, "metrics": &spec.Metrics} {
		if fp, ok := of[key]; ok {
			if v, ok := d.boolean(fp, "exports.otlp."+key); ok {
				*dst = v
			}
		}
	}
	for key, dst := range map[string]*int{"batch": &spec.Batch, "flush_s": &spec.FlushS} {
		if fp, ok := of[key]; ok {
			if v, ok := d.integer(fp, "exports.otlp."+key); ok {
				*dst = v
			}
		}
	}
	if err := spec.Validate(); err != nil {
		d.fail(op.line, "exports: %v", err)
		return
	}
	c.Exports.OTLP = &spec
}

var (
	panelID  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
	repoName = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
)

const maxPanels = 50

func (d *decoder) dashboard(p pair, c *Config) {
	f := d.fields(p.val, "dashboard", "panels")
	pp, ok := f["panels"]
	if !ok {
		return
	}
	items, ok := d.list(pp, "dashboard.panels")
	if !ok {
		return
	}
	if len(items) > maxPanels {
		d.fail(pp.line, "dashboard.panels holds %d panels, the limit is %d", len(items), maxPanels)
		return
	}
	seen := map[string]bool{}
	for _, it := range items {
		pf := d.fields(it, "a panel", "id", "type", "repo", "span")
		panel := Panel{Span: 12}
		bad := false
		if fp, ok := pf["id"]; ok {
			if v, ok := d.text(fp, "panel id"); ok {
				panel.ID = v
			} else {
				bad = true
			}
		}
		if fp, ok := pf["type"]; ok {
			if v, ok := d.text(fp, "panel type"); ok {
				panel.Type = v
			} else {
				bad = true
			}
		}
		if fp, ok := pf["repo"]; ok {
			if v, ok := d.text(fp, "panel repo"); ok {
				panel.Repo = v
			} else {
				bad = true
			}
		}
		if fp, ok := pf["span"]; ok {
			if v, ok := d.integer(fp, "panel span"); ok {
				panel.Span = v
			} else {
				bad = true
			}
		}
		switch {
		case bad:
		case !panelID.MatchString(panel.ID):
			d.fail(it.line, "panel id %q must match %s", panel.ID, panelID)
		case seen[panel.ID]:
			d.fail(it.line, "panel id %q is used twice", panel.ID)
		case !contains(PanelTypes, panel.Type):
			d.fail(it.line, "panel %s: type %q must be one of %s", panel.ID, panel.Type, strings.Join(PanelTypes, ", "))
		case panel.Span < 1 || panel.Span > 12:
			d.fail(it.line, "panel %s: span must be between 1 and 12", panel.ID)
		case panel.Repo != "" && !repoName.MatchString(panel.Repo):
			d.fail(it.line, "panel %s: repo must look like owner/name", panel.ID)
		default:
			seen[panel.ID] = true
			c.Dashboard.Panels = append(c.Dashboard.Panels, panel)
		}
	}
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (d *decoder) features(p pair, c *Config) {
	f := d.fields(p.val, "features", "prs", "logs", "diagnosis", "graph", "cards")
	for key, dst := range map[string]*bool{"prs": &c.Features.PRs, "logs": &c.Features.Logs, "diagnosis": &c.Features.Diagnosis, "graph": &c.Features.Graph, "cards": &c.Features.Cards} {
		if fp, ok := f[key]; ok {
			if v, ok := d.boolean(fp, "features."+key); ok {
				*dst = v
			}
		}
	}
}

// Apply returns base with the file's thresholds set; with no thresholds it returns base unchanged.
func (c *Config) Apply(base model.Config) model.Config {
	out, err := detect.ApplyThresholds(base, c.Thresholds)
	if err != nil {
		return base
	}
	out.Digest = c.AnalysisDigest()
	return out
}

// DetectorSet returns the built-in and registered detectors, plus the file's rules and external detectors and the ones With added, minus the disabled ones.
func (c *Config) DetectorSet() ([]model.Detector, error) {
	return detect.Build(detect.BuildSpec{Disable: c.Disable, Extra: append(slices.Clone(c.extra), c.added.Detectors...), Thresholds: c.Thresholds})
}

// Notifier starts the sinks of the file and the ones With added.
func (c *Config) Notifier(ctx context.Context, o notify.Options) (*notify.Notifier, error) {
	return notify.New(ctx, c.SinkSpecs(), o)
}

func (c *Config) letsDataOut() bool {
	if c.Exports.Prometheus || c.Exports.OTLP != nil || len(c.Jira) > 0 || len(c.Badges) > 0 {
		return true
	}
	for _, s := range c.Sinks {
		if s.TokenEnv != "" || s.RoutingKeyEnv != "" || s.URLFile != "" || s.SecretFile != "" || s.TokenFile != "" || s.RoutingKeyFile != "" {
			return true
		}
	}
	return false
}

// Exporter starts the exports of the file; it returns nil when the file declares none and o is not Live.
func (c *Config) Exporter(ctx context.Context, o export.Options) (*export.Exporter, error) {
	o.Prices = cost.New(c.Prices())
	return export.New(ctx, c.Exports.In(c.Dir()), o)
}

// Configure sets the thresholds, the detectors and the prices of e.
func (c *Config) Configure(e *engine.Engine) error {
	ds, err := c.DetectorSet()
	if err != nil {
		return err
	}
	cfg, err := detect.ApplyThresholds(e.Config, c.Thresholds)
	if err != nil {
		return err
	}
	e.Detectors = ds
	e.Config = cfg
	e.Prices = cost.New(c.Prices())
	e.Config.PricePerMinute = c.Prices()
	return nil
}
