package detect

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var registry struct {
	mu   sync.RWMutex
	list []model.Detector
}

// Register adds a detector to the catalog next to the built-in ones; it fails on an empty or duplicate ID.
func Register(d model.Detector) error {
	id := d.ID()
	if id == "" {
		return errors.New("detect: cannot register a detector with an empty ID")
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	for _, c := range catalogLocked() {
		if c.ID() == id {
			return fmt.Errorf("detect: detector %s is already registered", id)
		}
	}
	registry.list = append(registry.list, d)
	return nil
}

func catalogLocked() []model.Detector {
	return append(All(), registry.list...)
}

// Catalog returns the built-in detectors followed by the registered ones.
func Catalog() []model.Detector {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	return catalogLocked()
}

// Param returns the threshold key of detector id set in cfg.Thresholds, or def when none is set.
func Param(cfg model.Config, id, key string, def float64) float64 {
	if v, ok := cfg.Thresholds[id][key]; ok {
		return v
	}
	return def
}

// MinSavingKey is the threshold every detector accepts: findings that save fewer seconds are dropped.
const MinSavingKey = "min_saving_s"

type tunable struct {
	key     string
	lo, hi  float64
	loOpen  bool
	integer bool
	set     func(*model.Config, float64)
}

var tunables = map[string][]tunable{
	"PAR001": {
		{key: "ratio", lo: 1, hi: 1000, set: func(c *model.Config, v float64) { c.ShardRatio = v }},
		{key: "gap_s", lo: 0, loOpen: true, hi: 86400, set: func(c *model.Config, v float64) { c.ShardMinGapS = v }},
	},
	"PAR004": {
		{key: "ratio", lo: 0, loOpen: true, hi: 1, set: func(c *model.Config, v float64) { c.DominantStepRatio = v }},
		{key: "min_s", lo: 0, hi: 86400},
	},
	"PAR006": {
		{key: "min_s", lo: 0, loOpen: true, hi: 86400, set: func(c *model.Config, v float64) { c.QueueMinS = v }},
	},
	"QUE001": {
		{key: "p95_s", lo: 0, loOpen: true, hi: 86400},
		{key: "min_jobs", lo: 1, hi: 10000, integer: true},
	},
	"REL003": {
		{key: "ratio", lo: 0, loOpen: true, hi: 1, set: func(c *model.Config, v float64) { c.TimeoutRatio = v }},
	},
	"REG001": {
		{key: "pct", lo: 0, loOpen: true, hi: 100000, set: func(c *model.Config, v float64) { c.RegressionPct = v }},
		{key: "min_s", lo: 0, loOpen: true, hi: 86400, set: func(c *model.Config, v float64) { c.RegressionMinS = v }},
		{key: "history_runs", lo: 1, hi: 100, integer: true, set: func(c *model.Config, v float64) { c.HistoryRuns = int(v) }},
		{key: "high_s", lo: 0, loOpen: true, hi: 86400},
		{key: "high_pct", lo: 0, loOpen: true, hi: 100000},
		{key: "high_pct_s", lo: 0, loOpen: true, hi: 86400},
		{key: "medium_s", lo: 0, loOpen: true, hi: 86400},
		{key: "medium_pct", lo: 0, loOpen: true, hi: 100000},
		{key: "medium_pct_s", lo: 0, loOpen: true, hi: 86400},
	},
	"CST001": {
		{key: "budget_usd", lo: 0, hi: 1e9, set: func(c *model.Config, v float64) { c.BudgetUSD = v }},
	},
	"CAC001": {
		{key: "step_min_s", lo: 0, hi: 86400},
		{key: "total_min_s", lo: 0, hi: 86400},
	},
	"RES001": {
		{key: "min_job_s", lo: 0, hi: 86400},
		{key: "cpu_avg_pct", lo: 0, loOpen: true, hi: 100},
		{key: "min_cores", lo: 1, hi: 1024, integer: true},
	},
	"SET001": {
		{key: "share", lo: 0, loOpen: true, hi: 1},
		{key: "min_job_s", lo: 0, hi: 86400},
	},
}

// Tunables lists, per detector ID, the threshold keys the configuration may set; MinSavingKey applies to all and is not listed.
func Tunables() map[string][]string {
	out := make(map[string][]string, len(tunables))
	for id, ts := range tunables {
		for _, t := range ts {
			out[id] = append(out[id], t.key)
		}
		sort.Strings(out[id])
	}
	return out
}

func (t tunable) check(v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("must be a finite number")
	}
	if t.integer && v != math.Trunc(v) {
		return fmt.Errorf("must be a whole number")
	}
	if v < t.lo || (t.loOpen && v == t.lo) || v > t.hi {
		op := ">="
		if t.loOpen {
			op = ">"
		}
		return fmt.Errorf("must be %s %g and <= %g", op, t.lo, t.hi)
	}
	return nil
}

