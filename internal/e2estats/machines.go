package e2estats

import (
	"cmp"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	nearMoment  = 10 * time.Second
	farMoment   = time.Hour
	maxSameBase = 50
)

type specPart struct {
	totals         model.E2ETotals
	ended          time.Time
	testMS, specMS int64
	from           int
	taken          bool
}

func (p *specPart) outcome() model.E2EOutcome {
	switch t := p.totals; {
	case t.Failed > 0:
		return model.E2EFailed
	case t.Flaky != nil && *t.Flaky > 0:
		return model.E2EFlaky
	case t.Passed > 0:
		return model.E2EPassed
	case t.NotRun != nil && *t.NotRun > 0:
		return model.E2ENotRun
	}
	return model.E2ESkipped
}

func (p *specPart) unsent(spec string) model.E2EUnsentSpec {
	out := model.E2EUnsentSpec{Spec: spec, Outcome: p.outcome(), FromAttempt: p.from}
	if took := cmp.Or(p.specMS, p.testMS); took > 0 {
		out.DurationMS = &took
	}
	if !p.ended.IsZero() {
		out.At = &p.ended
	}
	return out
}

type troubled struct {
	id, spec string
	ended    time.Time
}

type machine struct {
	laneKey
	like     model.E2ETotals
	projects map[string]bool
	specs    map[string]*specPart
	names    []string
	trouble  []troubled
	jobs     map[int64]*model.E2EMachineJob
}

func zeroLike(t model.E2ETotals) model.E2ETotals {
	var out model.E2ETotals
	if t.Flaky != nil {
		out.Flaky = new(int)
	}
	if t.NotRun != nil {
		out.NotRun = new(int)
	}
	return out
}

func oneLike(t model.E2ETotals, o model.E2EOutcome) model.E2ETotals {
	out := zeroLike(t)
	out.Tests = 1
	switch {
	case o == model.E2EFailed:
		out.Failed = 1
	case o == model.E2ESkipped:
		out.Skipped = 1
	case o == model.E2EFlaky && out.Flaky != nil:
		*out.Flaky = 1
	case o == model.E2ENotRun && out.NotRun != nil:
		*out.NotRun = 1
	case o != model.E2ENotRun:
		out.Passed = 1
	}
	return out
}

func outcomeOf(attempts []model.E2EAttempt, expected string) model.E2EOutcome {
	last := attempts[len(attempts)-1].Status
	switch {
	case last == model.E2EAttemptSkipped:
		return model.E2ESkipped
	case last != cmp.Or(expected, model.E2EAttemptPassed):
		return model.E2EFailed
	case attempts[0].Status != last:
		return model.E2EFlaky
	}
	return model.E2EPassed
}

func (m *machine) part(spec string, ended time.Time) *specPart {
	p := m.specs[spec]
	if p == nil {
		p = &specPart{totals: zeroLike(m.like)}
		m.specs[spec] = p
	}
	if ended.After(p.ended) {
		p.ended = ended
	}
	return p
}

func (m *machine) add(t model.E2ETest, o model.E2EOutcome, ended time.Time, tookMS int64) {
	p := m.part(t.Spec, ended)
	addTotals(&p.totals, oneLike(m.like, o))
	p.testMS += tookMS
	if t.Project != "" {
		m.projects[t.Project] = true
		m.names = append(m.names, model.SuiteTestName(t.Project, t.TitlePath))
	}
	if o == model.E2EFailed || o == model.E2EFlaky {
		m.trouble = append(m.trouble, troubled{t.ID, t.Spec, ended})
	}
}

func (m *machine) oldestFirst() []string {
	return slices.SortedFunc(maps.Keys(m.specs), func(a, b string) int {
		return cmp.Or(m.specs[a].ended.Compare(m.specs[b].ended), cmp.Compare(a, b))
	})
}

func (m *machine) unsent() *model.E2EUnsent {
	out := &model.E2EUnsent{Totals: zeroLike(m.like)}
	for _, spec := range slices.Backward(m.oldestFirst()) {
		p := m.specs[spec]
		if p.taken {
			continue
		}
		out.Specs++
		addTotals(&out.Totals, p.totals)
		if len(out.List) < model.MaxUnsentSpecs {
			out.List = append(out.List, p.unsent(spec))
		}
	}
	if out.Specs == 0 {
		return nil
	}
	return out
}

func (m *machine) from() int {
	attempt := -1
	for _, p := range m.specs {
		if attempt >= 0 && p.from != attempt {
			return 0
		}
		attempt = p.from
	}
	return max(attempt, 0)
}

