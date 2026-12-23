package mcp

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	shortStepS    = 3
	bigSharePct   = 10
	jobsInFull    = 40
	slowestInFull = 10
	mostJobs      = 200
	mostFindings  = 50
)

type runAnswer struct {
	Run      model.Run        `json:"run"`
	ElapsedS float64          `json:"elapsed_s"`
	ETAS     float64          `json:"eta_s,omitempty"`
	Trend    *model.Trend     `json:"trend,omitempty"`
	Jobs     []jobAnswer      `json:"jobs"`
	LeftOut  int              `json:"jobs_left_out,omitempty"`
	Shards   []model.ShardSet `json:"shards"`
	Analysis briefAnalysis    `json:"analysis"`
	Sampled  bool             `json:"has_samples"`
}

type jobAnswer struct {
	ID             int64               `json:"id"`
	Name           string              `json:"name"`
	Group          string              `json:"group,omitempty"`
	Status         model.Status        `json:"status"`
	Conclusion     model.Conclusion    `json:"conclusion,omitempty"`
	Kept           bool                `json:"kept,omitempty"`
	URL            string              `json:"url,omitempty"`
	Labels         []string            `json:"labels,omitempty"`
	Needs          []string            `json:"needs,omitempty"`
	TimeoutMinutes int                 `json:"timeout_minutes,omitempty"`
	StartedAt      *time.Time          `json:"started_at,omitempty"`
	QueueS         float64             `json:"queue_s"`
	DurationS      float64             `json:"duration_s"`
	Critical       bool                `json:"critical"`
	BilledMin      int                 `json:"billed_min,omitempty"`
	Progress       *model.StepProgress `json:"progress,omitempty"`
	Trend          *model.Trend        `json:"trend,omitempty"`
	Footprint      *model.Footprint    `json:"footprint,omitempty"`
	StepViews      []stepAnswer        `json:"step_views"`
	StepsLeftOut   int                 `json:"steps_left_out,omitempty"`
}

type stepAnswer struct {
	Number     int                 `json:"number"`
	Name       string              `json:"name"`
	Status     model.Status        `json:"status,omitempty"`
	Conclusion model.Conclusion    `json:"conclusion,omitempty"`
	DurationS  float64             `json:"duration_s"`
	PctOfJob   float64             `json:"pct_of_job"`
	Kind       string              `json:"kind,omitempty"`
	Progress   *model.StepProgress `json:"progress,omitempty"`
	Trend      *model.Trend        `json:"trend,omitempty"`
	Footprint  *model.Footprint    `json:"footprint,omitempty"`
	Findings   []string            `json:"findings,omitempty"`
}

type briefAnalysis struct {
	Totals   model.Totals   `json:"totals"`
	Coverage model.Coverage `json:"coverage"`
	Findings []briefFinding `json:"findings"`
	LeftOut  int            `json:"findings_left_out,omitempty"`
}

type briefFinding struct {
	ID       string   `json:"id"`
	Detector string   `json:"detector"`
	Severity string   `json:"severity"`
	Title    string   `json:"title"`
	Happened string   `json:"happened,omitempty"`
	Place    string   `json:"place,omitempty"`
	JobID    int64    `json:"job_id,omitempty"`
	Step     int      `json:"step,omitempty"`
	SavingsS *float64 `json:"savings_s,omitempty"`
}

