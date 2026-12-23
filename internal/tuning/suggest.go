package tuning

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
)

const (
	daysPerMonth   = 30
	maxSuggestions = 40
	steadyRuns     = 5
	tightErrorPct  = 5
	lossMinPct     = 1
	sureRuns       = 3
)

// Levels of confidence of a suggestion.
const (
	High   = "high"
	Medium = "medium"
	Low    = "low"
)

// Kinds of suggestion that do not come from the model of a workflow.
const (
	SuggestConcurrency = "concurrency"
	SuggestDocs        = "docs"
	SuggestShare       = "share"
	SuggestRetention   = "retention"
	SuggestCacheScope  = "cache_scope"
)

// Rate is how often a workflow runs: Runs of them were seen over Days, and PerMonth is zero when they span less than a day.
type Rate struct {
	Runs     int     `json:"runs"`
	Days     float64 `json:"days"`
	PerMonth float64 `json:"per_month"`
}

// RateOf reads the rate from the creation times of the runs of a workflow, up to until.
func RateOf(created []time.Time, until time.Time) Rate {
	r := Rate{Runs: len(created)}
	if len(created) == 0 {
		return r
	}
	r.Days = round1(math.Max(0, until.Sub(slices.MinFunc(created, time.Time.Compare)).Hours()/24))
	if r.Days >= 1 {
		r.PerMonth = round1(float64(r.Runs) / r.Days * daysPerMonth)
	}
	return r
}

// Subject is one workflow to advise on: its model, or why it has none.
type Subject struct {
	Flow  Flow
	Model Model
	Why   Reason
}

// Saving is what a change saves on each run, negative when it costs more. MonthRunnerS and MonthCostMicros are per 30 days, null when the runs seen span less than a day.
type Saving struct {
	WallS           float64  `json:"wall_s"`
	RunnerS         float64  `json:"runner_s"`
	CostMicros      int64    `json:"cost_micros"`
	MonthWallS      *float64 `json:"month_wall_s"`
	MonthRunnerS    *float64 `json:"month_runner_s"`
	MonthCostMicros *int64   `json:"month_cost_micros"`
	StorageBytes    int64    `json:"storage_bytes,omitempty"`
	BestCase        bool     `json:"best_case,omitempty"`
}

// Suggestion is one change worth making. Title, Method and YAML are words of this program; Job, Subject and Workflow are text of the repository.
type Suggestion struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Repo       string   `json:"repo"`
	Workflow   string   `json:"workflow,omitempty"`
	Job        string   `json:"job,omitempty"`
	Subject    string   `json:"subject,omitempty"`
	Title      string   `json:"title"`
	Saving     Saving   `json:"saving"`
	Method     string   `json:"method"`
	Confidence string   `json:"confidence"`
	Caution    string   `json:"caution,omitempty"`
	YAML       string   `json:"yaml"`
	Edits      []string `json:"edits"`
}

func suggestionID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:6])
}

func (s Saving) monthly(r Rate) Saving {
	if r.PerMonth <= 0 {
		return s
	}
	wall, runner := math.Round(s.WallS*r.PerMonth), math.Round(s.RunnerS*r.PerMonth)
	micros := int64(math.Round(float64(s.CostMicros) * r.PerMonth))
	s.MonthWallS, s.MonthRunnerS, s.MonthCostMicros = &wall, &runner, &micros
	return s
}

func (s Subject) suggestion(kind, job, subject string) Suggestion {
	return Suggestion{
		ID: suggestionID(s.Flow.Repo, s.Flow.Workflow, kind, job, subject), Kind: kind, Repo: s.Flow.Repo, Workflow: s.Flow.Workflow,
		Job: job, Subject: subject, Edits: []string{},
	}
}

func (m Model) confidence() string {
	if m.Check.Runs >= steadyRuns && m.Check.ErrorPct <= tightErrorPct {
		return Medium
	}
	return Low
}

func (m Model) method() string {
	return fmt.Sprintf("Worked out from the usual times of %d runs with the same jobs. Worked out the same way, the durations of those runs come within %s%% of the measured ones.",
		m.Check.Runs, strconv.FormatFloat(math.Max(0.1, math.Ceil(m.Check.ReplayPct*10)/10), 'f', -1, 64))
}

