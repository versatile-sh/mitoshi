package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type kind int

const (
	quiet kind = iota
	busy
	broken
	flaky
	rare
	never
)

const (
	idEpoch  = 1_600_000_000
	idRepos  = 8192
	idFlows  = 8
	jobSlots = 64
	ahead    = 24 * time.Hour
	dayHours = 24
)

type company struct {
	at     time.Time
	days   int
	repos  []*repo
	byName map[string]*repo
}

type repo struct {
	index    int
	org      string
	name     string
	team     string
	kind     kind
	branch   string
	language string
	private  bool
	flows    []flow
	runs     []run
	changes  []change
}

type run struct {
	id      int64
	number  int
	flow    int
	push    int
	event   string
	branch  string
	title   string
	actor   string
	start   time.Time
	queue   time.Duration
	pace    float64
	end     model.Conclusion
	cause   int
	attempt int
}

type change struct {
	number int
	title  string
	branch string
	actor  string
	opened time.Time
	closed time.Time
	merged bool
	push   int
}

func (r *repo) full() string { return r.org + "/" + r.name }

func (r *repo) sha(push int) string {
	sum := sha256.Sum256([]byte(r.full() + "#" + strconv.Itoa(push)))
	return hex.EncodeToString(sum[:20])
}

func newCompany(count, days int, seed uint64, at time.Time) *company {
	c := &company{at: at.UTC().Truncate(time.Second), days: days, byName: map[string]*repo{}}
	taken := map[string]int{}
	for i := range count {
		r := c.found(i, rand.New(rand.NewPCG(seed, uint64(i)+1)), taken)
		c.repos = append(c.repos, r)
		c.byName[strings.ToLower(r.full())] = r
	}
	return c
}

func kindAt(i int) kind {
	switch p := (i*37 + 13) % 100; {
	case p < 10:
		return busy
	case p < 15:
		return broken
	case p < 20:
		return flaky
	case p < 32:
		return rare
	case p < 40:
		return never
	}
	return quiet
}

func orgAt(i int) orgSpec {
	p := (i*61 + 7) % 100
	for _, o := range orgs {
		if p -= o.weight; p < 0 {
			return o
		}
	}
	return orgs[0]
}

func teamOf(o orgSpec, rng *rand.Rand) teamSpec {
	total := 0
	for _, t := range o.teams {
		total += t.weight
	}
	p := rng.IntN(total)
	for _, t := range o.teams {
		if p -= t.weight; p < 0 {
			return t
		}
	}
	return o.teams[0]
}

func (c *company) found(i int, rng *rand.Rand, taken map[string]int) *repo {
	o := orgAt(i)
	t := teamOf(o, rng)
	key := o.name + "/" + t.name
	k := taken[key]
	taken[key]++
	s := shapes[(k/len(t.subjects)+k%len(t.subjects)*5+len(t.name))%len(shapes)]
	name := t.subjects[k%len(t.subjects)] + s.suffix
	if round := k / (len(t.subjects) * len(shapes)); round > 0 {
		name += "-v" + strconv.Itoa(round+1)
	}
	r := &repo{index: i, org: o.name, name: name, team: t.name, kind: kindAt(i), branch: "main", language: s.language, private: rng.IntN(10) > 0}
	if rng.IntN(25) == 0 {
		r.team = ""
	}
	if rng.IntN(8) == 0 {
		r.branch = "master"
	}
	r.flows = flowsOf(r, rng)
	if r.kind != never {
		c.live(r, rng)
	}
	return r
}

func (r *repo) pace() (changesPerDay, failPull, failMain float64) {
	switch r.kind {
	case busy:
		return 2 + float64(r.index*53%100)/14, 0.14, 0.03
	case broken:
		return 0.2 + float64(r.index*53%100)/100, 0.5, 0.02
	case flaky:
		return 0.5 + float64(r.index*53%100)/70, 0.2, 0.16
	case rare:
		return 0.03, 0.04, 0.02
	}
	return 0.05 + float64(r.index*53%100)/180, 0.06, 0.012
}

func workTime(day time.Time, rng *rand.Rand) time.Time {
	for {
		h := rng.Float64() * dayHours
		if rng.Float64() < 0.22+0.78*math.Exp(-math.Pow((h-14.5)/4, 2)) {
			return day.Add(time.Duration(h * float64(time.Hour))).Truncate(time.Second)
		}
	}
}

func poisson(mean float64, rng *rand.Rand) int {
	limit, p, n := math.Exp(-mean), 1.0, 0
	for {
		if p *= rng.Float64(); p <= limit {
			return n
		}
		n++
	}
}

