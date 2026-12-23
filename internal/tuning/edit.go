package tuning

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/detect"
)

// Kinds of change a model can try.
const (
	EditCache  = "cache"
	EditDrop   = "drop"
	EditSplit  = "split"
	EditMerge  = "merge"
	EditUndep  = "undep"
	EditShards = "shards"
	EditRunner = "runner"
)

const (
	// MaxEdits is the most changes one question may carry.
	MaxEdits = 32
	// MaxShards is the most machines a job can be split over.
	MaxShards    = 64
	maxEditBytes = 1024
	evenSkew     = 1.1
)

var editOrder = []string{EditCache, EditDrop, EditSplit, EditMerge, EditUndep, EditShards, EditRunner}

// Edit is one change to a workflow. Arg is the step, the dependency, the job to merge into or the runner class, and N the number of shards.
type Edit struct {
	Kind string
	Job  string
	Arg  string
	N    int
}

// String is the form ParseEdit reads: the parts between colons, each escaped for an address.
func (e Edit) String() string {
	parts := []string{e.Kind, url.PathEscape(e.Job)}
	switch {
	case e.Kind == EditShards:
		parts = append(parts, strconv.Itoa(e.N))
	case e.Arg != "":
		parts = append(parts, strings.ReplaceAll(url.PathEscape(e.Arg), ":", "%3A"))
	}
	parts[1] = strings.ReplaceAll(parts[1], ":", "%3A")
	return strings.Join(parts, ":")
}

// ParseEdit reads one change such as shards:test:6, runner:build:linux-8-cores, cache:build, undep:e2e:lint, drop:test:Lint, split:test:Lint or merge:lint:build.
func ParseEdit(text string) (Edit, error) {
	if len(text) > maxEditBytes {
		return Edit{}, errors.New("a change is longer than 1024 characters")
	}
	parts := strings.Split(text, ":")
	for i, p := range parts {
		v, err := url.PathUnescape(p)
		if err != nil {
			return Edit{}, errors.New("a change has a broken escape")
		}
		parts[i] = v
	}
	e := Edit{Kind: parts[0]}
	want := 3
	if e.Kind == EditCache {
		want = 2
	}
	if !slices.Contains(editOrder, e.Kind) || len(parts) != want || slices.Contains(parts, "") {
		return Edit{}, errors.New("a change must be one of shards:JOB:N, runner:JOB:CLASS, cache:JOB, undep:JOB:NEED, drop:JOB:STEP, split:JOB:STEP or merge:JOB:INTO")
	}
	e.Job = parts[1]
	if e.Kind == EditCache {
		return e, nil
	}
	e.Arg = parts[2]
	if e.Kind != EditShards {
		return e, nil
	}
	n, err := strconv.Atoi(e.Arg)
	if err != nil || n < 1 || n > MaxShards {
		return Edit{}, fmt.Errorf("the number of machines must be between 1 and %d", MaxShards)
	}
	return Edit{Kind: EditShards, Job: e.Job, N: n}, nil
}

