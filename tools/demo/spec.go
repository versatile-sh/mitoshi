package main

import (
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type stepSpec struct {
	name string
	s    float64
}

type jobSpec struct {
	id      string
	name    string
	group   string
	index   int
	labels  []string
	needs   []string
	steps   []stepSpec
	timeout int
	cores   int
	cpu     float64
	mem     float64
	waits   float64
	always  []string
	gate    string
	cold    []stepSpec
}

type workflowSpec struct {
	name   string
	number int
	on     string
	jobs   []jobSpec
	drift  func(daysAgo float64) float64
	text   string
	log    func(model.Run, model.Job, jobSpec, *causeSpec) string
}

type causeSpec struct {
	id     string
	job    string
	step   string
	on     string
	from   float64
	to     float64
	rate   float64
	flaky  bool
	main   []int
	nights []float64
	ends   string
	log    []string

	browser *brokenTest
}

type prSpec struct {
	number    int
	title     string
	author    string
	branch    string
	state     string
	draft     bool
	review    string
	merge     string
	reviewers []string
	approved  []string
	opened    float64
	updated   float64
	pushed    float64
	pushes    int
	fails     string
	sha       string
	labels    []string
	exact     bool
	subjects  []string
	body      string
	patches   []patch
	stuck     string
	beside    []besideRun
}

type besideRun struct {
	workflow   string
	id         int64
	number     int
	conclusion model.Conclusion
	earlier    int
	lasted     int
}

type mergeSpec struct {
	number int
	title  string
	author string
	branch string
	merged float64
	pushes int
}

type repoSpec struct {
	name      string
	workflows []workflowSpec
	causes    []causeSpec
	prs       []prSpec
	merges    []mergeSpec
	closed    []prSpec
	tried     map[int]string
	ids       map[string]int64
	nightly   []float64
	releases  []float64
}

const owner = "versatile-sh/"

var (
	now   = time.Date(2026, 12, 18, 15, 57, 40, 0, time.UTC)
	start = now.Add(-14 * 24 * time.Hour)
)

func ago(hours float64) time.Time {
	return now.Add(-time.Duration(hours * float64(time.Hour))).Truncate(time.Second)
}

func steady(float64) float64 { return 1 }

func rampSince(day, factor float64) func(float64) float64 {
	return func(daysAgo float64) float64 {
		if daysAgo > day {
			return 1
		}
		return factor
	}
}

func job(name string, s float64, steps ...stepSpec) jobSpec {
	all := []stepSpec{{"Set up job", 2}, {"Run actions/checkout@v5", 4}}
	all = append(all, steps...)
	if s > 0 {
		all = append(all, stepSpec{"Run " + name, s})
	}
	all = append(all, stepSpec{"Post Run actions/checkout@v5", 1}, stepSpec{"Complete job", 0})
	return jobSpec{name: name, labels: []string{"ubuntu-latest"}, steps: all}
}

func (j jobSpec) base() string {
	name, _, _ := strings.Cut(j.name, " (")
	return name
}

func (j jobSpec) waitsFor(name string) bool {
	return slices.ContainsFunc(j.needs, func(need string) bool { return name == need || strings.HasPrefix(name, need+" (") })
}

func (j jobSpec) needing(names ...string) jobSpec {
	j.needs = names
	return j
}

func (j jobSpec) at(labels ...string) jobSpec {
	j.labels = labels
	return j
}

func (j jobSpec) limited(minutes int) jobSpec {
	j.timeout = minutes
	return j
}

func (j jobSpec) sampled(cores int, cpu, mem float64) jobSpec {
	j.cores, j.cpu, j.mem = cores, cpu, mem
	return j
}

func (j jobSpec) saving(restore string, save float64, slower ...stepSpec) jobSpec {
	after := slices.IndexFunc(j.steps, func(s stepSpec) bool { return strings.HasPrefix(s.name, "Post ") })
	j.steps = slices.Insert(slices.Clone(j.steps), after, stepSpec{"Post " + restore, 0})
	j.cold = append(slower, stepSpec{restore, 2}, stepSpec{"Post " + restore, save})
	return j
}

type missSpec struct {
	job  string
	on   string
	step string
	s    float64
}

func missing(all []jobSpec, misses ...missSpec) []jobSpec {
	out := slices.Clone(all)
	for i := range out {
		for _, m := range misses {
			if out[i].base() != m.job || m.on != "" && !slices.Contains(out[i].labels, m.on) {
				continue
			}
			for _, s := range out[i].steps {
				if strings.HasPrefix(s.name, m.step+"@") {
					out[i].cold = append(out[i].cold, stepSpec{s.name, m.s})
				}
			}
		}
	}
	return out
}

func (j jobSpec) withoutCache() jobSpec {
	j.steps = slices.Clone(j.steps)
	for i, s := range j.steps {
		if at := slices.IndexFunc(j.cold, func(c stepSpec) bool { return c.name == s.name }); at >= 0 {
			j.steps[i] = j.cold[at]
		}
	}
	return j
}

func (j jobSpec) matrix(members []string, scale []float64, heavy string) []jobSpec {
	out := make([]jobSpec, len(members))
	for i, m := range members {
		n := j
		n.name = j.name + " (" + m + ")"
		n.group, n.index = model.PartOf(n.name)
		n.steps = make([]stepSpec, len(j.steps))
		copy(n.steps, j.steps)
		for k := range n.steps {
			if n.steps[k].name == heavy {
				n.steps[k].s *= scale[i%len(scale)]
			}
		}
		out[i] = n
	}
	return out
}

func jobs(groups ...any) []jobSpec {
	var out []jobSpec
	for _, g := range groups {
		switch v := g.(type) {
		case jobSpec:
			out = append(out, v)
		case []jobSpec:
			out = append(out, v...)
		}
	}
	return out
}

func node(install float64) []stepSpec {
	return []stepSpec{{"Run actions/setup-node@v6", 9}, {"Run npm ci", install}}
}

func golang(setup float64) []stepSpec {
	return []stepSpec{{"Run actions/setup-go@v6", setup}}
}

func with(base []stepSpec, more ...stepSpec) []stepSpec {
	out := make([]stepSpec, 0, len(base)+len(more))
	return append(append(out, base...), more...)
}