func (c *company) live(r *repo, rng *rand.Rand) {
	perDay, failPull, failMain := r.pace()
	from, until := c.at.AddDate(0, 0, -c.days), c.at.Add(ahead)
	redSince := until
	if r.kind == broken {
		redSince = c.at.Add(-time.Duration(12+rng.IntN(max(c.days*2/3, 1))) * dayHours * time.Hour)
	}
	usual := causeFor(r, rng)
	number := 20 + rng.IntN(900)
	b := &builder{r: r, rng: rng, until: until}
	for day := from.Truncate(dayHours * time.Hour); day.Before(until); day = day.AddDate(0, 0, 1) {
		mean := perDay
		if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
			mean *= 0.2
		}
		for range poisson(mean, rng) {
			number += 1 + rng.IntN(2)
			b.change(workTime(day, rng), number, failPull, failMain, redSince, usual)
		}
		b.schedules(day, failMain, redSince, usual)
	}
	b.finish(from, r.kind == rare)
}

type builder struct {
	r      *repo
	rng    *rand.Rand
	until  time.Time
	pushes int
}

func (b *builder) headline() (title, branch, actor string) {
	if b.rng.IntN(9) == 0 {
		p := packages[b.rng.IntN(len(packages))]
		name, _, _ := strings.Cut(p, " ")
		return "build(deps): bump " + p, "dependabot/" + strings.ReplaceAll(name, ".", "-"), "dependabot[bot]"
	}
	v, o := verbs[b.rng.IntN(len(verbs))], objects[b.rng.IntN(len(objects))]
	prefix := []string{"feat", "fix", "refactor", "chore", "perf"}[b.rng.IntN(5)]
	actor = people[(b.r.index*7+b.rng.IntN(9))%len(people)]
	slug := strings.ReplaceAll(v+" "+strings.TrimPrefix(o, "the "), " ", "-")
	return prefix + ": " + v + " " + o, prefix + "/" + slug, actor
}

func (b *builder) change(at time.Time, number int, failPull, failMain float64, redSince time.Time, usual int) {
	title, branch, actor := b.headline()
	ch := change{number: number, title: title, branch: branch, actor: actor, opened: at}
	pushes := 1 + b.rng.IntN(3)
	for i := range pushes {
		if i > 0 {
			at = at.Add(time.Duration(20+b.rng.IntN(200)) * time.Minute)
		}
		b.pushes++
		ch.push = b.pushes
		fail := failPull
		if !at.Before(redSince) {
			fail = 0.8
		}
		b.trigger(at, "pull_request", branch, title, actor, fail, usual, pulled)
	}
	if b.rng.IntN(100) < 4 {
		b.r.changes = append(b.r.changes, ch)
		return
	}
	at = at.Add(time.Duration(30+b.rng.IntN(1200)) * time.Minute)
	ch.closed, ch.merged = at, b.rng.IntN(20) > 0
	b.r.changes = append(b.r.changes, ch)
	if !ch.merged {
		return
	}
	b.pushes++
	if !at.Before(redSince) {
		failMain = 1
	}
	b.trigger(at, "push", b.r.branch, title+" (#"+strconv.Itoa(number)+")", actor, failMain, usual, pushed)
}

func pulled(f flow) bool { return f.pull }

func pushed(f flow) bool { return f.main }

func (b *builder) schedules(day time.Time, fail float64, redSince time.Time, usual int) {
	at := day.Add(time.Duration(2*60+b.r.index%180) * time.Minute)
	if !at.Before(redSince) {
		fail = 1
	}
	b.trigger(at, "schedule", b.r.branch, "", "github-actions[bot]", fail, usual, func(f flow) bool {
		return f.nightly || f.weekly && day.Weekday() == time.Weekday(1+b.r.index%5)
	})
}

func (b *builder) trigger(at time.Time, event, branch, title, actor string, fail float64, usual int, on func(flow) bool) {
	if at.After(b.until) {
		return
	}
	push := b.pushes
	for i, f := range b.r.flows {
		if !on(f) {
			continue
		}
		x := run{flow: i, push: push, event: event, branch: branch, title: cmp.Or(title, f.name), actor: actor, start: at, attempt: 1, cause: -1, end: model.ConclusionSuccess}
		x.queue = time.Duration(3+b.rng.ExpFloat64()*9) * time.Second
		x.pace = 0.8 + 0.5*b.rng.Float64()
		switch p := b.rng.Float64(); {
		case p < fail && f.gates:
			x.end, x.cause = model.ConclusionFailure, usual
			if b.r.kind != broken && b.rng.IntN(3) > 0 {
				x.cause = causeFor(b.r, b.rng)
			}
		case event == "pull_request" && p > 0.97:
			x.end = model.ConclusionCancelled
			x.pace *= 0.4
		case b.r.kind == flaky && p > 0.9:
			x.attempt = 2
		}
		b.r.runs = append(b.r.runs, x)
	}
}