// Canonical orders the changes the way they are applied and keeps the last of those that contradict each other.
func Canonical(edits []Edit) []Edit {
	single := func(e Edit) bool { return e.Kind == EditShards || e.Kind == EditRunner || e.Kind == EditMerge }
	var out []Edit
	for i, e := range edits {
		again := slices.ContainsFunc(edits[i+1:], func(o Edit) bool {
			return o == e || (single(e) && o.Kind == e.Kind && o.Job == e.Job)
		})
		if !again {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(a, b Edit) int {
		if d := slices.Index(editOrder, a.Kind) - slices.Index(editOrder, b.Kind); d != 0 {
			return d
		}
		return strings.Compare(a.Job+"\x00"+a.Arg, b.Job+"\x00"+b.Arg)
	})
	return out
}

// Apply returns the model with the changes made, and in plain words what each of them assumes; an unknown job, step or runner is an error.
func (m Model) Apply(edits []Edit) (Model, []string, error) {
	out := m.clone()
	var assumed []string
	for _, e := range Canonical(edits) {
		if out.job(e.Job) == nil {
			return Model{}, nil, fmt.Errorf("the workflow has no job %q", e.Job)
		}
		said, err := out.apply(e)
		if err != nil {
			return Model{}, nil, err
		}
		if said != "" && !slices.Contains(assumed, said) {
			assumed = append(assumed, said)
		}
	}
	jobs, ok := sorted(out.Jobs)
	if !ok {
		return Model{}, nil, errors.New("the jobs would wait for each other")
	}
	out.Jobs = jobs
	return out, assumed, nil
}

func (m *Model) apply(e Edit) (string, error) {
	j := m.job(e.Job)
	switch e.Kind {
	case EditCache:
		return j.hitCache()
	case EditDrop:
		return j.drop(e.Arg)
	case EditSplit:
		return m.split(e.Job, e.Arg)
	case EditMerge:
		return m.merge(e.Job, e.Arg)
	case EditUndep:
		return j.undep(e.Arg)
	case EditShards:
		return j.shard(e.N)
	case EditRunner:
		return j.move(e.Arg)
	}
	return "", errors.New("unknown change")
}

func cacheable(kind string) bool { return kind == detect.KindInstall || kind == detect.KindSetup }

const (
	cacheGainS     = 5
	cacheGainShare = 0.4
)

func (s Step) cacheGain() float64 {
	if gain := s.S - s.FastS; cacheable(s.Kind) && gain >= cacheGainS && gain >= cacheGainShare*s.S {
		return gain
	}
	return 0
}

// CacheGainS is the time a cache hit would save on the slowest machine of the job; 0 when the runs do not show a hit and a miss apart.
func (j Job) CacheGainS() float64 {
	gain := 0.0
	for _, s := range j.slowest().Steps {
		gain += s.cacheGain()
	}
	return gain
}

func (j *Job) hitCache() (string, error) {
	if j.CacheGainS() == 0 {
		return "", fmt.Errorf("the runs of %q do not show how long it takes with a cache", j.ID)
	}
	for i := range j.Legs {
		for k := range j.Legs[i].Steps {
			s := &j.Legs[i].Steps[k]
			s.S -= s.cacheGain()
		}
	}
	return "A cache hit makes the install and setup steps as fast as in the fastest quarter of the runs.", nil
}

func (j *Job) drop(step string) (string, error) {
	found := false
	for i := range j.Legs {
		before := len(j.Legs[i].Steps)
		j.Legs[i].Steps = slices.DeleteFunc(j.Legs[i].Steps, func(s Step) bool { return s.Name == step })
		found = found || len(j.Legs[i].Steps) < before
	}
	if !found {
		return "", fmt.Errorf("the job %q has no step %q", j.ID, step)
	}
	return "Nothing after a removed step needs what it made.", nil
}

func fixed(kind string) bool {
	switch kind {
	case detect.KindTest, detect.KindBuild, detect.KindLint:
		return false
	}
	return true
}

func (m *Model) split(id, step string) (string, error) {
	j := m.job(id)
	if len(j.Legs) != 1 {
		return "", fmt.Errorf("the job %q already runs on more than one machine", id)
	}
	leg := &j.Legs[0]
	at := slices.IndexFunc(leg.Steps, func(s Step) bool { return s.Name == step })
	if at < 0 {
		return "", fmt.Errorf("the job %q has no step %q", id, step)
	}
	moved := Leg{Class: leg.Class, WaitS: leg.WaitS, OutsideS: leg.OutsideS}
	for _, s := range leg.Steps[:at] {
		if fixed(s.Kind) {
			moved.Steps = append(moved.Steps, s)
		}
	}
	moved.Steps = append(moved.Steps, leg.Steps[at])
	leg.Steps = slices.Delete(slices.Clone(leg.Steps), at, at+1)
	next := Job{ID: id + ": " + step, Name: id + ": " + step, Needs: slices.Clone(j.Needs), Usage: j.Usage}
	moved.Name = next.Name
	next.Legs = []Leg{moved}
	for i := range m.Jobs {
		if slices.Contains(m.Jobs[i].Needs, id) {
			m.Jobs[i].Needs = append(m.Jobs[i].Needs, next.ID)
		}
	}
	m.Jobs = append(m.Jobs, next)
	return "A step moved to a job of its own repeats the checkout, setup and install before it, and needs no other step of the old job.", nil
}

func (m *Model) merge(id, into string) (string, error) {
	a, b := m.job(id), m.job(into)
	switch {
	case b == nil:
		return "", fmt.Errorf("the workflow has no job %q", into)
	case id == into:
		return "", errors.New("a job cannot be merged into itself")
	case len(a.Legs) != 1 || len(b.Legs) != 1:
		return "", errors.New("only jobs that run on one machine can be merged")
	case a.Class() != b.Class():
		return "", errors.New("only jobs on the same kind of runner can be merged")
	}
	for _, s := range a.Legs[0].Steps {
		if !fixed(s.Kind) || !slices.ContainsFunc(b.Legs[0].Steps, func(o Step) bool { return o.Name == s.Name }) {
			b.Legs[0].Steps = append(b.Legs[0].Steps, s)
		}
	}
	for _, n := range a.Needs {
		if n != into && !slices.Contains(b.Needs, n) {
			b.Needs = append(b.Needs, n)
		}
	}
	b.Needs = slices.DeleteFunc(b.Needs, func(n string) bool { return n == id })
	for i := range m.Jobs {
		j := &m.Jobs[i]
		if j.ID == into || !slices.Contains(j.Needs, id) {
			continue
		}
		j.Needs = slices.DeleteFunc(j.Needs, func(n string) bool { return n == id })
		if !slices.Contains(j.Needs, into) {
			j.Needs = append(j.Needs, into)
		}
	}
	m.Jobs = slices.DeleteFunc(m.Jobs, func(j Job) bool { return j.ID == id })
	return "Merged jobs share one checkout, setup and install, and the steps run one after the other.", nil
}

func (j *Job) undep(need string) (string, error) {
	if !slices.Contains(j.Needs, need) {
		return "", fmt.Errorf("the job %q does not wait for %q", j.ID, need)
	}
	j.Needs = slices.DeleteFunc(j.Needs, func(n string) bool { return n == need })
	return "A job that stops waiting for another one uses nothing that the other makes.", nil
}

func (j Job) divisible() string {
	kinds := map[string]float64{}
	leg := j.slowest()
	for _, s := range leg.Steps {
		kinds[s.Kind] += s.S
	}
	if kinds[detect.KindTest] > 0 {
		return detect.KindTest
	}
	if j.Sharded {
		for _, k := range []string{detect.KindBuild, detect.KindOther} {
			if 2*kinds[k] >= leg.DurationS() {
				return k
			}
		}
	}
	return ""
}

// Shardable reports whether the work of the job can be spread over another number of machines: it runs tests, and its matrix, if any, only numbers its slices.
func (j Job) Shardable() bool {
	return (j.Sharded || len(j.Legs) == 1) && j.divisible() != ""
}

func (j *Job) shard(n int) (string, error) {
	if !j.Shardable() {
		return "", fmt.Errorf("the job %q has no tests to spread, or its machines do not share one list of tests", j.ID)
	}
	if n == len(j.Legs) {
		return "", nil
	}
	kind := j.divisible()
	work := make([]float64, len(j.Legs))
	total, waits := 0.0, make([]float64, len(j.Legs))
	for i, l := range j.Legs {
		waits[i] = l.WaitS
		for _, s := range l.Steps {
			if s.Kind == kind {
				work[i] += s.S
			}
		}
		total += work[i]
	}
	skew := slices.Max(work) * float64(len(work)) / total
	said := spread(skew)
	switch {
	case n == 1:
		said = "One machine does what " + strconv.Itoa(len(work)) + " machines share today."
	case len(work) == 1:
		skew = evenSkew
		said = "The work is spread evenly, with a tenth more on the slowest machine: one machine does all of it today, so there is no split to measure."
	}
	skew = math.Min(skew, float64(n))
	base := j.slowest()
	legs := make([]Leg, n)
	for i := range legs {
		share := skew
		if i > 0 {
			share = (float64(n) - skew) / float64(n-1)
		}
		legs[i] = base.scaled(kind, total/float64(n)*share)
		legs[i].WaitS = detect.Median(waits)
		legs[i].Name = j.Name + " (" + strconv.Itoa(i+1) + ")"
	}
	if n == 1 {
		legs[0].Name = j.Name
	}
	j.Legs, j.Sharded = legs, n > 1
	return said, nil
}

func spread(skew float64) string {
	more := math.Round(100 * (skew - 1))
	if more < 1 {
		return "The work is spread evenly over the new machines, as it is today."
	}
	return "The work is spread over the new machines as it is today: the slowest one gets " + strconv.FormatFloat(more, 'f', -1, 64) + "% more than with an even split."
}

func (l Leg) scaled(kind string, to float64) Leg {
	out := l
	out.Steps = slices.Clone(l.Steps)
	have := 0.0
	for _, s := range l.Steps {
		if s.Kind == kind {
			have += s.S
		}
	}
	for i := range out.Steps {
		if out.Steps[i].Kind == kind && have > 0 {
			out.Steps[i].S *= to / have
		}
	}
	return out
}

func (j *Job) move(class string) (string, error) {
	if class == j.Class() {
		return "", nil
	}
	size, ok := sizeOf(class)
	if !ok || !slices.ContainsFunc(SizesOf(j.Class()), func(s Size) bool { return s.Class == class }) {
		return "", fmt.Errorf("the job %q cannot run on %q", j.ID, class)
	}
	for i := range j.Legs {
		j.Legs[i].Class = class
	}
	if j.Usage == nil || j.Usage.Samples < MinSamples {
		return "The processor and the memory of the job were not measured, so it keeps its time on another runner and only its price changes.", nil
	}
	factor := j.Usage.Stretch(size.Cores)
	for i := range j.Legs {
		l := &j.Legs[i]
		l.OutsideS *= factor
		for k := range l.Steps {
			l.Steps[k].S *= factor
		}
	}
	if size.Cores > j.Usage.Cores {
		return "On a larger runner only the time with a full processor gets shorter. This is the best case, in which the work uses every core.", nil
	}
	return "On a smaller runner the moments that used more cores than it has take longer in proportion.", nil
}
