package tuning

import (
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Report is the body of GET /api/tuning: where the machine time of the window went, what of it bought nothing, and the changes worth making, best first.
// PartialBefore is the time before which some runs are not known, null when none is missing.
type Report struct {
	Since         time.Time           `json:"since"`
	Until         time.Time           `json:"until"`
	Map           TimeMap             `json:"map"`
	Suggestions   []Suggestion        `json:"suggestions"`
	Losses        []Loss              `json:"losses"`
	Workflows     []Tuned             `json:"workflows"`
	MicrosPerUnit int                 `json:"micros_per_unit"`
	PartialBefore *time.Time          `json:"partial_before"`
	Coverage      model.StatsCoverage `json:"coverage"`
	Reads         model.ReadState     `json:"reads"`
	PullReads     model.ReadState     `json:"pull_reads"`
}

// Tuned says whether a workflow has a model to ask questions of, how well it explains its runs, and how often it runs.
type Tuned struct {
	Repo     string `json:"repo"`
	Workflow string `json:"workflow"`
	Rate     Rate   `json:"rate"`
	Reason   Reason `json:"reason,omitempty"`
	Check    Check  `json:"check"`
}

// WhatIf is the body of GET /api/tuning/whatif: the answer of the model with how much of the history it was fitted on.
type WhatIf struct {
	Answer
	Rate     Rate                `json:"rate"`
	Coverage model.StatsCoverage `json:"coverage"`
	Reads    model.ReadState     `json:"reads"`
}

// RunnerReport is the body of GET /api/tuning/runners: each job of the busiest workflows with the runner it has, what the sampler saw it use, and the one that fits.
type RunnerReport struct {
	Jobs          []Machine           `json:"jobs"`
	Sampled       int                 `json:"sampled_runs"`
	SizesAsOf     string              `json:"sizes_as_of"`
	SizesSource   string              `json:"sizes_source"`
	MicrosPerUnit int                 `json:"micros_per_unit"`
	Coverage      model.StatsCoverage `json:"coverage"`
	Reads         model.ReadState     `json:"reads"`
}

// StorageReport is the body of GET /api/tuning/storage: how much each repository keeps in caches or, for one repository, its caches and artifacts, what the caches save and the changes worth making.
type StorageReport struct {
	Usage           []RepoUsage         `json:"usage"`
	UsageReads      model.ReadState     `json:"usage_reads"`
	Repo            string              `json:"repo,omitempty"`
	Caches          *CacheReport        `json:"caches"`
	CachesReason    string              `json:"caches_reason,omitempty"`
	Artifacts       *ArtifactReport     `json:"artifacts"`
	ArtifactsReason string              `json:"artifacts_reason,omitempty"`
	Pays            []CachePay          `json:"pays"`
	Suggestions     []Suggestion        `json:"suggestions"`
	Coverage        model.StatsCoverage `json:"coverage"`
	Pending         int                 `json:"pending"`
}

// RepoUsage is how much one repository keeps in caches, against the size at which GitHub starts to evict unless the repository raised it.
type RepoUsage struct {
	Repo       string  `json:"repo"`
	Count      int     `json:"count"`
	SizeBytes  int64   `json:"size_bytes"`
	LimitBytes int64   `json:"limit_bytes"`
	UsedPct    float64 `json:"used_pct"`
}

// UsageOfStore holds the caches of one repository against the limit.
func UsageOfStore(repo string, u model.CacheUsage) RepoUsage {
	return RepoUsage{Repo: repo, Count: u.Count, SizeBytes: u.SizeBytes, LimitBytes: model.DefaultCacheLimit, UsedPct: round1(100 * float64(u.SizeBytes) / model.DefaultCacheLimit)}
}
