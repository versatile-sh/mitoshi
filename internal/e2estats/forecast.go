package e2estats

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	aboutSame    = 0.1
	clockSkew    = 2 * time.Second
	maxWorkers   = 256
	maxJobPairs  = 250_000
	maxPackSteps = 20_000_000
)

type unit struct {
	project, spec, test string
	repeat              int
}

func (u unit) file() unit { return unit{project: u.project, spec: u.spec} }

func (p placed) unit() unit {
	return unit{project: p.span.Project, spec: p.span.Spec, test: p.span.Test, repeat: p.repeat}
}

func (p placed) after(q placed) bool {
	return cmp.Or(cmp.Compare(p.span.Spec, q.span.Spec), cmp.Compare(p.line, q.line)) > 0
}

type piece struct {
	unit
	title              string
	tests              int
	busy, cost, offset time.Duration
}

type host struct {
	shard       int
	name        string
	idle        bool
	slots       int
	work        []placed
	first, last time.Time
	from, to    time.Time
	job         *model.Job
	pieces      []piece
}

func (m *host) window() (from, to time.Time) {
	if len(m.work) > 0 {
		from = m.work[0].start
	}
	for _, p := range m.work {
		to = later(to, p.end())
	}
	return from, to
}

func (m *host) alive() time.Duration { return m.job.CompletedAt.Sub(*m.job.StartedAt) }

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// Forecasts says for each tool of a run how long it would take on 1 to twice its number of machines. The files are packed by their measured
// times, longest first, and each machine costs the time that the jobs of this run spent outside their tests.
func Forecasts(report model.E2ERunReport, details []model.E2ETestDetail, jobs []model.Job) []model.E2EMachines {
	out := make([]model.E2EMachines, 0, len(report.Runs))
	lanes := lanesOf(report, details)
	for _, r := range report.Runs {
		m := model.E2EMachines{Framework: r.Framework}
		m.Forecast, m.Reason = forecast(r, details, lanes, jobs)
		out = append(out, m)
	}
	return out
}

func forecast(r model.E2ERun, details []model.E2ETestDetail, lanes map[laneKey][]placed, jobs []model.Job) (*model.E2EMachineForecast, string) {
	all := machinesOf(r.Framework, lanes)
	if len(all) == 0 {
		return nil, model.E2EMachinesNoTimes
	}
	if len(r.Carried) > 0 {
		return nil, model.E2EMachinesRerun
	}
	if slices.ContainsFunc(r.Specs, func(s model.E2ESpec) bool { return s.NotRunReason != "" }) {
		return nil, model.E2EMachinesPartial
	}
	fleet, others, shards := all, []*host(nil), 0
	if r.Shards != nil {
		if i := slices.IndexFunc(all, func(m *host) bool { return m.shard == 0 }); i >= 0 {
			fleet, others = all[:i], all[i:]
		}
		spare := nothingToRun(r, details, fleet)
		if len(fleet) == 0 || len(r.Shards.Missing) > 0 || len(fleet)+len(spare) < r.Shards.Total {
			return nil, model.E2EMachinesPartial
		}
		fleet, shards = slices.Concat(fleet, spare), r.Shards.Total
	}
	if slices.ContainsFunc(fleet, (*host).mixed) || !oneList(fleet) || !dropRepeated(fleet) {
		return nil, model.E2EMachinesUnclear
	}
	if !findJobs(slices.Concat(fleet, others), jobs, r.Framework, shards) {
		return nil, model.E2EMachinesNoJobs
	}
	cut(fleet)
	return weigh(fleet, others)
}

func nothingToRun(r model.E2ERun, details []model.E2ETestDetail, fleet []*host) []*host {
	busy := map[int]bool{}
	for _, m := range fleet {
		busy[m.shard] = true
	}
	for _, d := range details {
		if d.Framework == r.Framework && d.Test.Outcome != model.E2ESkipped {
			for _, n := range d.Test.Shards {
				busy[n] = true
			}
		}
	}
	for _, s := range r.Specs {
		if s.Totals.Tests > s.Totals.Skipped {
			for _, n := range s.Shards {
				busy[n] = true
			}
		}
	}
	var out []*host
	for _, n := range r.Shards.Reported {
		if !busy[n] {
			out = append(out, &host{shard: n, idle: true})
		}
	}
	return out
}