func getRun(ctx context.Context, b RunViewer, args json.RawMessage) (any, error) {
	var a struct {
		URL string `json:"url"`
		Job string `json:"job"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := requireURL("url", a.URL); err != nil {
		return nil, err
	}
	v, err := b.RunView(ctx, a.URL)
	if err != nil {
		return nil, err
	}
	untrusted := map[string]string{"title": v.Run.Title, "actor": v.Run.Actor, "branch": v.Run.Branch}
	v.Run.Title, v.Run.Actor, v.Run.Branch, v.Run.Jobs = "", "", "", nil
	v.Analysis = normalize(v.Analysis)
	if a.Job != "" {
		if v, err = onlyJob(v, a.Job); err != nil {
			return nil, err
		}
	}
	return map[string]any{"run_view": answerOf(v, a.Job != ""), "untrusted": untrusted, "notice": UntrustedNotice}, nil
}

func onlyJob(v model.RunView, word string) (model.RunView, error) {
	names := make([]string, len(v.Jobs))
	for i, j := range v.Jobs {
		if j.Name == word || strconv.FormatInt(j.ID, 10) == word {
			v.Jobs, v.Shards = []model.JobView{j}, nil
			v.Analysis.Findings = slices.DeleteFunc(slices.Clone(v.Analysis.Findings), func(f model.Finding) bool { return f.JobID != j.ID })
			return v, nil
		}
		names[i] = j.Name
	}
	return v, Choices(fmt.Sprintf("this run has no job %q; untrusted.names lists its jobs", word), names)
}

func answerOf(v model.RunView, whole bool) runAnswer {
	out := runAnswer{
		Run: v.Run, ElapsedS: tenth(v.ElapsedS), ETAS: tenth(v.ETAS), Trend: tidyTrend(v.Trend), Shards: v.Shards, Sampled: v.HasSample,
		Jobs: make([]jobAnswer, 0, min(len(v.Jobs), mostJobs)), Analysis: brief(v.Analysis),
	}
	if out.Shards == nil {
		out.Shards = []model.ShardSet{}
	}
	open := inFull(v.Jobs)
	for i, j := range v.Jobs {
		switch {
		case whole || open[j.ID]:
			out.Jobs = append(out.Jobs, jobInFull(j, whole))
		case i < mostJobs:
			out.Jobs = append(out.Jobs, jobInShort(j))
		default:
			out.LeftOut++
		}
	}
	return out
}

func jobInShort(j model.JobView) jobAnswer {
	return jobAnswer{
		ID: j.ID, Name: j.Name, Status: j.Status, Conclusion: j.Conclusion, Kept: j.Kept, QueueS: tenth(j.QueueS), DurationS: tenth(j.DurationS), Critical: j.Critical,
		StepViews: []stepAnswer{}, StepsLeftOut: len(j.StepViews),
	}
}

func jobInFull(j model.JobView, whole bool) jobAnswer {
	a := jobInShort(j)
	a.Group, a.URL, a.Labels, a.Needs, a.TimeoutMinutes, a.StartedAt, a.BilledMin = j.Group, j.URL, j.Labels, j.Needs, j.TimeoutMinutes, j.StartedAt, j.BilledMin
	a.Progress, a.Trend, a.Footprint = going(j.Status, j.Progress), tidyTrend(j.Trend), tidyFootprint(j.Footprint)
	for _, s := range j.StepViews {
		if whole || worthwhile(s) {
			a.StepViews = append(a.StepViews, stepOf(s))
			a.StepsLeftOut--
		}
	}
	return a
}

func inFull(jobs []model.JobView) map[int64]bool {
	open := make(map[int64]bool, len(jobs))
	for _, j := range jobs {
		open[j.ID] = len(jobs) <= jobsInFull || j.Critical || j.Status == model.StatusInProgress || j.Conclusion.Failed()
	}
	slowest := slices.SortedFunc(slices.Values(jobs), func(a, b model.JobView) int { return cmp.Compare(b.DurationS, a.DurationS) })
	for _, j := range slowest[:min(len(slowest), slowestInFull)] {
		open[j.ID] = true
	}
	return open
}

func worthwhile(s model.StepView) bool {
	return s.Status == model.StatusInProgress || s.Conclusion.Failed() || s.DurationS >= shortStepS || s.PctOfJob >= bigSharePct && s.DurationS >= 1
}

func stepOf(s model.StepView) stepAnswer {
	a := stepAnswer{
		Number: s.Number, Name: s.Name, DurationS: tenth(s.DurationS), PctOfJob: tenth(s.PctOfJob), Kind: s.Kind,
		Progress: going(s.Status, s.Progress), Footprint: tidyFootprint(s.Footprint), Findings: s.Findings,
	}
	if s.Status != model.StatusCompleted {
		a.Status = s.Status
	}
	if s.Conclusion != model.ConclusionSuccess {
		a.Conclusion = s.Conclusion
	}
	if t := s.Trend; t != nil && t.Verdict != model.TrendSame {
		a.Trend = tidyTrend(t)
	}
	return a
}

func going(s model.Status, p *model.StepProgress) *model.StepProgress {
	if p == nil || s != model.StatusInProgress {
		return nil
	}
	q := *p
	q.Pct, q.ETAS = tenth(q.Pct), tenth(q.ETAS)
	return &q
}

func brief(a model.Analysis) briefAnalysis {
	shown := a.Findings[:min(len(a.Findings), mostFindings)]
	out := briefAnalysis{Totals: a.Totals, Coverage: a.Coverage, Findings: make([]briefFinding, len(shown)), LeftOut: len(a.Findings) - len(shown)}
	for i, f := range shown {
		out.Findings[i] = briefFinding{ID: f.ID, Detector: f.Detector, Severity: f.Severity, Title: f.Title, Happened: f.Happened, Place: detect.Place(f), JobID: f.JobID, Step: f.Step, SavingsS: f.Savings.Seconds}
	}
	return out
}

func tidyTrend(t *model.Trend) *model.Trend {
	if t == nil {
		return nil
	}
	return &model.Trend{N: t.N, P50S: tenth(t.P50S), P90S: tenth(t.P90S), DeltaS: tenth(t.DeltaS), DeltaPct: tenth(t.DeltaPct), Verdict: t.Verdict}
}

func tidyFootprint(f *model.Footprint) *model.Footprint {
	if f == nil {
		return nil
	}
	g := *f
	for _, x := range []*float64{&g.CPUAvg, &g.CPUP95, &g.MemPeakPct, &g.IOWaitAvg, &g.PSICPUMax, &g.PSIMemMax, &g.PSIIOMax} {
		*x = tenth(*x)
	}
	g.ReadBytes, g.WriteBytes = math.Round(g.ReadBytes), math.Round(g.WriteBytes)
	return &g
}

func tenth(x float64) float64 { return math.Round(x*10) / 10 }
