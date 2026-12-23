package tuning

import (
	"cmp"
	"math"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// Kinds of machine time a change would have saved.
const (
	LossSuperseded  = "superseded"
	LossRepeated    = "repeated"
	LossPreparation = "preparation"
	LossDocs        = "docs"
	LossRetries     = "retries"
)

const (
	maxExamples    = 3
	maxLosses      = 40
	preparationMin = 0.25
	repeatedID     = "PAR005"
)

// Loss is machine time of one workflow that a change would have saved in the window, at the rate of the runs that were analysed.
// Runs of the Of analysed ones were affected; Step names the step of a repeated one and Detector the insight that found it.
type Loss struct {
	Kind       string         `json:"kind"`
	Repo       string         `json:"repo"`
	Workflow   string         `json:"workflow"`
	Step       string         `json:"step,omitempty"`
	Detector   string         `json:"detector,omitempty"`
	Runs       int            `json:"runs"`
	Of         int            `json:"of"`
	Jobs       int            `json:"jobs"`
	RunnerS    float64        `json:"runner_s"`
	CostMicros int64          `json:"cost_micros"`
	Pct        float64        `json:"pct"`
	Examples   []model.RunRef `json:"examples"`
}

func (l *Loss) hit(r model.Run) {
	l.Runs++
	if len(l.Examples) < maxExamples {
		l.Examples = append(l.Examples, r.RunRef)
	}
}

// Flow is the analysed runs of one workflow, newest first, the default branch of its repository and how often the workflow ran in the window.
type Flow struct {
	Repo     string
	Workflow string
	Default  string
	Runs     []model.Run
	Rate     Rate
}

func (f Flow) scale() float64 {
	return math.Max(1, float64(f.Rate.Runs)/float64(max(1, len(f.Runs))))
}

// Flows groups runs by workflow, busiest first; defaults gives the default branch of a repository.
func Flows(runs []model.Run, defaults func(repo string) string) []Flow {
	type key struct{ repo, workflow string }
	at := map[key]int{}
	var out []Flow
	for _, r := range runs {
		k := key{r.Repo, r.Workflow}
		i, ok := at[k]
		if !ok {
			i = len(out)
			at[k] = i
			out = append(out, Flow{Repo: r.Repo, Workflow: r.Workflow, Default: defaults(r.Repo)})
		}
		out[i].Runs = append(out[i].Runs, r)
	}
	for i := range out {
		slices.SortStableFunc(out[i].Runs, func(a, b model.Run) int { return b.CreatedAt.Compare(a.CreatedAt) })
	}
	slices.SortStableFunc(out, func(a, b Flow) int {
		return cmp.Or(cmp.Compare(len(b.Runs), len(a.Runs)), strings.Compare(a.Repo, b.Repo), strings.Compare(a.Workflow, b.Workflow))
	})
	return out
}

// Changeable leaves out the updates of Dependabot: no workflow file of the repository says how they run.
func Changeable(flows []Flow) []Flow {
	return slices.DeleteFunc(slices.Clone(flows), func(f Flow) bool { return f.Workflow == model.Dependabot })
}

func (f Flow) loss(kind string) Loss {
	return Loss{Kind: kind, Repo: f.Repo, Workflow: f.Workflow, Of: len(f.Runs), Examples: []model.RunRef{}}
}

func (f Flow) total() (s float64) {
	for _, r := range f.Runs {
		for _, j := range r.Executions() {
			if finished(j) {
				s += detect.JobDurationS(j, time.Time{})
			}
		}
	}
	return s
}

func (l Loss) of(total, scale float64) Loss {
	l.Pct = round1(100 * l.RunnerS / math.Max(1, total))
	l.RunnerS *= scale
	l.CostMicros = int64(math.Round(float64(l.CostMicros) * scale))
	return l
}

// Docs says which pull request branches changed nothing but documentation: true for documentation only, absent when it is not known.
type Docs map[string]map[string]bool

// Losses finds the machine time of each workflow that a change would have saved, the largest first within its kind.
func Losses(flows []Flow, docs Docs, p cost.Prices, cfg model.Config) []Loss {
	out := []Loss{}
	keep := func(l Loss) {
		if l.Runs > 0 && l.RunnerS > 0 {
			out = append(out, l)
		}
	}
	for _, f := range flows {
		total, scale := f.total(), f.scale()
		keep(f.superseded(p).of(total, scale))
		keep(f.retried(p).of(total, scale))
		keep(f.documentation(docs[f.Repo], p).of(total, scale))
		if l := f.preparation(p).of(total, scale); l.Pct >= 100*preparationMin {
			keep(l)
		}
		for _, l := range f.repeated(p, cfg) {
			keep(l.of(total, scale))
		}
	}
	slices.SortStableFunc(out, func(a, b Loss) int {
		return cmp.Or(cmp.Compare(b.CostMicros, a.CostMicros), cmp.Compare(b.RunnerS, a.RunnerS))
	})
	return out[:min(len(out), maxLosses)]
}

func (f Flow) superseded(p cost.Prices) Loss {
	l := f.loss(LossSuperseded)
	next := map[string]time.Time{}
	for _, r := range f.Runs {
		if r.Branch == "" || r.Branch == f.Default {
			continue
		}
		key := r.Event + "\x00" + r.Branch
		newer, ok := next[key]
		next[key] = r.CreatedAt
		if !ok || r.Conclusion == model.ConclusionCancelled || r.CompletedAt == nil || !newer.Before(*r.CompletedAt) {
			continue
		}
		jobs, seconds, micros := after(r, newer, p)
		if seconds <= 0 {
			continue
		}
		l.hit(r)
		l.Jobs += jobs
		l.RunnerS += seconds
		l.CostMicros += micros
	}
	return l
}

func after(r model.Run, cut time.Time, p cost.Prices) (jobs int, seconds float64, micros int64) {
	for _, j := range r.Executions() {
		if !finished(j) || !j.CompletedAt.After(cut) {
			continue
		}
		jobs++
		full := p.Charge(j, time.Time{}).CostMicros
		if !j.StartedAt.Before(cut) {
			seconds += detect.JobDurationS(j, time.Time{})
			micros += full
			continue
		}
		seconds += j.CompletedAt.Sub(cut).Seconds()
		stopped := j
		stopped.CompletedAt = &cut
		micros += full - p.Charge(stopped, time.Time{}).CostMicros
	}
	return jobs, seconds, micros
}

func (f Flow) retried(p cost.Prices) Loss {
	l := f.loss(LossRetries)
	for _, r := range f.Runs {
		again, redone := 0, cost.Again(r)
		for _, j := range r.Executions() {
			if finished(j) && redone[j.ID] {
				again++
				l.RunnerS += detect.JobDurationS(j, time.Time{})
				l.CostMicros += p.Charge(j, time.Time{}).CostMicros
			}
		}
		if again > 0 {
			l.hit(r)
			l.Jobs += again
		}
	}
	return l
}

func (f Flow) documentation(docs map[string]bool, p cost.Prices) Loss {
	l := f.loss(LossDocs)
	for _, r := range f.Runs {
		if !strings.HasPrefix(r.Event, "pull_request") || !docs[r.Branch] {
			continue
		}
		l.hit(r)
		for _, j := range r.Executions() {
			if finished(j) {
				l.Jobs++
				l.RunnerS += detect.JobDurationS(j, time.Time{})
				l.CostMicros += p.Charge(j, time.Time{}).CostMicros
			}
		}
	}
	return l
}

func preparing(kind, name string) bool {
	switch kind {
	case detect.KindSetup, detect.KindCheckout, detect.KindCache, detect.KindInstall:
		return true
	}
	return strings.EqualFold(strings.TrimSpace(name), "set up job")
}

func (f Flow) preparation(p cost.Prices) Loss {
	l := f.loss(LossPreparation)
	for _, r := range f.Runs {
		had := false
		for _, j := range r.Executions() {
			if !finished(j) {
				continue
			}
			span := detect.JobDurationS(j, time.Time{})
			prep := 0.0
			for _, s := range j.Steps {
				if preparing(detect.StepKind(s.Name), s.Name) {
					prep += detect.StepDurationS(s, time.Time{})
				}
			}
			prep = math.Min(prep, span)
			if prep > 0 {
				had = true
				l.Jobs++
				l.RunnerS += prep
				l.CostMicros += share(p.Charge(j, time.Time{}).CostMicros, prep, span)
			}
		}
		if had {
			l.hit(r)
		}
	}
	return l
}

func detectorOf(id string) model.Detector {
	for _, d := range detect.All() {
		if d.ID() == id {
			return d
		}
	}
	return nil
}

func (f Flow) repeated(p cost.Prices, cfg model.Config) []Loss {
	d := detectorOf(repeatedID)
	byTarget := map[string]*Loss{}
	var order []string
	for _, r := range f.Runs {
		if r.CompletedAt == nil {
			continue
		}
		hit := map[string]bool{}
		for _, a := range r.Attempts() {
			for _, found := range d.Detect(model.Input{Run: a, Config: cfg, Now: *r.CompletedAt}) {
				l := byTarget[found.Target]
				if l == nil {
					seed := f.loss(LossRepeated)
					seed.Step, seed.Detector = found.Untrusted["step"], repeatedID
					l = &seed
					byTarget[found.Target] = l
					order = append(order, found.Target)
				}
				if !hit[found.Target] {
					hit[found.Target] = true
					l.hit(r)
				}
				l.Jobs += int(found.Evidence["jobs"].V)
				if found.Savings.Seconds != nil {
					l.RunnerS += *found.Savings.Seconds
					l.CostMicros += priceOfStep(a, *found.Savings.Seconds, p)
				}
			}
		}
	}
	out := make([]Loss, 0, len(order))
	for _, t := range order {
		out = append(out, *byTarget[t])
	}
	return out
}

func priceOfStep(r model.Run, s float64, p cost.Prices) int64 {
	var micros int64
	span := 0.0
	for _, j := range r.Ran() {
		if finished(j) {
			micros += p.Charge(j, time.Time{}).CostMicros
			span += detect.JobDurationS(j, time.Time{})
		}
	}
	return share(micros, s, span)
}

var docsNames = []string{"license", "licence", "changelog", "authors", "contributing", "code_of_conduct", "security", "notice", "codeowners"}

// Documentation reports whether every one of the paths is documentation: prose such as Markdown, anything under a docs folder, and the licence and other notices of a repository.
func Documentation(paths []string) bool {
	return len(paths) > 0 && !slices.ContainsFunc(paths, func(p string) bool { return !proseFile(p) })
}

func proseFile(file string) bool {
	file = strings.ToLower(path.Clean(strings.ReplaceAll(file, "\\", "/")))
	if strings.HasPrefix(file, "docs/") || strings.HasPrefix(file, "doc/") {
		return true
	}
	ext := path.Ext(file)
	switch ext {
	case ".md", ".mdx", ".rst", ".adoc":
		return true
	case "", ".txt":
		return slices.Contains(docsNames, strings.TrimSuffix(path.Base(file), ext))
	}
	return false
}
