package detect

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Step kinds assigned by StepKind.
const (
	KindSetup    = "setup"
	KindCheckout = "checkout"
	KindCache    = "cache"
	KindInstall  = "install"
	KindBuild    = "build"
	KindTest     = "test"
	KindLint     = "lint"
	KindUpload   = "upload"
	KindOther    = "other"
)

var kindRules = []struct {
	kind string
	keys []string
}{
	{KindCheckout, []string{"checkout"}},
	{KindCache, []string{"cache"}},
	{KindUpload, []string{"upload", "artifact"}},
	{KindSetup, []string{"setup", "set up"}},
	{KindInstall, []string{"install", "npm ci", "yarn", "pnpm", "go mod download", "dependencies"}},
	{KindLint, []string{"lint", "vet", "format", "gofmt", "prettier"}},
	{KindTest, []string{"test", "jest", "pytest", "playwright", "e2e", "race"}},
	{KindBuild, []string{"build", "compile", "make"}},
}

// StepKind classifies a step by keywords of its lowercase name, first rule wins:
// checkout, cache, upload, setup, install, lint, test, build; "Set up job" and "Complete job" are other.
func StepKind(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "set up job" || n == "complete job" {
		return KindOther
	}
	if strings.HasPrefix(n, "build") || strings.HasPrefix(n, "compile") {
		return KindBuild
	}
	for _, r := range kindRules {
		for _, k := range r.keys {
			if strings.Contains(n, k) {
				return r.kind
			}
		}
	}
	return KindOther
}

func ptr(f float64) *float64 { return &f }

func round2(f float64) float64 { return math.Round(f*100) / 100 }

func metric(v float64, u string) model.Metric { return model.Metric{V: round2(v), U: u} }

func f0(v float64) string { return strconv.FormatFloat(v, 'f', 0, 64) }

func f2(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }

func findingID(det, target string) string {
	h := sha256.Sum256([]byte(target))
	return det + ":" + hex.EncodeToString(h[:4])
}

func provisional(in model.Input) bool { return in.Run.Status != model.StatusCompleted }

func newFinding(in model.Input, det, target, title, severity, confidence string) model.Finding {
	if confidence == "high" && provisional(in) {
		confidence = "medium"
	}
	return model.Finding{
		ID:          findingID(det, target),
		Detector:    det,
		Target:      target,
		Title:       title,
		Severity:    severity,
		Confidence:  confidence,
		Provisional: provisional(in),
		Rule:        RuleText(det, Resolve(in.Config)),
		Evidence:    map[string]model.Metric{},
	}
}

// Clock returns the instant an input is evaluated at: Now, or the run's last observation when Now is zero.
func Clock(in model.Input) time.Time {
	if !in.Now.IsZero() {
		return in.Now
	}
	return in.Run.ObservedAt
}

// JobDurationS is the seconds a job has run: completed span, or elapsed time up to now while it runs; 0 before it starts.
func JobDurationS(j model.Job, now time.Time) float64 {
	return span(j.StartedAt, j.CompletedAt, now)
}

// StepDurationS is the seconds a step has run, on the same rule as JobDurationS.
func StepDurationS(s model.Step, now time.Time) float64 {
	return span(s.StartedAt, s.CompletedAt, now)
}

func span(start, end *time.Time, now time.Time) float64 {
	if start == nil {
		return 0
	}
	e := now
	if end != nil {
		e = *end
	}
	if d := e.Sub(*start).Seconds(); d > 0 {
		return d
	}
	return 0
}

// QueueS is the seconds a job waited for a runner; for a job still queued it is the wait so far.
func QueueS(j model.Job, now time.Time) float64 {
	if j.CreatedAt.IsZero() {
		return 0
	}
	if j.StartedAt != nil {
		return math.Max(0, j.StartedAt.Sub(j.CreatedAt).Seconds())
	}
	if j.Status == model.StatusQueued && !now.IsZero() {
		return math.Max(0, now.Sub(j.CreatedAt).Seconds())
	}
	return 0
}

// RunStart is the earliest creation time among the run and its jobs.
func RunStart(r model.Run) time.Time {
	start := r.CreatedAt
	for _, j := range r.Jobs {
		if !j.CreatedAt.IsZero() && (start.IsZero() || j.CreatedAt.Before(start)) {
			start = j.CreatedAt
		}
	}
	return start
}

