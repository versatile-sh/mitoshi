package main

import (
	"cmp"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const rowsPerRepo = 50

var newest = time.Date(2026, 12, 18, 15, 6, 4, 0, time.UTC)

const (
	newestID    = 50322554217
	missed      = 0.4
	rerunsOneIn = 13
)

type plan struct {
	flow   *workflowSpec
	at     time.Time
	event  string
	branch string
	sha    string
	title  string
	actor  string
	pr     int
	number int
	cause  *causeSpec
	passes bool
	stops  bool
	exact  bool
}

type tempo struct {
	pace   float64
	exact  bool
	stopAt time.Time
	stops  bool
	rng    *rand.Rand
}

func (t tempo) lasts(s float64, broken bool) float64 {
	if t.exact {
		return s
	}
	d := s * math.Exp(t.rng.NormFloat64()*0.07)
	if s > 60 {
		d *= t.pace
	}
	if broken {
		d *= 0.35 + 0.6*t.rng.Float64()
	}
	return d
}

type simRun struct {
	run   model.Run
	plan  plan
	cause *causeSpec
	logs  map[int64]string

	recording *recording
}

type simRepo struct {
	spec repoSpec
	full string
	runs []*simRun
}

func rngOf(parts ...string) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(strings.Join(parts, "\x00")))
	return rand.New(rand.NewPCG(h.Sum64(), 41))
}