func (m *machine) answer() model.E2EMachine {
	out := model.E2EMachine{
		Framework: m.framework, Machine: m.machine, Shard: m.shard, Projects: orNone(slices.Sorted(maps.Keys(m.projects))), Specs: len(m.specs),
		Totals: zeroLike(m.like), Jobs: []model.E2EMachineJob{}, Trouble: []model.E2EMoment{}, FromAttempt: m.from(),
	}
	for _, p := range m.specs {
		addTotals(&out.Totals, p.totals)
	}
	for _, id := range slices.Sorted(maps.Keys(m.jobs)) {
		out.Jobs = append(out.Jobs, *m.jobs[id])
	}
	for i := range m.trouble {
		if t := &m.trouble[i]; t.ended.IsZero() {
			t.ended = m.specs[t.spec].ended
		}
	}
	slices.SortFunc(m.trouble, func(a, b troubled) int { return cmp.Or(b.ended.Compare(a.ended), cmp.Compare(a.id, b.id)) })
	for _, t := range m.trouble[:min(len(m.trouble), model.MaxSuiteTrouble)] {
		moment := model.E2EMoment{Test: t.id}
		if !t.ended.IsZero() {
			moment.At = &t.ended
		}
		out.Trouble = append(out.Trouble, moment)
	}
	return out
}