func machinesOf(framework string, lanes map[laneKey][]placed) []*host {
	keys := make([]laneKey, 0, len(lanes))
	for k := range lanes {
		if k.framework == framework {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b laneKey) int {
		if a.shard == 0 || b.shard == 0 {
			return cmp.Or(cmp.Compare(b.shard, a.shard), a.compare(b))
		}
		return a.compare(b)
	})
	var out []*host
	for i, k := range keys {
		if i == 0 || k.shard != keys[i-1].shard || k.machine != keys[i-1].machine {
			out = append(out, &host{shard: k.shard, name: k.machine})
		}
		m := out[len(out)-1]
		for _, p := range lanes[k] {
			p.lane = m.slots
			m.work = append(m.work, p)
		}
		m.slots++
	}
	for _, m := range out {
		slices.SortStableFunc(m.work, func(a, b placed) int { return a.start.Compare(b.start) })
		m.first, m.last = m.window()
	}
	return out
}

func (m *host) mixed() bool {
	if m.slots > maxWorkers {
		return true
	}
	free := make([]time.Time, m.slots)
	for _, p := range m.work {
		if p.start.Before(free[p.lane].Add(-time.Second)) {
			return true
		}
		free[p.lane] = later(free[p.lane], p.end())
	}
	return false
}

func oneList(fleet []*host) bool {
	projects := map[string]int{}
	for i, m := range fleet {
		if m.shard > 0 && i > 0 && m.shard == fleet[i-1].shard {
			return false
		}
		seen := map[string]bool{}
		for _, p := range m.work {
			if name := p.span.Project; !seen[name] {
				seen[name] = true
				projects[name]++
			}
		}
	}
	if fleet[0].shard > 0 {
		return true
	}
	for _, n := range projects {
		if n == len(fleet) {
			return true
		}
	}
	return false
}

func dropRepeated(fleet []*host) bool {
	ran, repeated := map[unit]*host{}, map[unit]bool{}
	for _, m := range fleet {
		for _, p := range m.work {
			u := p.unit()
			if other := ran[u]; other != nil && other != m {
				repeated[u] = true
			}
			ran[u] = m
		}
	}
	for _, m := range fleet {
		if m.idle {
			continue
		}
		m.work = slices.DeleteFunc(m.work, func(p placed) bool { return repeated[p.unit()] })
		if len(m.work) == 0 {
			return false
		}
		m.from, m.to = m.window()
	}
	return true
}

func cut(fleet []*host) {
	open := openFiles(fleet)
	for _, m := range fleet {
		head, at, counted := m.chains(), map[unit]int{}, map[unit]bool{}
		free, ended := make([]time.Time, m.slots), map[unit]time.Time{}
		for _, p := range m.work {
			test := p.unit()
			key, title := test, p.span.Title
			if !open[test.file()] {
				key, title = test.file(), ""
			} else if first, ok := head[test]; ok {
				key = first
			}
			i, ok := at[key]
			if !ok {
				i = len(m.pieces)
				at[key] = i
				m.pieces = append(m.pieces, piece{unit: key, title: title, offset: p.start.Sub(m.from)})
			}
			took := p.end().Sub(p.start)
			m.pieces[i].busy += took
			m.pieces[i].cost += took
			if !free[p.lane].IsZero() {
				m.pieces[i].cost += max(0, p.start.Sub(later(free[p.lane], ended[key])))
			}
			if test.test != "" && !counted[test] {
				counted[test] = true
				m.pieces[i].tests++
			}
			free[p.lane], ended[key] = p.end(), later(ended[key], p.end())
		}
	}
}

func openFiles(fleet []*host) map[unit]bool {
	open, on := map[unit]bool{}, map[unit]*host{}
	for _, m := range fleet {
		ends := map[unit]time.Time{}
		for _, p := range m.work {
			f := p.unit().file()
			if other := on[f]; other != nil && other != m || p.start.Before(ends[f].Add(-time.Millisecond)) {
				open[f] = true
			}
			on[f], ends[f] = m, later(ends[f], p.end())
		}
	}
	return open
}

func (m *host) chains() map[unit]unit {
	head, before, furthest := map[unit]unit{}, make([]placed, m.slots), map[string][]placed{}
	for _, p := range m.work {
		u, prev := p.unit(), before[p.lane]
		before[p.lane] = p
		if p.span.Retry > 0 {
			continue
		}
		seen := furthest[u.project]
		if prev.unit().file() == u.file() {
			n, _ := slices.BinarySearchFunc(seen, prev.end(), func(q placed, at time.Time) int { return q.start.Compare(at) })
			if n > 0 && seen[n-1].after(p) {
				head[u] = cmp.Or(head[prev.unit()], prev.unit())
			}
		}
		if n := len(seen); n == 0 || p.after(seen[n-1]) {
			furthest[u.project] = append(seen, p)
		}
	}
	return head
}

