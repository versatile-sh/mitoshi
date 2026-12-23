package main

import (
	"cmp"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	past     = 14 * 24 * time.Hour
	shifts   = 2
	idShift  = 100_000_000
	prShift  = 40
	againOf  = 13
	ownStart = 9
	missOf   = 6
	hitShare = 0.28
	skipOne  = 9
)

var (
	now        = time.Date(2026, 12, 18, 15, 57, 40, 0, time.UTC)
	errUnknown = errors.New("demotuning: unknown run")
	mergeTitle = regexp.MustCompile(`^(.*) \(#(\d+)\)$`)
	pools      = map[string]int{large: 5, macos: 3, bench: 1}
)

type world struct {
	names []string
	specs []flowSpec
	flows map[string]flowSpec
	runs  map[string][]model.Run
	byID  map[int64]model.Run
	level map[string][]float64
	full  model.RunView
	shown bool
}

func rngOf(parts ...string) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(strings.Join(parts, "\x00")))
	return rand.New(rand.NewPCG(h.Sum64(), 395))
}

func hexOf(parts ...string) string {
	sum := sha1.Sum([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

func seconds(v float64) time.Duration { return time.Duration(v * float64(time.Second)) }

func newWorld(lists map[string][]model.RunSummary, order []string, full model.RunView, told flowSpec) *world {
	w := &world{flows: map[string]flowSpec{}, runs: map[string][]model.Run{}, byID: map[int64]model.Run{}, level: map[string][]float64{}, full: full}
	w.specs = append(flows(), told, flowSpec{repo: rootRepo, name: "ci", since: 3, factor: 1.12, jobs: jobsOf(full)})
	for _, f := range w.specs {
		w.flows[f.repo+"/"+f.name] = f
	}
	var all []model.Run
	for _, name := range order {
		w.names = append(w.names, owner+name)
		for _, s := range lists[name] {
			if s.Conclusion == model.ConclusionSuccess {
				k := levelKey(s)
				w.level[k] = append(w.level[k], s.DurationS/w.flows[name+"/"+s.Workflow].drift(s.CreatedAt))
				slices.Sort(w.level[k])
			}
		}
		for _, s := range lists[name] {
			for k := range shifts + 1 {
				if r, ok := w.shifted(name, s, k); ok {
					all = append(all, r)
				}
			}
		}
	}
	slices.SortFunc(all, func(a, b model.Run) int { return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID)) })
	free := map[string][]time.Time{}
	for _, r := range all {
		if r.Status == model.StatusCompleted {
			w.work(&r, free)
		}
		w.runs[r.Repo] = append(w.runs[r.Repo], r)
		w.byID[r.ID] = r
	}
	for _, runs := range w.runs {
		slices.Reverse(runs)
	}
	return w
}

func levelKey(s model.RunSummary) string { return s.Repo + "/" + s.Workflow + "/" + s.Event }

func (w *world) shifted(name string, s model.RunSummary, k int) (model.Run, bool) {
	r := model.Run{
		RunRef: s.RunRef, Number: s.Number, Workflow: s.Workflow, WorkflowPath: ".github/workflows/" + s.Workflow + ".yml", Event: s.Event, Branch: s.Branch, SHA: s.SHA,
		Title: s.Title, Actor: s.Actor, URL: s.URL, Status: s.Status, Conclusion: s.Conclusion, CreatedAt: s.CreatedAt,
	}
	if s.Status == model.StatusCompleted {
		done := s.CreatedAt.Add(seconds(s.DurationS))
		r.StartedAt, r.CompletedAt, r.UpdatedAt = &r.CreatedAt, &done, done
	}
	if s.Conclusion == model.ConclusionSuccess && s.Event == "pull_request" && s.ID%againOf == 0 {
		r.Attempt = 2
	}
	if k == 0 {
		return r, true
	}
	if s.Status != model.StatusCompleted || now.Sub(s.CreatedAt) > past || (s.ID+int64(k))%skipOne == 0 {
		return r, false
	}
	r.ID -= idShift * int64(k)
	r.Number -= 60 * k
	r.SHA = hexOf(name, s.SHA, strconv.Itoa(k))
	r.URL = "https://github.com/" + r.Repo + "/actions/runs/" + strconv.FormatInt(r.ID, 10)
	r.CreatedAt = s.CreatedAt.Add(-past * time.Duration(k))
	usual := s.DurationS
	if level := w.level[levelKey(s)]; s.Conclusion == model.ConclusionSuccess && len(level) > 0 {
		usual = level[len(level)/2]
	}
	done := r.CreatedAt.Add(seconds(usual * (0.95 + 0.1*rngOf(r.SHA).Float64())))
	r.StartedAt, r.CompletedAt = &r.CreatedAt, &done
	if m := mergeTitle.FindStringSubmatch(s.Title); m != nil {
		n, _ := strconv.Atoi(m[2])
		r.Title = m[1] + " (#" + strconv.Itoa(n-prShift*k) + ")"
	}
	return r, true
}

type placed struct {
	spec jobSpec
	name string
	part int
	from float64
	wait float64
	s    []float64
	bad  int
	skip bool
}

func (p placed) end() float64 {
	t := p.from + p.wait
	for _, s := range p.s {
		t += s
	}
	return t
}

func (f flowSpec) drift(at time.Time) float64 {
	if f.factor > 0 && now.Sub(at).Hours()/24 <= f.since {
		return f.factor
	}
	return 1
}

func (f flowSpec) legs(r model.Run) []placed {
	rng := rngOf(r.Repo, strconv.FormatInt(r.ID, 10))
	all := f.drift(r.CreatedAt) * (0.97 + 0.06*rng.Float64())
	hit := rng.IntN(missOf) >= max(1, f.misses)
	var out []placed
	for _, spec := range f.jobs {
		for i := range max(1, len(spec.parts)) {
			p := placed{spec: spec, name: spec.called(), part: i, wait: float64(ownStart+rng.IntN(8)) * startOf(spec.labels), bad: -1}
			if spec.parts != nil {
				p.name += " (" + spec.parts[i] + ")"
			}
			if len(spec.parts) == 3 && spec.parts[0] == linux {
				p.spec.labels = []string{spec.parts[i]}
			}
			heavy := 0
			for k, s := range spec.steps {
				if s.s > spec.steps[heavy].s {
					heavy = k
				}
			}
			for k, s := range spec.steps {
				v := s.s * (0.95 + 0.1*rng.Float64())
				if k == heavy {
					v *= all
					if spec.scale != nil {
						v *= spec.scale[i%len(spec.scale)]
					}
				}
				if f.misses > 0 && hit && spec.keeps(s) {
					v *= hitShare
				}
				p.s = append(p.s, v)
			}
			if !hit && cacheStep(spec) >= 0 {
				p.spec.steps = append(slices.Clone(spec.steps), stepSpec{"Post " + spec.steps[cacheStep(spec)].name, 31})
				p.s = append(p.s, 31+6*rng.Float64())
				p.s[cacheStep(spec)] = 3
			}
			out = append(out, p)
		}
	}
	return out
}

func startOf(labels []string) float64 {
	return map[string]float64{linux: 0.8, large: 2.2, macos: 3, windows: 1.4}[labels[0]] + 0.2
}

func (j jobSpec) keeps(s stepSpec) bool {
	return s.name == "Run npm ci" || s.name == "Install packages" && j.needs != nil
}

func cacheStep(j jobSpec) int {
	return slices.IndexFunc(j.steps, func(s stepSpec) bool { return strings.HasPrefix(s.name, "Restore the ") })
}

func place(legs []placed) float64 {
	ends, skipped, wall := map[string]float64{}, map[string]bool{}, 0.0
	for i := range legs {
		p := &legs[i]
		p.from, p.skip = 2, false
		for _, n := range p.spec.needs {
			p.from = max(p.from, ends[n]+3)
			p.skip = p.skip || skipped[n]
		}
		if p.skip {
			skipped[p.spec.called()] = true
			continue
		}
		if p.bad >= 0 {
			skipped[p.spec.called()] = true
		}
		ends[p.spec.called()] = max(ends[p.spec.called()], p.end())
		wall = max(wall, p.end())
	}
	return wall
}

func breakAt(legs []placed, k int) []placed {
	out := slices.Clone(legs)
	p := &out[k]
	heavy := 0
	for i, s := range p.s {
		if s > p.s[heavy] {
			heavy = i
		}
	}
	p.bad, p.s = heavy, append(slices.Clone(p.s[:heavy]), p.s[heavy]*0.6)
	return out
}

func (w *world) work(r *model.Run, free map[string][]time.Time) {
	name := strings.TrimPrefix(r.Repo, owner)
	legs := w.flows[name+"/"+r.Workflow].legs(*r)
	if len(legs) == 0 {
		return
	}
	target := r.CompletedAt.Sub(r.CreatedAt).Seconds()
	if r.Conclusion != model.ConclusionSuccess {
		best, off := 0, math.Inf(1)
		for k := range legs {
			if d := math.Abs(place(breakAt(legs, k)) - target); d < off {
				best, off = k, d
			}
		}
		legs = breakAt(legs, best)
	}
	w.queue(r, legs, free)
	k := min(1.5, max(0.7, target/place(legs)))
	for i := range legs {
		for j := range legs[i].s {
			legs[i].s[j] *= k
		}
	}
	done := r.CreatedAt.Add(seconds(place(legs)))
	r.CompletedAt, r.UpdatedAt = &done, done
	for i, p := range legs {
		r.Jobs = append(r.Jobs, p.job(*r, i))
	}
}

func (w *world) queue(r *model.Run, legs []placed, free map[string][]time.Time) {
	for i := range legs {
		p := &legs[i]
		label := p.spec.labels[len(p.spec.labels)-1]
		size := pools[label]
		if size == 0 {
			continue
		}
		place(legs)
		if p.skip {
			continue
		}
		if free[label] == nil {
			free[label] = make([]time.Time, size)
		}
		first := slices.IndexFunc(free[label], func(t time.Time) bool { return t.Equal(slices.MinFunc(free[label], time.Time.Compare)) })
		ready := r.CreatedAt.Add(seconds(p.from))
		if late := free[label][first].Sub(ready).Seconds(); late > 0 {
			p.wait += late
		}
		free[label][first] = r.CreatedAt.Add(seconds(p.end()))
	}
}

func (p placed) job(r model.Run, i int) model.Job {
	at := r.CreatedAt.Add(seconds(p.from)).Truncate(time.Second)
	j := model.Job{ID: r.ID*100 + int64(i), Name: p.name, Labels: p.spec.labels, OS: osOf(p.spec.labels), Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: at, Needs: p.spec.needs}
	if p.spec.parts != nil {
		j.Group, j.Index = p.spec.id, p.part
	}
	if p.skip {
		j.Conclusion = model.ConclusionSkipped
		j.CompletedAt = &at
		return j
	}
	began := at.Add(seconds(p.wait)).Truncate(time.Second)
	t := began
	for k, s := range p.s {
		from, to := t, t.Add(seconds(s)).Truncate(time.Second)
		step := model.Step{Number: k + 1, Name: p.spec.steps[k].name, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: &from, CompletedAt: &to}
		if k == p.bad {
			step.Conclusion, j.Conclusion = r.Conclusion, r.Conclusion
		}
		j.Steps = append(j.Steps, step)
		t = to
	}
	j.StartedAt, j.CompletedAt = &began, &t
	return j
}

func osOf(labels []string) string {
	switch {
	case slices.Contains(labels, macos):
		return "macos"
	case slices.Contains(labels, windows):
		return "windows"
	}
	return "linux"
}

func (w *world) facts(repo string) model.DeliveryFacts {
	out := model.DeliveryFacts{DefaultBranch: "main"}
	runs := w.runs[repo]
	merged := map[string]bool{}
	for _, r := range runs {
		m := mergeTitle.FindStringSubmatch(r.Title)
		if m == nil || r.Event != "push" || r.Workflow == "release" || r.Workflow == "lint" || merged[m[2]] {
			continue
		}
		merged[m[2]] = true
		n, _ := strconv.Atoi(m[2])
		rng := rngOf(repo, r.SHA)
		began := r.CreatedAt.Add(-seconds(3600 * (3 + 40*rng.Float64())))
		pull := model.MergedPull{Number: n, Title: m[1], Author: r.Actor, URL: "https://github.com/" + repo + "/pull/" + m[2], Base: "main", MergeSHA: r.SHA, MergedAt: r.CreatedAt.Add(-5 * time.Second), Files: []string{"src/index.ts"}, FileCount: 4}
		for _, o := range runs {
			if o.Event == "pull_request" && o.Title == m[1] && o.CreatedAt.Before(r.CreatedAt) && r.CreatedAt.Sub(o.CreatedAt) < past {
				pull.Head = o.Branch
				if t := o.CreatedAt.Add(-35 * time.Minute); t.Before(began) {
					began = t
				}
			}
		}
		if strings.HasPrefix(pull.Head, "docs/") {
			pull.Files = []string{"docs/guide.md"}
			pull.FileCount = 1
		}
		pull.CreatedAt, pull.FirstCommitAt = began.Add(20*time.Minute), &began
		out.Pulls = append(out.Pulls, pull)
		if d, ok := deployOf(repo, r, rng); ok {
			out.Deployments = append(out.Deployments, d)
		}
	}
	return out
}

func deployOf(repo string, r model.Run, rng *rand.Rand) (model.Deployment, bool) {
	env := map[string]string{owner + shop: "production", owner + "docs-site": "github-pages"}[repo]
	if env == "" || r.Conclusion != model.ConclusionSuccess || r.CompletedAt == nil {
		return model.Deployment{}, false
	}
	at := r.CompletedAt.Add(40 * time.Second)
	state := "success"
	if env == "production" && rng.IntN(5) == 0 {
		state = "failure"
	}
	return model.Deployment{
		ID: r.ID / 7, Environment: env, SHA: r.SHA, Ref: "main", URL: "https://github.com/" + repo + "/deployments", CreatedAt: at,
		States: []model.DeployState{{State: "in_progress", At: at.Add(6 * time.Second)}, {State: state, At: at.Add(seconds(70 + 120*rng.Float64()))}},
	}, true
}

func (w *world) Samples(_ context.Context, run model.Run) (map[int64][]model.Sample, error) {
	r, ok := w.byID[run.ID]
	if !ok {
		return nil, errUnknown
	}
	out := map[int64][]model.Sample{}
	for _, j := range r.Jobs {
		if j.StartedAt == nil {
			continue
		}
		name, _, _ := strings.Cut(j.Name, " (")
		flow := w.flows[strings.TrimPrefix(r.Repo, owner)+"/"+r.Workflow]
		at := slices.IndexFunc(flow.jobs, func(s jobSpec) bool { return s.called() == name && s.cores > 0 })
		if at < 0 {
			continue
		}
		spec, rng := flow.jobs[at], rngOf(strconv.FormatInt(j.ID, 10))
		total := uint64(spec.cores) * 4 << 30
		for t := *j.StartedAt; t.Before(*j.CompletedAt); t = t.Add(10 * time.Second) {
			cpu, mem := 9+4*rng.Float64(), 22.0
			for _, s := range j.Steps {
				if !t.Before(*s.StartedAt) && t.Before(*s.CompletedAt) && s.CompletedAt.Sub(*s.StartedAt) > time.Minute {
					cpu, mem = spec.cpu+5*rng.NormFloat64(), spec.mem+2*rng.NormFloat64()
				}
			}
			cpu, mem = max(1, min(100, cpu)), max(8, min(99, mem))
			used := uint64(mem / 100 * float64(total))
			out[j.ID] = append(out[j.ID], model.Sample{JobID: j.ID, Seq: int64(len(out[j.ID]) + 1), T: t, Cores: spec.cores, CPUPct: cpu, MemTotal: total, MemUsed: used, MemAvailable: total - used, PSICPU: max(0, cpu-82), PSIMemory: max(0, mem-91)})
		}
	}
	return out, nil
}

func (w *world) WorkflowJobs(_ context.Context, run model.Run) ([]model.WorkflowJob, error) {
	flow, ok := w.flows[strings.TrimPrefix(run.Repo, owner)+"/"+strings.TrimSuffix(path.Base(run.WorkflowPath), ".yml")]
	if !ok {
		return nil, errUnknown
	}
	ids := map[string]string{}
	for _, j := range flow.jobs {
		ids[j.called()] = j.id
	}
	var out []model.WorkflowJob
	for _, j := range flow.jobs {
		if slices.ContainsFunc(out, func(o model.WorkflowJob) bool { return o.ID == j.id }) {
			continue
		}
		one := model.WorkflowJob{ID: j.id, Name: j.called()}
		for _, need := range j.needs {
			one.Needs = append(one.Needs, ids[need])
		}
		out = append(out, one)
	}
	return out, nil
}