func (b *builder) finish(from time.Time, once bool) {
	r := b.r
	if once && len(r.runs) == 0 {
		b.pushes++
		title, _, actor := b.headline()
		b.trigger(from.Add(time.Duration(b.rng.IntN(40*dayHours))*time.Hour), "push", r.branch, title, actor, 0, 0, pushed)
	}
	slices.SortStableFunc(r.runs, func(x, y run) int { return x.start.Compare(y.start) })
	numbers := make([]int, len(r.flows))
	for i := range numbers {
		numbers[i] = 40 + r.index*31%700
	}
	last, same := time.Time{}, 0
	for i := range r.runs {
		x := &r.runs[i]
		if same++; !x.start.Equal(last) {
			last, same = x.start, 0
		}
		numbers[x.flow]++
		x.number = numbers[x.flow]
		x.id = ((x.start.Unix()-idEpoch)*idRepos+int64(r.index%idRepos))*idFlows + int64(same%idFlows)
	}
	r.runs = slices.DeleteFunc(r.runs, func(x run) bool { return x.start.Before(from) })
}

func (r *repo) attemptOf(x run, n int) run {
	if n > 0 && n < x.attempt {
		x.attempt, x.end = n, model.ConclusionFailure
		x.cause = slices.IndexFunc(causes, func(c causeSpec) bool { return c.language == r.language })
	}
	return x
}

func (r *repo) took(x run) time.Duration {
	return time.Duration(float64(r.flows[x.flow].seconds()) * x.pace * float64(time.Second))
}

func (r *repo) statusOf(x run, now time.Time) (model.Status, model.Conclusion) {
	switch since := now.Sub(x.start); {
	case since < x.queue:
		return model.StatusQueued, ""
	case since < x.queue+r.took(x):
		return model.StatusInProgress, ""
	}
	return model.StatusCompleted, x.end
}

func (r *repo) known(now time.Time) []run {
	n, _ := slices.BinarySearchFunc(r.runs, now, func(x run, t time.Time) int {
		if x.start.After(t) {
			return 1
		}
		return -1
	})
	return r.runs[:n]
}

func (r *repo) pushedAt(now time.Time) time.Time {
	known := r.known(now)
	for i := len(known) - 1; i >= 0; i-- {
		if known[i].event != "schedule" {
			return known[i].start
		}
	}
	return now.AddDate(0, -7, -r.index%200)
}

func (r *repo) pulls(now time.Time, open bool) []change {
	var out []change
	for i := len(r.changes) - 1; i >= 0; i-- {
		ch := r.changes[i]
		ended := !ch.closed.IsZero() && !ch.closed.After(now)
		if !ch.opened.After(now) && ended != open {
			out = append(out, ch)
		}
	}
	return out
}

func (c *company) byPush(now time.Time) []*repo {
	out := slices.Clone(c.repos)
	at := make(map[*repo]time.Time, len(out))
	for _, r := range out {
		at[r] = r.pushedAt(now)
	}
	slices.SortStableFunc(out, func(x, y *repo) int { return at[y].Compare(at[x]) })
	return out
}

func (c *company) describe(now time.Time) string {
	runs, going, red, unowned := 0, 0, 0, 0
	teams := map[string]bool{}
	for _, r := range c.repos {
		known := r.known(now)
		runs += len(known)
		if r.team == "" {
			unowned++
		} else {
			teams[r.org+"/"+r.team] = true
		}
		main := false
		for i := len(known) - 1; i >= 0; i-- {
			status, end := r.statusOf(known[i], now)
			if status != model.StatusCompleted {
				going++
			} else if !main && known[i].branch == r.branch && r.flows[known[i].flow].gates {
				main = true
				if end == model.ConclusionFailure {
					red++
				}
			}
		}
	}
	return fmt.Sprintf("%d repositories in %d organizations, %d teams, %d without a team, %d runs in %d days, %d going on, %d red on their main branch", len(c.repos), len(orgs), len(teams), unowned, runs, c.days, going, red)
}