type jobPair struct {
	machine       *host
	job           int
	number, words int
	slack         time.Duration
}

func (m *host) within(j model.Job) bool {
	if j.StartedAt == nil || j.CompletedAt == nil {
		return false
	}
	return m.idle || !m.first.Before(j.StartedAt.Add(-clockSkew)) && !m.last.After(j.CompletedAt.Add(clockSkew))
}

func pairJobs(machines []*host, jobs []model.Job, framework string, shards, first int) (pairs []jobPair, sure int) {
	names := make([][]string, len(jobs))
	for i, j := range jobs {
		names[i] = tokens(j.Name)
	}
	for _, m := range machines {
		own, best := append(tokens(m.name), framework), 0
		for i, j := range jobs {
			if !m.within(j) {
				continue
			}
			number, words := m.likeness(names[i], own, shards, first)
			if best = max(best, number); m.idle && number == 0 {
				continue
			}
			pairs = append(pairs, jobPair{machine: m, job: i, number: number, words: words, slack: j.CompletedAt.Sub(*j.StartedAt)})
		}
		sure += best
	}
	return pairs, sure
}

func findJobs(machines []*host, jobs []model.Job, framework string, shards int) bool {
	if len(machines)*len(jobs) > maxJobPairs {
		return false
	}
	pairs, sure := pairJobs(machines, jobs, framework, shards, 1)
	if fromZero, more := pairJobs(machines, jobs, framework, shards, 0); more > sure {
		pairs = fromZero
	}
	slices.SortStableFunc(pairs, func(a, b jobPair) int {
		return cmp.Or(cmp.Compare(b.number, a.number), cmp.Compare(b.words, a.words), cmp.Compare(a.slack, b.slack))
	})
	taken := make([]bool, len(jobs))
	for _, p := range pairs {
		if p.number+p.words > 0 && p.machine.job == nil && !taken[p.job] {
			p.machine.job, taken[p.job] = &jobs[p.job], true
		}
	}
	left := map[*host][]int{}
	for _, p := range pairs {
		if p.machine.job == nil && !taken[p.job] {
			left[p.machine] = append(left[p.machine], p.job)
		}
	}
	for _, m := range machines {
		if m.job != nil {
			continue
		}
		if len(left[m]) != 1 || taken[left[m][0]] {
			return false
		}
		m.job, taken[left[m][0]] = &jobs[left[m][0]], true
	}
	return true
}

func (m *host) likeness(name, own []string, shards, first int) (number, words int) {
	nth := -1
	if m.shard > 0 {
		nth = m.shard - 1 + first
	}
	for i, t := range own {
		if v, err := strconv.Atoi(t); err == nil {
			if m.shard == 0 {
				nth = v
			}
		} else if !slices.Contains(own[:i], t) && slices.Contains(name, t) {
			words++
		}
	}
	for i, t := range name {
		if v, err := strconv.Atoi(t); err != nil || v != nth {
			continue
		}
		number = max(number, 1)
		if i+1 < len(name) && name[i+1] == strconv.Itoa(shards) {
			number = 2
		}
	}
	return number, words
}