func shaOf(parts ...string) string {
	sum := sha1.Sum([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

func tidy(t time.Time, rng *rand.Rand) time.Time {
	if day := t.Weekday(); (day == time.Saturday || day == time.Sunday) && rng.Float64() < 0.9 {
		if day == time.Saturday {
			t = t.Add(-24 * time.Hour)
		} else {
			t = t.Add(24 * time.Hour)
		}
	}
	if h := t.Hour(); h < 7 || h > 19 {
		hours := []int{8, 9, 9, 10, 10, 11, 13, 14, 14, 15, 15, 16, 17}
		t = time.Date(t.Year(), t.Month(), t.Day(), hours[rng.IntN(len(hours))], rng.IntN(60), rng.IntN(60), 0, time.UTC)
	}
	return t
}

func pushesBefore(last time.Time, opened float64, n int, rng *rand.Rand) []time.Time {
	out := []time.Time{last}
	oldest := ago(opened)
	for i := 1; i < n; i++ {
		prev := out[len(out)-1]
		room := prev.Sub(oldest)
		if room < 20*time.Minute {
			break
		}
		at := tidy(prev.Add(-time.Duration(float64(room)*(0.25+0.4*rng.Float64()))), rng)
		if !at.Before(prev) || at.Before(oldest) {
			at = prev.Add(-room / 2)
		}
		out = append(out, at)
	}
	return out
}

func (r *simRepo) plans(rng *rand.Rand) []plan {
	var out []plan
	push := func(on string, p plan) {
		for i := range r.spec.workflows {
			w := &r.spec.workflows[i]
			if w.on != on && !(w.on == "all" && on != "release") {
				continue
			}
			n := p
			n.flow = w
			n.at = p.at.Add(-time.Duration(i) * 3 * time.Second)
			out = append(out, n)
		}
	}
	for _, pr := range append(slices.Clone(r.spec.prs), r.spec.closed...) {
		times := pushesBefore(ago(cmp.Or(pr.pushed, pr.updated)), pr.opened, pr.pushes, rng)
		for i, at := range times {
			p := plan{at: at, event: "pull_request", branch: pr.branch, title: pr.title, actor: pr.author, pr: pr.number, sha: r.pushed(pr, i)}
			if i == 0 {
				p.passes = pr.fails == ""
				p.cause = causeOf(r.spec, pr.fails)
				p.exact = pr.exact
			}
			push("pr", p)
		}
	}
	for _, m := range r.spec.merges {
		at := tidy(ago(m.merged), rng)
		last := tidy(at.Add(-time.Duration((0.6+5*rng.Float64())*float64(time.Hour))), rng)
		if !last.Before(at.Add(-20 * time.Minute)) {
			last = at.Add(-50 * time.Minute)
		}
		for i, t := range pushesBefore(last, now.Sub(last).Hours()+30, m.pushes, rng) {
			p := plan{at: t, event: "pull_request", branch: m.branch, title: m.title, actor: m.author, pr: m.number, sha: shaOf(r.full, m.branch, strconv.Itoa(i)), passes: i == 0}
			if i > 0 {
				p.cause = causeOf(r.spec, r.spec.tried[m.number])
			}
			push("pr", p)
		}
		push("main", plan{at: at, event: "push", branch: "main", title: m.title + " (#" + strconv.Itoa(m.number) + ")", actor: m.author, pr: m.number, sha: shaOf(r.full, "main", strconv.Itoa(m.number))})
	}
	for _, h := range r.spec.nightly {
		push("main", plan{at: ago(h), event: "schedule", branch: "main", title: "Every night", actor: "", sha: shaOf(r.full, "nightly", fmt.Sprint(h))})
	}
	for i, h := range r.spec.releases {
		at := tidy(ago(h), rng)
		tag := fmt.Sprintf("v1.%d.0", 24-i)
		push("release", plan{at: at, event: "push", branch: tag, title: "Release " + tag, actor: r.spec.merges[0].author, sha: shaOf(r.full, tag)})
	}
	return out
}

func (r *simRepo) headOf(pr prSpec) string { return cmp.Or(pr.stuck, r.pushed(pr, 0)) }

func (r *simRepo) pushed(pr prSpec, before int) string {
	if before == 0 && pr.sha != "" {
		return pr.sha
	}
	return shaOf(r.full, pr.branch, strconv.Itoa(before))
}

func (c causeSpec) hits(p plan) bool {
	switch p.event {
	case "push":
		return slices.Contains(c.main, p.pr)
	case "schedule":
		return slices.ContainsFunc(c.nights, func(h float64) bool { return p.at.Equal(ago(h)) })
	}
	return false
}

func matches(c causeSpec, p plan) bool {
	if !p.flow.has(c.job) {
		return false
	}
	if c.hits(p) {
		return true
	}
	days := now.Sub(p.at).Hours() / 24
	if days > c.from || days < c.to {
		return false
	}
	switch c.on {
	case "pr":
		return p.event == "pull_request"
	case "main":
		return p.branch == "main"
	case "release":
		return p.flow.on == "release"
	}
	return true
}

func (f workflowSpec) has(job string) bool {
	return slices.ContainsFunc(f.jobs, func(j jobSpec) bool { return j.name == job })
}

func (r *simRepo) strike(p plan, rng *rand.Rand) *causeSpec {
	if p.cause != nil {
		if p.flow.has(p.cause.job) {
			return p.cause
		}
		return nil
	}
	for i := range r.spec.causes {
		c := &r.spec.causes[i]
		if p.passes && c.rate < 0.9 || !matches(*c, p) || !c.hits(p) && rng.Float64() >= c.rate {
			continue
		}
		return c
	}
	return nil
}

func (r *simRepo) decide(plans []plan, rng *rand.Rand) []plan {
	var twins []plan
	for i := range plans {
		p := &plans[i]
		told := p.cause != nil
		p.cause = r.strike(*p, rng)
		switch {
		case p.cause != nil && p.cause.flaky:
			twin := *p
			twin.cause, twin.passes = nil, true
			twin.at = p.at.Add(-time.Duration(26+rng.IntN(30)) * time.Minute)
			twins = append(twins, twin)
		case p.cause == nil && !told && !p.passes && p.event == "pull_request":
			p.stops = rng.Float64() < 0.13
		}
	}
	return append(plans, twins...)
}

func (r *simRepo) simulate() {
	rng := rngOf(r.full)
	plans := r.decide(r.plans(rng), rng)
	slices.SortStableFunc(plans, func(a, b plan) int { return b.at.Compare(a.at) })
	plans = slices.DeleteFunc(plans, func(p plan) bool { return p.at.Before(start) || p.at.After(now) })
	if len(plans) > rowsPerRepo {
		plans = plans[:rowsPerRepo]
	}
	next := map[string]int{}
	for i := range plans {
		p := &plans[i]
		if _, ok := next[p.flow.name]; !ok {
			next[p.flow.name] = p.flow.number
		}
		p.number = next[p.flow.name]
		next[p.flow.name]--
	}
	seen := map[int64]bool{}
	for i, p := range plans {
		id := int64(newestID) + int64(p.at.Sub(newest).Seconds()*17)
		for seen[id] {
			id--
		}
		if fixed := r.spec.ids[p.sha+"/"+p.flow.name]; fixed != 0 {
			id = fixed
		}
		seen[id] = true
		r.runs = append(r.runs, r.build(p, id, rngOf(r.full, p.flow.name, strconv.Itoa(len(plans)-i))))
	}
}

func queueOf(labels []string, t time.Time, rng *rand.Rand) float64 {
	busy := t.Weekday() != time.Saturday && t.Weekday() != time.Sunday && t.Hour() >= 13 && t.Hour() < 18
	outage := t.After(ago(74.9)) && t.Before(ago(71.6))
	jitter := math.Exp(rng.NormFloat64() * 0.45)
	switch {
	case slices.Contains(labels, "macos-latest"):
		if busy {
			return min(1150, 210*jitter)
		}
		return 24 * jitter
	case slices.Contains(labels, "self-hosted"):
		if busy {
			return 95 * jitter
		}
		return 3 * jitter
	case slices.Contains(labels, "ubuntu-latest-8-cores"):
		return 31 * jitter
	case slices.Contains(labels, "windows-latest"):
		return 12 * jitter
	case outage:
		return 260 * jitter
	}
	return 6 * jitter
}

func at(t time.Time, s float64) time.Time {
	return t.Add(time.Duration(s * float64(time.Second))).Truncate(time.Second)
}

func (r *simRepo) build(p plan, id int64, rng *rand.Rand) *simRun {
	daysAgo := now.Sub(p.at).Hours() / 24
	pace := p.flow.drift(daysAgo) * math.Exp(rng.NormFloat64()*0.05)
	created := p.at.Truncate(time.Second)
	run := model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: r.full, ID: id, Attempt: 1}, Number: p.number, Workflow: p.flow.name,
		WorkflowPath: ".github/workflows/" + p.flow.name + ".yml", Event: p.event, Branch: p.branch, SHA: p.sha, Title: p.title, Actor: p.actor,
		URL: "https://github.com/" + r.full + "/actions/runs/" + strconv.FormatInt(id, 10), CreatedAt: created, ObservedAt: now,
	}
	begun := created
	run.StartedAt = &begun
	luck := rngOf(r.full, strconv.FormatInt(id, 10))
	if r.spec.name != rootRepo && p.event == "pull_request" && p.cause == nil && !p.exact && !p.stops && luck.IntN(rerunsOneIn) == 0 {
		run.Attempt, run.CreatedAt = 2, created.Add(-time.Duration(11+luck.IntN(14))*time.Minute)
	}
	cold := !p.exact && luck.Float64() < missed
	ends := map[string]time.Time{}
	bad := map[string]bool{}
	var last time.Time
	beat := tempo{pace: pace, exact: p.exact, stopAt: now, stops: p.stops, rng: rng}
	if p.stops {
		beat.stopAt = at(created, 120+rng.Float64()*240)
	}
	first, gap := 3.0, 2.0
	if p.exact {
		first, gap = 0, 0
	}
	causes := make([]*causeSpec, len(p.flow.jobs))
	for i, spec := range p.flow.jobs {
		if cold {
			spec = spec.withoutCache()
		}
		j := model.Job{
			ID: id*100 + int64(i), Name: spec.name, Group: spec.group, Index: spec.index, Labels: spec.labels, Needs: spec.needs, TimeoutMinutes: spec.timeout,
			OS: model.JobOS(model.Job{Labels: spec.labels}), URL: run.URL + "/job/" + strconv.FormatInt(id*100+int64(i), 10),
		}
		ready, blocked := at(created, first), false
		for name, end := range ends {
			if !spec.waitsFor(name) {
				continue
			}
			blocked = blocked || bad[name]
			if end = at(end, gap); end.After(ready) {
				ready = end
			}
		}
		j.CreatedAt = ready
		if blocked && spec.gate == "" {
			j.Status, j.Conclusion = model.StatusCompleted, model.ConclusionSkipped
			j.CompletedAt = &ready
			bad[spec.name], ends[spec.name] = true, ready
			run.Jobs = append(run.Jobs, j)
			continue
		}
		begin := at(ready, queueOf(spec.labels, ready, rng))
		if p.exact {
			begin = at(ready, spec.waits)
		}
		if spec.labels[0] == "self-hosted" {
			j.RunnerName, j.RunnerGroup = spec.labels[len(spec.labels)-1], "Default"
		} else {
			j.RunnerName, j.RunnerGroup = "GitHub Actions "+strconv.Itoa(100+rng.IntN(900)), "GitHub Actions"
		}
		switch {
		case blocked:
			causes[i] = &causeSpec{job: spec.name, step: spec.gate}
		case p.cause != nil && p.cause.job == spec.name:
			causes[i] = p.cause
		}
		r.fill(&j, spec, causes[i], begin, beat)
		end := begin
		if j.CompletedAt != nil {
			end = *j.CompletedAt
		} else {
			end = now.Add(time.Hour)
		}
		if j.Conclusion != "" && j.Conclusion != model.ConclusionSuccess {
			bad[spec.name] = true
		}
		ends[spec.name] = end
		if end.After(last) {
			last = end
		}
		run.Jobs = append(run.Jobs, j)
	}
	r.close(&run, last)
	out := &simRun{run: run, plan: p, cause: p.cause, logs: map[int64]string{}}
	for i, j := range run.Jobs {
		if p.flow.log != nil {
			out.logs[j.ID] = p.flow.log(run, j, p.flow.jobs[i], causes[i])
			continue
		}
		out.logs[j.ID] = logOf(r.full, run, j, p.cause)
	}
	return out
}

func (r *simRepo) close(run *model.Run, last time.Time) {
	open, started, failed, stopped := false, false, false, false
	for _, j := range run.Jobs {
		open = open || j.Status != model.StatusCompleted
		started = started || j.StartedAt != nil
		failed = failed || j.Conclusion == model.ConclusionFailure || j.Conclusion == model.ConclusionTimedOut
		stopped = stopped || j.Conclusion == model.ConclusionCancelled
	}
	run.UpdatedAt = now
	switch {
	case open && started:
		run.Status = model.StatusInProgress
		return
	case open:
		run.Status = model.StatusQueued
		return
	}
	run.Status, run.Conclusion = model.StatusCompleted, model.ConclusionSuccess
	if failed {
		run.Conclusion = model.ConclusionFailure
	} else if stopped {
		run.Conclusion = model.ConclusionCancelled
	}
	run.UpdatedAt, run.CompletedAt = last, &last
}

func (r *simRepo) fill(j *model.Job, spec jobSpec, cause *causeSpec, begin time.Time, beat tempo) {
	if begin.After(beat.stopAt) {
		if beat.stops {
			j.Status, j.Conclusion, j.CompletedAt = model.StatusCompleted, model.ConclusionCancelled, &beat.stopAt
			return
		}
		j.Status = model.StatusQueued
		return
	}
	j.StartedAt = &begin
	limit := time.Time{}
	if spec.timeout > 0 {
		limit = begin.Add(time.Duration(spec.timeout) * time.Minute)
	}
	t, failed := begin, false
	for i, s := range spec.steps {
		step := model.Step{Number: i + 1, Name: s.name, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess}
		closing := strings.HasPrefix(s.name, "Post ") || s.name == "Complete job" || slices.Contains(spec.always, s.name)
		if failed && !closing {
			step.Conclusion = model.ConclusionSkipped
			j.Steps = append(j.Steps, step)
			continue
		}
		hit := cause != nil && cause.step == s.name
		from, to := t, at(t, beat.lasts(s.s, hit && cause.ends == "" && spec.gate == ""))
		if hit && cause.ends == "timed_out" && !limit.IsZero() {
			to = limit
		}
		step.StartedAt = &from
		if to.After(beat.stopAt) {
			if beat.stops {
				end := beat.stopAt
				step.Conclusion, step.CompletedAt = model.ConclusionCancelled, &end
				j.Steps = append(j.Steps, step)
				j.Status, j.Conclusion, j.CompletedAt = model.StatusCompleted, model.ConclusionCancelled, &end
				return
			}
			step.Status, step.Conclusion = model.StatusInProgress, ""
			j.Steps = append(j.Steps, step)
			for k := i + 1; k < len(spec.steps); k++ {
				j.Steps = append(j.Steps, model.Step{Number: k + 1, Name: spec.steps[k].name, Status: model.StatusQueued})
			}
			j.Status = model.StatusInProgress
			return
		}
		step.CompletedAt = &to
		if hit {
			failed = true
			step.Conclusion = model.ConclusionFailure
			if cause.ends == "timed_out" {
				step.Conclusion = model.ConclusionTimedOut
			}
		}
		t = to
		j.Steps = append(j.Steps, step)
	}
	j.Status, j.Conclusion, j.CompletedAt = model.StatusCompleted, model.ConclusionSuccess, &t
	if failed {
		j.Conclusion = model.ConclusionFailure
		if cause.ends == "timed_out" {
			j.Conclusion = model.ConclusionTimedOut
		}
	}
}

func samplesOf(j model.Job, spec jobSpec) []model.Sample {
	if spec.cores == 0 || j.StartedAt == nil {
		return nil
	}
	end := now
	if j.CompletedAt != nil {
		end = *j.CompletedAt
	}
	rng := rngOf(strconv.FormatInt(j.ID, 10))
	total := uint64(spec.cores) * 4 << 30
	var out []model.Sample
	for t := *j.StartedAt; !t.After(end); t = t.Add(20 * time.Second) {
		cpu, mem := 9+4*rng.Float64(), 22.0
		for _, s := range j.Steps {
			if s.StartedAt == nil || t.Before(*s.StartedAt) || s.CompletedAt != nil && t.After(*s.CompletedAt) {
				continue
			}
			if s.CompletedAt == nil || s.CompletedAt.Sub(*s.StartedAt) > time.Minute {
				cpu, mem = spec.cpu+5*rng.NormFloat64(), spec.mem+2*rng.NormFloat64()
			}
		}
		cpu, mem = max(1, min(100, cpu)), max(8, min(99, mem))
		used := uint64(mem / 100 * float64(total))
		out = append(out, model.Sample{
			JobID: j.ID, Seq: int64(len(out) + 1), T: t, Cores: spec.cores, CPUPct: cpu, CPUUser: cpu * 0.86, CPUSystem: cpu * 0.14, Load1: cpu / 100 * float64(spec.cores),
			MemTotal: total, MemUsed: used, MemAvailable: total - used, DiskReadBps: 2 << 20, DiskWriteBps: 6 << 20, DiskFree: 18 << 30, NetRxBps: 1 << 18, NetTxBps: 1 << 16,
			PSICPU: max(0, cpu-82), PSIMemory: max(0, mem-91), PSIIO: 1,
		})
	}
	return out
}

func byStart(runs []*simRun) {
	slices.SortStableFunc(runs, func(a, b *simRun) int {
		return cmp.Or(b.run.CreatedAt.Compare(a.run.CreatedAt), cmp.Compare(b.run.ID, a.run.ID))
	})
}
