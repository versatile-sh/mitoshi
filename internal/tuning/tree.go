package tuning

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	treeFlows = 12
	treeJobs  = 10
	treeSteps = 12
	restMinS  = 1
)

// RestLabel names the node that adds up the small ones, and GapLabel the time of a job outside of its steps.
const (
	RestLabel = "Everything else"
	GapLabel  = "Between steps"
)

// Node is a workflow, a job or a step in the map of machine time. N is how many runs, jobs or steps ran, MedianS the median of one, and Kind the kind of a step.
// Kinds is the time of a workflow by kind of step, those of its small steps included.
type Node struct {
	Label      string  `json:"label"`
	Repo       string  `json:"repo,omitempty"`
	Kind       string  `json:"kind,omitempty"`
	RunnerS    float64 `json:"runner_s"`
	CostMicros int64   `json:"cost_micros"`
	N          int     `json:"n"`
	MedianS    float64 `json:"median_s"`
	Rest       bool    `json:"rest,omitempty"`
	Kinds      []Share `json:"kinds,omitempty"`
	Children   []Node  `json:"children,omitempty"`
}

// Share is the machine time of one kind of step.
type Share struct {
	Kind    string  `json:"kind"`
	RunnerS float64 `json:"runner_s"`
	Pct     float64 `json:"pct"`
}

// TimeMap is where the machine time of the window went: by workflow, job and step, and by kind of step.
// Only the Analysed of its Runs were read; each workflow is as large as if the others had been like them.
type TimeMap struct {
	RunnerS    float64 `json:"runner_s"`
	CostMicros int64   `json:"cost_micros"`
	Jobs       int     `json:"jobs"`
	Runs       int     `json:"runs"`
	Analysed   int     `json:"analysed"`
	Workflows  []Node  `json:"workflows"`
	Kinds      []Share `json:"kinds"`
}

type branch struct {
	node  Node
	spans []float64
	kids  map[string]*branch
}

func (b *branch) child(key string, seed Node) *branch {
	if b.kids == nil {
		b.kids = map[string]*branch{}
	}
	c := b.kids[key]
	if c == nil {
		c = &branch{node: seed}
		b.kids[key] = c
	}
	return c
}

func (b *branch) add(s float64, micros int64) {
	b.node.RunnerS += s
	b.node.CostMicros += micros
	b.node.N++
	b.spans = append(b.spans, s)
}

func (b *branch) build(scale float64, caps ...int) Node {
	out := b.node
	out.MedianS = detect.Median(b.spans)
	out.RunnerS *= scale
	out.CostMicros = int64(math.Round(float64(out.CostMicros) * scale))
	out.N = int(math.Round(float64(out.N) * scale))
	if len(caps) == 0 || len(b.kids) == 0 {
		return out
	}
	kids := make([]Node, 0, len(b.kids))
	for _, k := range b.kids {
		kids = append(kids, k.build(scale, caps[1:]...))
	}
	out.Children = capNodes(kids, caps[0])
	return out
}

func capNodes(nodes []Node, most int) []Node {
	slices.SortFunc(nodes, func(a, b Node) int {
		return cmp.Or(cmp.Compare(b.RunnerS, a.RunnerS), strings.Compare(a.Repo, b.Repo), strings.Compare(a.Label, b.Label))
	})
	if len(nodes) <= most {
		return nodes
	}
	rest, kinds := Node{Label: RestLabel, Kind: detect.KindOther, Rest: true}, map[string]float64{}
	for _, n := range nodes[most-1:] {
		rest.RunnerS += n.RunnerS
		rest.CostMicros += n.CostMicros
		rest.N += n.N
		for _, k := range n.Kinds {
			kinds[k.Kind] += k.RunnerS
		}
	}
	rest.Kinds = shares(kinds, rest.RunnerS)
	return append(nodes[:most-1:most-1], rest)
}

func shares(kinds map[string]float64, whole float64) []Share {
	var out []Share
	for k, s := range kinds {
		out = append(out, Share{Kind: k, RunnerS: s, Pct: round1(100 * s / math.Max(1, whole))})
	}
	slices.SortFunc(out, func(a, b Share) int {
		return cmp.Or(cmp.Compare(b.RunnerS, a.RunnerS), strings.Compare(a.Kind, b.Kind))
	})
	return out
}

func finished(j model.Job) bool {
	return !j.Kept && j.StartedAt != nil && j.CompletedAt != nil && !j.CompletedAt.Before(*j.StartedAt) && j.Conclusion != model.ConclusionSkipped
}

// MapTime adds up the machine time of the jobs of the workflows, matrix expansions merged, and prices it at p.
func MapTime(flows []Flow, p cost.Prices) TimeMap {
	kinds := map[string]float64{}
	out := TimeMap{Workflows: []Node{}, Kinds: []Share{}}
	var nodes []Node
	for _, f := range flows {
		tree := &branch{node: Node{Label: f.Workflow, Repo: f.Repo}}
		scale, own := f.scale(), map[string]float64{}
		for _, r := range f.Runs {
			tree.run(r, p, scale, own)
		}
		out.Runs += max(f.Rate.Runs, len(f.Runs))
		out.Analysed += len(f.Runs)
		if tree.node.N == 0 {
			continue
		}
		n := tree.build(scale, treeJobs, treeSteps)
		n.Kinds = shares(own, n.RunnerS)
		for k, s := range own {
			kinds[k] += s
		}
		out.RunnerS += n.RunnerS
		out.CostMicros += n.CostMicros
		for _, j := range n.Children {
			out.Jobs += j.N
		}
		nodes = append(nodes, n)
	}
	if len(nodes) == 0 {
		return out
	}
	out.Workflows, out.Kinds = capNodes(nodes, treeFlows), shares(kinds, out.RunnerS)
	return out
}

func (b *branch) run(r model.Run, p cost.Prices, scale float64, kinds map[string]float64) {
	total, micros := 0.0, int64(0)
	for _, j := range r.Executions() {
		if !finished(j) {
			continue
		}
		span := detect.JobDurationS(j, time.Time{})
		charge := p.Charge(j, time.Time{}).CostMicros
		total += span
		micros += charge
		job := b.child(model.JobKey(j), Node{Label: model.JobKey(j)})
		job.add(span, charge)
		left := span
		for _, s := range j.Steps {
			d := math.Min(detect.StepDurationS(s, time.Time{}), left)
			if d <= 0 {
				continue
			}
			left -= d
			kind := detect.StepKind(s.Name)
			kinds[kind] += d * scale
			job.child(s.Name, Node{Label: s.Name, Kind: kind}).add(d, share(charge, d, span))
		}
		if left >= restMinS {
			kinds[detect.KindOther] += left * scale
			job.child("\x00gap", Node{Label: GapLabel, Kind: detect.KindOther}).add(left, share(charge, left, span))
		}
	}
	if total > 0 {
		b.add(total, micros)
	}
}

func share(micros int64, part, whole float64) int64 {
	if whole <= 0 {
		return 0
	}
	return int64(math.Round(float64(micros) * part / whole))
}