func tokens(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

type facts struct {
	slots, idle        int
	took, paid, spare  time.Duration
	overhead, modelled time.Duration
	longest, tested    time.Duration
	beside, last       time.Duration
	lastJob            string
}

func measure(fleet, others []*host) facts {
	start, f := *fleet[0].job.StartedAt, facts{}
	for _, m := range slices.Concat(fleet, others) {
		if m.job.StartedAt.Before(start) {
			start = *m.job.StartedAt
		}
		f.paid += m.alive()
	}
	for _, m := range fleet {
		f.slots = max(f.slots, m.slots)
		if m.idle {
			f.idle++
			f.spare -= m.alive()
			f.last = max(f.last, m.job.CompletedAt.Sub(start))
		}
	}
	n, waited := time.Duration(len(fleet)-f.idle), time.Duration(0)
	for _, m := range fleet {
		if m.idle {
			continue
		}
		up, _ := newPacking(m.pieces).spread(1, f.slots)
		f.took, f.longest, f.tested = max(f.took, m.job.CompletedAt.Sub(start)), max(f.longest, up), f.tested+up
		waited, f.overhead = waited+m.job.StartedAt.Sub(start), f.overhead+m.alive()-m.to.Sub(m.from)
	}
	f.overhead /= n
	f.spare += time.Duration(f.idle) * f.overhead
	f.modelled = waited/n + f.overhead + f.longest
	for _, m := range others {
		if end := m.job.CompletedAt.Sub(start); end > f.beside {
			f.beside, f.lastJob = end, m.job.Name
		}
	}
	f.last = max(f.last, f.beside)
	return f
}

func weigh(fleet, others []*host) (*model.E2EMachineForecast, string) {
	f, n, pieces := measure(fleet, others), len(fleet), []piece(nil)
	if math.Abs(float64(f.modelled-f.took)) > aboutSame*float64(f.took) {
		return nil, model.E2EMachinesOffTruth
	}
	for _, m := range fleet {
		pieces = append(pieces, m.pieces...)
	}
	out := &model.E2EMachineForecast{
		Machines: n, Idle: f.idle, Workers: f.slots, Others: len(others), DurationMS: max(f.took, f.last).Milliseconds(), MachineMS: f.paid.Milliseconds(),
		OverheadMS: f.overhead.Milliseconds(), ModelMS: max(f.modelled, f.last).Milliseconds(),
	}
	pack, ends := newPacking(pieces), []time.Duration(nil)
	step := 1 + 2*n*f.slots*(len(pieces)+2*n)/maxPackSteps
	for c := 1; c <= 2*n; c++ {
		if c%step != 0 && c != 1 && c != n && c != 2*n {
			continue
		}
		up, sum := pack.spread(c, f.slots)
		end := f.took - f.longest + up
		ends = append(ends, end)
		out.Choices = append(out.Choices, model.E2EMachineChoice{
			Machines: c, DurationMS: max(end, f.beside).Milliseconds(), MachineMS: (f.paid + f.spare - f.tested + sum + time.Duration(c-n)*f.overhead).Milliseconds(),
		})
	}
	out.Best, out.Limit = best(out.Choices), f.limit(pack.pieces[0], out.Choices, ends)
	return out, ""
}

func best(choices []model.E2EMachineChoice) int {
	fastest := slices.MinFunc(choices, func(a, b model.E2EMachineChoice) int { return cmp.Compare(a.DurationMS, b.DurationMS) })
	i := slices.IndexFunc(choices, func(c model.E2EMachineChoice) bool {
		return float64(c.DurationMS) <= float64(fastest.DurationMS)*(1+aboutSame)
	})
	return choices[i].Machines
}

func (f facts) limit(top piece, choices []model.E2EMachineChoice, ends []time.Duration) *model.E2EMachineLimit {
	alone := f.took - f.longest + time.Duration(float64(top.cost)*(1+aboutSame))
	limit := &model.E2EMachineLimit{Spec: top.spec, Project: top.project, Title: top.title, Tests: top.tests, DurationMS: top.busy.Milliseconds()}
	if ends[len(ends)-1] <= f.beside {
		alone, limit = f.beside, &model.E2EMachineLimit{Job: f.lastJob, DurationMS: f.beside.Milliseconds()}
	}
	for i := len(ends) - 1; i >= 0 && ends[i] <= alone; i-- {
		limit.Machines = choices[i].Machines
	}
	if limit.Machines == 0 {
		return nil
	}
	return limit
}

type packing struct {
	pieces []piece
	order  []int
}

func newPacking(pieces []piece) packing {
	p := packing{pieces: slices.Clone(pieces), order: make([]int, len(pieces))}
	slices.SortStableFunc(p.pieces, func(a, b piece) int { return cmp.Compare(b.cost, a.cost) })
	for i := range p.order {
		p.order[i] = i
	}
	slices.SortStableFunc(p.order, func(a, b int) int { return cmp.Compare(p.pieces[a].offset, p.pieces[b].offset) })
	return p
}

func (p packing) spread(machines, slots int) (longest, total time.Duration) {
	type load struct {
		sum     time.Duration
		machine int
	}
	loads, home := make([]load, machines), make([]int, len(p.pieces))
	for i := range loads {
		loads[i].machine = i
	}
	for i := range p.pieces {
		home[i] = loads[0].machine
		loads[0].sum += p.pieces[i].cost
		for at := 0; ; {
			next := 2*at + 1
			if next+1 < machines && loads[next+1].sum < loads[next].sum {
				next++
			}
			if next >= machines || loads[at].sum <= loads[next].sum {
				break
			}
			loads[at], loads[next] = loads[next], loads[at]
			at = next
		}
	}
	ends := make([]time.Duration, machines*slots)
	for _, i := range p.order {
		lane := ends[home[i]*slots : (home[i]+1)*slots]
		free := 0
		for at := range lane {
			if lane[at] < lane[free] {
				free = at
			}
		}
		lane[free] += p.pieces[i].cost
	}
	for lane := range slices.Chunk(ends, slots) {
		up := slices.Max(lane)
		longest, total = max(longest, up), total+up
	}
	return longest, total
}