func (s Subject) fromIdea(i Idea, p cost.Prices) Suggestion {
	out := s.suggestion(i.Kind, i.Job, i.Arg)
	out.Edits = i.Edits
	out.Method, out.Confidence = s.Model.method(), s.Model.confidence()
	out.Saving = Saving{WallS: i.WallS, RunnerS: i.RunnerS, CostMicros: i.CostMicros, BestCase: i.BestCase}.monthly(s.Flow.Rate)
	job := s.Model.job(i.Job)
	switch i.Kind {
	case EditShards:
		out.Title = "Run the tests of this job on " + strconv.Itoa(i.N) + " machines"
		out.YAML = shardYAML(i.Job, i.N)
		out.Caution = "The test tool must be able to run one part of the tests, and more machines at once can wait longer when the runners are at their limit."
	case EditCache:
		out.Title = "Make the cache of this job hit every time"
		out.YAML = cacheYAML(i.Job, installOf(*job))
		out.Method = "The install and setup steps take this much less in the fastest quarter of the runs, which is what a cache hit gives. " + out.Method
		out.Confidence = Low
	case EditUndep:
		out.Title = "Start this job without waiting for the other one"
		out.YAML = needsYAML(i.Job, job.Needs, i.Arg)
		out.Caution = "Only when the job uses nothing the other one makes. No step of either says that it hands over files, but the workflow file decides."
		out.Confidence = Low
	case EditSplit:
		out.Title = "Move the longest step to a job of its own"
		out.YAML = splitYAML(i.Job, job.Needs)
		out.Confidence = Low
	case EditMerge:
		out.Title = "Run two short jobs as one"
		out.YAML = mergeYAML(i.Arg)
		out.Method = "Each job is billed a full minute at least, so two short ones cost more than one that does both. " + out.Method
	case EditRunner:
		out = s.runner(out, *job, i)
	}
	return out
}

func (s Subject) runner(out Suggestion, j Job, i Idea) Suggestion {
	size, _ := sizeOf(i.Arg)
	out.YAML = runnerYAML(i.Job, i.Arg)
	out.Method = fmt.Sprintf("Measured %d times in %s: the job used %s%% of %d cores on average and %s GB of memory at most.",
		j.Usage.Samples, runsText(j.Usage.Runs), strconv.FormatFloat(math.Round(j.Usage.CPUAvgPct), 'f', -1, 64), j.Usage.Cores,
		strconv.FormatFloat(round1(float64(j.Usage.MemPeak)/gib), 'f', -1, 64))
	if i.BestCase {
		out.Title = "Give this job " + strconv.Itoa(size.Cores) + " cores"
		out.Caution = "The best case: only the time with a full processor gets shorter, and only if the work can use every core."
		out.Confidence = Low
		return out
	}
	out.Title = "Run this job on " + strconv.Itoa(size.Cores) + " cores"
	out.Confidence = Medium
	if j.Usage.Runs >= sureRuns {
		out.Confidence = High
	}
	return out
}

func seenIn(runs int, sure string) string {
	if runs < sureRuns {
		return Low
	}
	return sure
}

func runsText(n int) string {
	if n == 1 {
		return "1 run"
	}
	return strconv.Itoa(n) + " runs"
}

func (s Subject) fromLoss(l Loss, def string) (Suggestion, bool) {
	if l.Of == 0 || l.Pct < lossMinPct {
		return Suggestion{}, false
	}
	each := s.Flow.scale() * float64(l.Of)
	saving := Saving{RunnerS: round1(l.RunnerS / each), CostMicros: int64(float64(l.CostMicros) / each)}.monthly(s.Flow.Rate)
	switch l.Kind {
	case LossSuperseded:
		out := s.suggestion(SuggestConcurrency, "", "")
		out.Title = "Cancel the runs that a newer commit overtook"
		out.Method = fmt.Sprintf("%d of the last %d runs kept going after a newer run of the same branch had started. The time after that is the saving.", l.Runs, l.Of)
		out.Confidence, out.YAML, out.Saving = seenIn(l.Runs, High), concurrencyYAML(def), saving
		return out, true
	case LossDocs:
		out := s.suggestion(SuggestDocs, "", "")
		out.Title = "Skip this workflow when only documentation changed"
		out.Method = fmt.Sprintf("Runs for pull requests that changed nothing but documentation: %d of the last %d. Their whole time is the saving.", l.Runs, l.Of)
		out.Caution = "A required check that never starts blocks the merge. If this workflow is required, filter the paths inside a job instead."
		out.Confidence, out.YAML, out.Saving = seenIn(l.Runs, Medium), docsYAML(), saving
		return out, true
	case LossRepeated:
		out := s.suggestion(SuggestShare, "", l.Step)
		out.Title = "Do this step once and share what it makes"
		out.Method = fmt.Sprintf("The step ran in %d jobs of %s. The saving is every copy but one, before the time to pass the result on (%s).", l.Jobs, runsText(l.Runs), l.Detector)
		out.Confidence, out.YAML, out.Saving = seenIn(l.Runs, Medium), shareYAML(l.Step), saving
		return out, true
	}
	return Suggestion{}, false
}

