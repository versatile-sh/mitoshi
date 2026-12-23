// Package cost prices the runner minutes of a run from GitHub hosted list prices, with overrides per runner label.
package cost

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var coreTiers = []int{2, 4, 8, 16, 32, 64, 96}

var defaults = map[string][]float64{
	"linux":       {0.006, 0.012, 0.022, 0.042, 0.082, 0.162, 0.252},
	"linux-arm":   {0.005, 0.008, 0.014, 0.026, 0.050, 0.098},
	"windows":     {0.010, 0.022, 0.042, 0.082, 0.162, 0.322, 0.552},
	"macos":       {0.062},
	"macos-large": {0.077},
	"macos-xl":    {0.102},
}

var coresPattern = regexp.MustCompile(`(\d+)-?cores?`)

// Table prices runner minutes in USD; the zero value uses the GitHub hosted list prices.
// Overrides are keyed by lower-case runner label, or by family (linux, windows, macos) for an unsized runner.
type Table struct{ over map[string]float64 }

// New returns a Table that prefers overrides, keyed by runner label, over the list prices.
func New(overrides map[string]float64) Table {
	over := make(map[string]float64, len(overrides))
	for k, v := range overrides {
		if v >= 0 && !math.IsNaN(v) && !math.IsInf(v, 0) {
			over[strings.ToLower(strings.TrimSpace(k))] = v
		}
	}
	return Table{over: over}
}

func selfHosted(j model.Job) bool {
	return slices.ContainsFunc(j.Labels, func(l string) bool { return strings.EqualFold(l, "self-hosted") })
}

func tier(prices []float64, cores int) float64 {
	i := 0
	for n, c := range coreTiers[:len(prices)] {
		if c <= cores {
			i = n
		}
	}
	return prices[i]
}

func coresOf(labels []string) int {
	for _, l := range labels {
		if m := coresPattern.FindStringSubmatch(strings.ToLower(l)); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

func has(labels []string, sub string) bool {
	return slices.ContainsFunc(labels, func(l string) bool { return strings.Contains(strings.ToLower(l), sub) })
}

func (t Table) labelOverride(j model.Job) (float64, bool) {
	for _, l := range j.Labels {
		if v, ok := t.over[strings.ToLower(l)]; ok {
			return v, true
		}
	}
	return 0, false
}

func (t Table) family(j model.Job) (float64, bool) {
	os := model.JobOS(j)
	cores := coresOf(j.Labels)
	switch os {
	case "macos":
		key := "macos"
		switch {
		case has(j.Labels, "xlarge"), has(j.Labels, "-xl"):
			key = "macos-xl"
		case has(j.Labels, "large"):
			key = "macos-large"
		}
		if v, ok := t.over[key]; ok && cores == 0 {
			return v, true
		}
		return defaults[key][0], true
	case "windows":
		if v, ok := t.over["windows"]; ok && cores == 0 {
			return v, true
		}
		return tier(defaults["windows"], cores), true
	}
	key := "linux"
	if has(j.Labels, "arm") {
		key = "linux-arm"
	}
	if v, ok := t.over["linux"]; ok && cores == 0 && key == "linux" {
		return v, true
	}
	return tier(defaults[key], cores), true
}

// Class names the runner of j with a bounded vocabulary: self-hosted, or the OS family with arm, large, xl or the core tier, such as linux-arm, macos-xl or windows-8-cores.
func Class(j model.Job) string {
	if selfHosted(j) {
		return "self-hosted"
	}
	os := model.JobOS(j)
	switch os {
	case "macos":
		switch {
		case has(j.Labels, "xlarge"), has(j.Labels, "-xl"):
			return "macos-xl"
		case has(j.Labels, "large"):
			return "macos-large"
		}
		return os
	case "linux":
		if has(j.Labels, "arm") {
			os = "linux-arm"
		}
	}
	if cores := coresOf(j.Labels); cores >= coreTiers[0] {
		snapped := coreTiers[0]
		for _, c := range coreTiers {
			if c <= cores {
				snapped = c
			}
		}
		return os + "-" + strconv.Itoa(snapped) + "-cores"
	}
	return os
}

// Rate is the USD per minute of the runner of j; self-hosted runners cost 0 unless a label override prices them.
func (t Table) Rate(j model.Job) float64 {
	if v, ok := t.labelOverride(j); ok {
		return v
	}
	if selfHosted(j) {
		return 0
	}
	v, _ := t.family(j)
	return v
}

// Minutes is the minutes a job is billed: its duration rounded up to a whole minute, at least one; 0 when skipped, never started or kept from an earlier attempt.
func Minutes(j model.Job, now time.Time) int {
	if j.StartedAt == nil || j.Kept || j.Conclusion == model.ConclusionSkipped {
		return 0
	}
	return max(1, int(math.Ceil(model.Span(j.StartedAt, j.CompletedAt, now)/60)))
}

// Job is the USD cost of one job at now.
func (t Table) Job(j model.Job, now time.Time) float64 {
	return float64(Minutes(j, now)) * t.Rate(j)
}

// Run is the USD cost of the jobs that run, one attempt, ran itself, at now and rounded to a tenth of a cent; nil while no job has started.
func (t Table) Run(run model.Run, now time.Time) *float64 {
	started := false
	var sum float64
	for _, j := range run.Ran() {
		if Minutes(j, now) == 0 {
			continue
		}
		started = true
		sum += t.Job(j, now)
	}
	if !started {
		return nil
	}
	v := math.Round(sum*1000) / 1000
	return &v
}