func orNone(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func reported(run model.E2ERunRecord) []*machine {
	index := map[laneKey]*machine{}
	at := func(shard int, name string) *machine {
		k := laneKey{framework: run.Run.Framework, shard: shard, machine: name}
		if index[k] == nil {
			index[k] = &machine{laneKey: k, like: run.Run.Totals, projects: map[string]bool{}, specs: map[string]*specPart{}, jobs: map[int64]*model.E2EMachineJob{}}
		}
		return index[k]
	}
	var idle []model.E2ETest
	ran := map[string][]laneKey{}
	for _, s := range run.Run.Specs {
		for _, r := range s.Runs {
			ran[s.Path] = append(ran[s.Path], at(r.Shard, r.Machine).laneKey)
		}
	}
	for _, t := range run.Tests {
		by := map[*machine][]model.E2EAttempt{}
		for _, a := range t.Attempts {
			m := at(a.Shard, a.Machine)
			by[m] = append(by[m], a)
		}
		if len(by) == 0 {
			idle = append(idle, t.Test)
		}
		for m, attempts := range by {
			outcome, ended, took := t.Test.Outcome, time.Time{}, int64(0)
			if len(by) > 1 {
				outcome = outcomeOf(attempts, t.Test.Expected)
			}
			for _, a := range attempts {
				if a.DurationMS != nil {
					took += *a.DurationMS
				}
				if a.StartedAt == nil || a.DurationMS == nil {
					continue
				}
				if end := a.StartedAt.Add(time.Duration(*a.DurationMS) * time.Millisecond); end.After(ended) {
					ended = end
				}
			}
			m.add(t.Test, outcome, ended, took)
			m.specs[t.Test.Spec].from = attempts[0].FromAttempt
		}
	}
	for _, s := range run.Run.Specs {
		for _, r := range s.Runs {
			p := at(r.Shard, r.Machine).part(s.Path, r.StartedAt.Add(time.Duration(r.DurationMS)*time.Millisecond))
			p.specMS += r.DurationMS
			p.from = r.FromAttempt
		}
	}
	list := slices.SortedFunc(maps.Values(index), func(a, b *machine) int { return a.compare(b.laneKey) })
	for _, t := range idle {
		var fit []*machine
		for _, m := range list {
			if len(t.Shards) == 0 || slices.Contains(t.Shards, m.shard) {
				fit = append(fit, m)
			}
		}
		if on := ran[t.Spec]; len(fit) > 1 && len(on) == 1 {
			fit = []*machine{index[on[0]]}
		}
		if len(fit) == 1 {
			fit[0].add(t, t.Outcome, time.Time{}, 0)
			fit[0].specs[t.Spec].from = t.FromAttempt
		}
	}
	return list
}

type sender struct {
	job   int64
	shard int
	specs map[string]model.TestResult
	bases map[string][]string
	names map[string]bool
	taken map[string]bool
	lost  int
}

func senders(framework string, live []model.JobTests) []*sender {
	var out []*sender
	for _, j := range live {
		if j.Suite == nil || (j.Runner != framework && j.Runner != model.SuiteSpec) {
			continue
		}
		s := &sender{job: j.JobID, shard: j.Suite.Shard, specs: map[string]model.TestResult{}, bases: map[string][]string{}, names: map[string]bool{}, taken: map[string]bool{}}
		for _, r := range j.Finished {
			if r.Name != "" {
				s.names[r.Name] = true
				continue
			}
			if base := path.Base(r.Pkg); s.specs[r.Pkg].Pkg == "" && len(s.bases[base]) < maxSameBase {
				s.bases[base] = append(s.bases[base], r.Pkg)
			}
			s.specs[r.Pkg] = r
		}
		s.lost = j.Suite.Specs + j.Suite.SpecsOnly
		for _, r := range s.specs {
			if r.Outcome != model.OutcomeSkip {
				s.lost--
			}
		}
		out = append(out, s)
	}
	return out
}

func (s *sender) find(spec string) (model.TestResult, bool) {
	if r, ok := s.specs[spec]; ok {
		return r, true
	}
	for _, name := range s.bases[path.Base(spec)] {
		if strings.HasSuffix(name, "/"+spec) || strings.HasSuffix(spec, "/"+name) {
			return s.specs[name], true
		}
	}
	return model.TestResult{}, false
}

type pairing struct {
	m             *machine
	s             *sender
	near          int
	named, shared int
	apart         time.Duration
}

func pair(m *machine, s *sender) (pairing, bool) {
	p := pairing{m: m, s: s, apart: farMoment}
	if m.shard > 0 && s.shard > 0 && m.shard != s.shard {
		return p, false
	}
	var apart time.Duration
	timed := 0
	for spec, part := range m.specs {
		r, ok := s.find(spec)
		if !ok || r.FromAttempt != part.from {
			continue
		}
		p.shared++
		if !part.ended.IsZero() && !r.At.IsZero() && r.FromAttempt == 0 {
			apart, timed = apart+min(part.ended.Sub(r.At).Abs(), farMoment), timed+1
		}
	}
	if timed > 0 {
		p.apart = apart / time.Duration(timed)
	}
	if p.apart <= nearMoment {
		p.near = 1
	}
	for _, name := range m.names {
		if s.names[name] {
			p.named++
		}
	}
	return p, p.shared > 0
}

func (p pairing) cover(part *specPart, counts bool) {
	j := p.m.jobs[p.s.job]
	if j == nil {
		j = &model.E2EMachineJob{JobID: p.s.job, Totals: zeroLike(p.m.like)}
		p.m.jobs[p.s.job] = j
	}
	part.taken = true
	if counts {
		j.Specs++
	}
	addTotals(&j.Totals, part.totals)
}

func join(list []*machine, from []*sender) {
	var pairs []pairing
	for _, m := range list {
		for _, s := range from {
			if p, ok := pair(m, s); ok {
				pairs = append(pairs, p)
			}
		}
	}
	slices.SortStableFunc(pairs, func(a, b pairing) int {
		return cmp.Or(cmp.Compare(b.near, a.near), cmp.Compare(b.named, a.named), cmp.Compare(b.shared, a.shared), cmp.Compare(a.apart, b.apart))
	})
	for _, p := range pairs {
		for _, spec := range slices.Sorted(maps.Keys(p.m.specs)) {
			part := p.m.specs[spec]
			if r, ok := p.s.find(spec); ok && r.FromAttempt == part.from && !part.taken && !p.s.taken[r.Pkg] {
				p.s.taken[r.Pkg] = true
				p.cover(part, r.Outcome != model.OutcomeSkip)
			}
		}
	}
	for _, s := range from {
		for name, r := range s.specs {
			if r.Outcome != model.OutcomeSkip && !s.taken[name] {
				s.lost++
			}
		}
	}
	for _, p := range pairs {
		if p.m.jobs[p.s.job] == nil {
			continue
		}
		for _, spec := range p.m.oldestFirst() {
			if part := p.m.specs[spec]; p.s.lost > 0 && !part.taken && part.from == 0 {
				p.s.lost--
				p.cover(part, true)
			}
		}
	}
}

// AddTotals adds t to sum; a count that either of them cannot tell is unknown in the sum.
func AddTotals(sum *model.E2ETotals, t model.E2ETotals) {
	addTotals(sum, t)
}

// Machines returns the machines whose reports a run that still goes already has, each with the jobs that sent the same results live.
// The names of the specs do not tell the machines of a matrix apart, so times, projects and shards have to agree too.
func Machines(rec model.E2ERecord, live []model.JobTests) []model.E2EMachine {
	out := []model.E2EMachine{}
	for _, run := range rec.Runs {
		list, from := reported(run), senders(run.Run.Framework, live)
		join(list, from)
		for _, m := range list {
			answer := m.answer()
			if len(from) > 0 {
				answer.Unsent = m.unsent()
			}
			out = append(out, answer)
		}
	}
	return out
}