// Suggest turns the ideas of the models and the losses of the runs into changes to make, the ones that make people wait least first, then the cheapest.
func Suggest(subjects []Subject, losses []Loss, p cost.Prices) []Suggestion {
	out := []Suggestion{}
	for _, s := range subjects {
		if s.Why == "" && len(s.Model.Jobs) > 0 {
			for _, i := range s.Model.Ideas(p) {
				out = append(out, s.fromIdea(i, p))
			}
		}
		for _, l := range losses {
			if l.Repo != s.Flow.Repo || l.Workflow != s.Flow.Workflow {
				continue
			}
			if g, ok := s.fromLoss(l, s.Flow.Default); ok {
				out = append(out, g)
			}
		}
	}
	Rank(out)
	return out[:min(len(out), maxSuggestions)]
}

func perMonth(s Saving) (wall, runner float64, micros int64) {
	wall, runner, micros = s.WallS, s.RunnerS, s.CostMicros
	if s.MonthWallS != nil {
		wall, runner, micros = *s.MonthWallS, *s.MonthRunnerS, *s.MonthCostMicros
	}
	return wall, runner, micros
}

// Rank orders suggestions by the duration they save in a month, then by money, then by machine time.
func Rank(list []Suggestion) {
	slices.SortStableFunc(list, func(a, b Suggestion) int {
		aw, ar, ac := perMonth(a.Saving)
		bw, br, bc := perMonth(b.Saving)
		return cmp.Or(cmp.Compare(math.Max(0, bw), math.Max(0, aw)), cmp.Compare(bc, ac), cmp.Compare(br, ar), strings.Compare(a.ID, b.ID))
	})
}

const (
	goodRetentionDays = 7
	minRetentionBytes = 100 << 20
	minUnusedBytes    = 200 << 20
)

// SuggestStorage turns what a repository keeps in caches and artifacts into changes to make.
func SuggestStorage(repo string, caches *CacheReport, artifacts *ArtifactReport) []Suggestion {
	out := []Suggestion{}
	if artifacts != nil {
		for _, f := range artifacts.Families {
			saved := f.KeptBytes - int64(float64(f.PerDayBytes)*goodRetentionDays)
			if f.RetentionDays <= goodRetentionDays || saved < minRetentionBytes {
				continue
			}
			out = append(out, Suggestion{
				ID: suggestionID(repo, SuggestRetention, f.Name), Kind: SuggestRetention, Repo: repo, Subject: f.Name, Edits: []string{},
				Title:  "Keep this artifact for " + strconv.Itoa(goodRetentionDays) + " days",
				Saving: Saving{StorageBytes: saved},
				Method: fmt.Sprintf("%d artifacts of the last %s days are kept for %s days each. The saving is the room they take in the end at this pace, less what they would take when kept for 7 days.",
					f.Entries, trim(artifacts.Days), trim(f.RetentionDays)),
				Confidence: High, YAML: retentionYAML(f.Name),
			})
		}
	}
	if caches != nil && caches.NeverUsedBytes >= minUnusedBytes {
		out = append(out, Suggestion{
			ID: suggestionID(repo, SuggestCacheScope), Kind: SuggestCacheScope, Repo: repo, Edits: []string{},
			Title:  "Save caches on the default branch only",
			Saving: Saving{StorageBytes: caches.NeverUsedBytes},
			Method: fmt.Sprintf("%d of the %d caches listed are more than a day old and were never restored. A cache that a pull request saves can be read by that pull request only.",
				caches.NeverUsed, caches.Listed),
			Confidence: Medium, YAML: cacheScopeYAML(),
		})
	}
	return out
}

func trim(v float64) string { return strconv.FormatFloat(round1(v), 'f', -1, 64) }