func knownID(id string) bool {
	if OfExtension(id) {
		return true
	}
	for _, d := range Catalog() {
		if d.ID() == id {
			return true
		}
	}
	return false
}

// CheckThreshold reports why key of detector id cannot be set to v, or nil when it can.
func CheckThreshold(id, key string, v float64) error {
	if !knownID(id) {
		return fmt.Errorf("unknown detector %q", id)
	}
	if key == MinSavingKey {
		return tunable{lo: 0, hi: 1e9}.check(v)
	}
	for _, t := range tunables[id] {
		if t.key == key {
			return t.check(v)
		}
	}
	allowed := append([]string{MinSavingKey}, Tunables()[id]...)
	return fmt.Errorf("detector %s has no threshold %q (allowed: %s)", id, key, strings.Join(allowed, ", "))
}

// ApplyThresholds returns base with the thresholds of th set; defaults stay for every key th does not name.
func ApplyThresholds(base model.Config, th map[string]map[string]float64) (model.Config, error) {
	out := base
	extra := map[string]map[string]float64{}
	for id, m := range base.Thresholds {
		extra[id] = map[string]float64{}
		for k, v := range m {
			extra[id][k] = v
		}
	}
	ids := make([]string, 0, len(th))
	for id := range th {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		keys := make([]string, 0, len(th[id]))
		for k := range th[id] {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := th[id][k]
			if err := CheckThreshold(id, k, v); err != nil {
				return base, fmt.Errorf("%s.%s: %w", id, k, err)
			}
			for _, t := range tunables[id] {
				if t.key == k && t.set != nil {
					t.set(&out, v)
				}
			}
			if extra[id] == nil {
				extra[id] = map[string]float64{}
			}
			extra[id][k] = v
		}
	}
	if len(extra) > 0 {
		out.Thresholds = extra
	}
	return out, nil
}

type savingFloor struct {
	model.Detector
	minS float64
}

func (s savingFloor) Detect(in model.Input) []model.Finding {
	var out []model.Finding
	for _, f := range s.Detector.Detect(in) {
		if f.Savings.Seconds != nil && *f.Savings.Seconds < s.minS {
			continue
		}
		out = append(out, f)
	}
	return out
}

// BuildSpec selects the detectors of one run configuration.
type BuildSpec struct {
	Disable    []string
	Extra      []model.Detector
	Thresholds map[string]map[string]float64
}

// Build returns the catalog plus spec.Extra without the disabled IDs, each wrapped by its MinSavingKey floor when set.
// It fails on an Extra detector whose ID is already taken and on an unknown disabled ID, unless it is one of an extension, which may not be installed now.
func Build(spec BuildSpec) ([]model.Detector, error) {
	all := Catalog()
	taken := map[string]bool{}
	for _, d := range all {
		taken[d.ID()] = true
	}
	for _, d := range spec.Extra {
		if taken[d.ID()] {
			return nil, fmt.Errorf("detector id %s is already taken", d.ID())
		}
		taken[d.ID()] = true
		all = append(all, d)
	}
	off := map[string]bool{}
	for _, id := range spec.Disable {
		if !taken[id] && !OfExtension(id) {
			return nil, fmt.Errorf("cannot disable unknown detector %q", id)
		}
		off[id] = true
	}
	var out []model.Detector
	for _, d := range all {
		if off[d.ID()] {
			continue
		}
		if v, ok := spec.Thresholds[d.ID()][MinSavingKey]; ok && v > 0 {
			d = savingFloor{Detector: d, minS: v}
		}
		out = append(out, d)
	}
	return out, nil
}