// RunEnd is when the run finished: its completion time, else the last job completion; now while it runs.
func RunEnd(r model.Run, now time.Time) time.Time {
	if r.Status != model.StatusCompleted {
		return now
	}
	if r.CompletedAt != nil {
		return *r.CompletedAt
	}
	var end time.Time
	for _, j := range r.Jobs {
		if j.CompletedAt != nil && j.CompletedAt.After(end) {
			end = *j.CompletedAt
		}
	}
	if end.IsZero() {
		return r.UpdatedAt
	}
	return end
}

func skippedJob(j model.Job) bool { return j.Conclusion == model.ConclusionSkipped }

func selfHosted(j model.Job) bool {
	for _, l := range j.Labels {
		if strings.EqualFold(l, "self-hosted") {
			return true
		}
	}
	return false
}

func osFamily(s string) string {
	s = strings.ToLower(s)
	switch {
	case strings.Contains(s, "windows"):
		return "windows"
	case strings.Contains(s, "macos"), strings.Contains(s, "darwin"), strings.Contains(s, "osx"):
		return "macos"
	case strings.Contains(s, "linux"), strings.Contains(s, "ubuntu"):
		return "linux"
	}
	return ""
}

// JobOS is the runner family of a job: linux, windows or macos from its OS field, then its labels; linux when unknown.
func JobOS(j model.Job) string {
	if f := osFamily(j.OS); f != "" {
		return f
	}
	for _, l := range j.Labels {
		if f := osFamily(l); f != "" {
			return f
		}
	}
	return "linux"
}

// BilledMinutes is the minutes billed for a job: duration rounded up, at least one; 0 when skipped, unstarted or self-hosted.
func BilledMinutes(j model.Job, now time.Time) int {
	if j.StartedAt == nil || skippedJob(j) || selfHosted(j) {
		return 0
	}
	m := int(math.Ceil(JobDurationS(j, now) / 60))
	if m < 1 {
		m = 1
	}
	return m
}

func billed(in model.Input) (map[string]int, *float64) {
	now := Clock(in)
	cfg := Resolve(in.Config)
	minutes := map[string]int{}
	var cost float64
	priced := false
	for _, j := range in.Run.Jobs {
		m := BilledMinutes(j, now)
		if m == 0 {
			continue
		}
		os := JobOS(j)
		minutes[os] += m
		if p, ok := cfg.PricePerMinute[os]; ok {
			cost += float64(m) * p
			priced = true
		}
	}
	if !priced {
		return minutes, nil
	}
	return minutes, ptr(round2(cost))
}

// Percentile returns the p-th percentile (0-100) of an ascending slice by linear interpolation.
func Percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	pos := p / 100 * float64(n-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	return sorted[lo] + (sorted[hi]-sorted[lo])*(pos-float64(lo))
}

// Median returns the median of vs without modifying it.
func Median(vs []float64) float64 {
	c := append([]float64(nil), vs...)
	sort.Float64s(c)
	return Percentile(c, 50)
}

func mean(vs []float64) float64 {
	if len(vs) == 0 {
		return 0
	}
	var s float64
	for _, v := range vs {
		s += v
	}
	return s / float64(len(vs))
}

func normalizeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

func stepTarget(j model.Job, s model.Step) string {
	return j.Name + "/" + strconv.Itoa(s.Number)
}

func jobTarget(j model.Job) string { return j.Name }

const maxListedJobs = 10

func family(j model.Job) string {
	if j.Group != "" {
		return j.Group
	}
	if i := strings.Index(j.Name, " ("); i > 0 {
		return j.Name[:i]
	}
	return j.Name
}

// CurrentJobs returns the jobs of the latest attempt: on a re-run it keeps only the highest job ID per job name, in first-appearance order.
func CurrentJobs(r model.Run) []model.Job {
	if r.Attempt <= 1 {
		return r.Jobs
	}
	pos := map[string]int{}
	out := make([]model.Job, 0, len(r.Jobs))
	for _, j := range r.Jobs {
		i, ok := pos[j.Name]
		if !ok {
			pos[j.Name] = len(out)
			out = append(out, j)
			continue
		}
		if j.ID > out[i].ID {
			out[i] = j
		}
	}
	return out
}

func listJobs(names []string) string {
	c := append([]string(nil), names...)
	sort.Strings(c)
	if len(c) <= maxListedJobs {
		return strings.Join(c, ", ")
	}
	return strings.Join(c[:maxListedJobs], ", ") + " (+" + strconv.Itoa(len(c)-maxListedJobs) + " more)"
}
