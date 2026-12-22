package progress

import (
	"bytes"
	"cmp"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxSpecs     = 10000
	maxSpecTests = 2000
	clockSlack   = time.Second
	untitled     = "(no title)"
)

type tally struct{ passed, failed, flaky, skipped, notRun int }

func (t *tally) add(o model.E2EOutcome) {
	switch o {
	case model.E2EPassed:
		t.passed++
	case model.E2EFailed:
		t.failed++
	case model.E2EFlaky:
		t.flaky++
	case model.E2ESkipped:
		t.skipped++
	case model.E2ENotRun:
		t.notRun++
	}
}

func (t tally) plus(o tally) tally {
	return tally{t.passed + o.passed, t.failed + o.failed, t.flaky + o.flaky, t.skipped + o.skipped, t.notRun + o.notRun}
}

func (t tally) totals() model.E2ETotals {
	return model.E2ETotals{
		Tests: t.passed + t.failed + t.flaky + t.skipped + t.notRun, Passed: t.passed, Failed: t.failed, Flaky: &t.flaky, Skipped: t.skipped, NotRun: &t.notRun,
	}
}

type specFile struct {
	name    string
	seen    int
	settled int
	running bool
	outcome model.E2EOutcome
	from    int
	order   int
	at      time.Time
	took    float64
	told    bool
	tests   tally
	trouble []model.SuiteTest
	more    int
}

type specs struct {
	tracker *tracker
	since   time.Time
	fresh   bool
	held    []model.TestResult

	runner        string
	shard, shards int
	announced     bool
	ended         bool
	status        string

	files map[string]*specFile
	order int
	tasks taskBuffer

	round   int
	base    int
	blind   bool
	given   *int
	begun   bool
	decided bool
}

func newSpecs(since time.Time, tr *tracker) *specs {
	s := &specs{tracker: tr, since: since, runner: model.SuiteSpec, round: 1}
	tr.suite = true
	s.forget()
	return s
}

func (s *specs) ownsLive() {}

func (s *specs) idle() bool { return !s.fresh }

func (s *specs) drainTasks() []model.Task { return s.tasks.drain() }

func (s *specs) forget() {
	s.files, s.held, s.tasks = map[string]*specFile{}, nil, taskBuffer{}
	s.base, s.blind, s.given, s.begun, s.decided = 0, false, nil, false, true
	s.tracker.dropped = 0
	clear(s.tracker.running)
}

func (s *specs) feed(line []byte) {
	l, ok := parseSpecLine(bytes.TrimSpace(line))
	if !ok || (l.Type != lineStart && l.Type != lineSpec && l.Type != lineEnd) {
		return
	}
	now := s.tracker.now()
	at, err := time.Parse(time.RFC3339Nano, l.At)
	old := err == nil && at.Add(clockSlack).Before(s.since)
	if err != nil || at.After(now) {
		at = now
	}
	switch l.Type {
	case lineStart:
		if !s.fresh {
			s.forget()
		}
		s.start(l)
	case lineSpec:
		s.spec(l, at)
	case lineEnd:
		s.ended, s.status = true, e2ereport.SuiteStatus(l.Status)
		s.rest()
	}
	if !s.fresh && !old {
		s.fresh = true
		for _, r := range s.held {
			s.tracker.add(r)
		}
		s.held = nil
	}
	s.tracker.seen = s.fresh
	s.tracker.rev++
}

func (s *specs) start(l specLine) {
	if s.decided && s.begun {
		if s.given == nil {
			s.blind = true
		} else {
			s.base += *s.given
		}
	}
	s.given, s.begun, s.decided = nil, false, s.known() == 0
	if l.Specs != nil && *l.Specs >= 0 {
		n := whole(*l.Specs)
		s.given = &n
	}
	s.runner = model.SuiteSpec
	if l.Runner == model.E2ECypress || l.Runner == model.E2EPlaywright {
		s.runner = l.Runner
	}
	s.shard, s.shards = e2ereport.SuiteShards(whole(l.Shard), whole(l.Shards))
	s.announced, s.ended, s.status = false, false, ""
	s.rest()
}

func (s *specs) rest() {
	for _, f := range s.files {
		f.running = false
	}
	clear(s.tracker.running)
}

func (s *specs) known() int {
	n := 0
	for _, f := range s.files {
		if f.seen == s.round {
			n++
		}
	}
	return n
}

func (s *specs) file(name string) *specFile {
	f := s.files[name]
	if f == nil && len(s.files) < maxSpecs {
		f = &specFile{name: name}
		s.files[name] = f
	}
	return f
}

func (s *specs) spec(l specLine, at time.Time) {
	name, outcome := e2ereport.SpecPath(l.Spec), model.E2EOutcome(l.Status)
	final := outcome == model.E2EPassed || outcome == model.E2EFailed || outcome == model.E2ENotRun
	if name == "" || (!final && l.Status != specRunning) {
		return
	}
	f := s.file(name)
	if f == nil {
		s.tracker.dropped++
		return
	}
	if !s.decided && f.seen == s.round {
		s.round++
		s.base, s.blind = 0, false
	}
	s.decided, s.begun, s.ended, s.status = true, true, false, ""
	f.seen, f.running = s.round, !final
	if f.running {
		s.announced = true
		s.tracker.start(fullEvent{Test: name}, at)
		return
	}
	delete(s.tracker.running, key("", name))
	s.settle(f, l, outcome, at)
}

func (s *specs) settle(f *specFile, l specLine, outcome model.E2EOutcome, at time.Time) {
	s.order++
	f.settled, f.order, f.outcome, f.from = s.round, s.order, outcome, whole(l.FromAttempt)
	f.told, f.tests, f.trouble, f.more = l.Tests != nil, tally{}, nil, 0
	names := map[string]int{}
	for i, t := range l.Tests {
		got, ok := e2ereport.SuiteOutcome(t.Status)
		if !ok {
			continue
		}
		f.tests.add(got)
		if i < maxSpecTests {
			s.test(f, t, got, at, names)
			continue
		}
		s.tracker.dropped++
		if got == model.E2EFailed || got == model.E2EFlaky {
			f.more++
		}
	}
	ms := millis(l.DurationMS)
	if outcome == model.E2EFailed && f.tests.failed == 0 {
		f.trouble = slices.Insert(f.trouble, 0, model.SuiteTest{Spec: f.name, Outcome: outcome, DurationMS: ms, FromAttempt: f.from, At: at})
	}
	if over := len(f.trouble) - model.MaxSuiteTrouble; over > 0 {
		f.trouble, f.more = slices.Clone(f.trouble[:model.MaxSuiteTrouble]), f.more+over
	}
	f.at, f.took = at, 0
	if f.from == 0 && outcome != model.E2ENotRun {
		f.took = seconds(ms)
		s.tasks.add(model.Task{Name: f.name, Kind: model.TaskTest, DurationS: f.took, Status: plain(outcome)})
	}
	s.emit(f.result())
}

func (f *specFile) result() model.TestResult {
	return model.TestResult{Seq: int64(f.order), Pkg: f.name, Outcome: plain(f.outcome), DurationS: f.took, At: f.at, FromAttempt: f.from}
}

func (s *specs) results() []model.TestResult {
	out := []model.TestResult{}
	for _, f := range s.files {
		if f.settled > 0 {
			out = append(out, f.result())
		}
	}
	slices.SortFunc(out, func(a, b model.TestResult) int { return cmp.Compare(a.Seq, b.Seq) })
	return out[max(len(out)-model.MaxSuiteEnded, 0):]
}

func (s *specs) test(f *specFile, t specTest, outcome model.E2EOutcome, at time.Time, names map[string]int) {
	titles, project, ms := e2ereport.Titles(t.Title), e2ereport.Project(t.Project), millis(t.DurationMS)
	if len(titles) == 0 {
		titles = []string{untitled}
	}
	name := model.SuiteTestName(project, titles)
	if names[name]++; names[name] > 1 {
		titles[len(titles)-1] += e2ereport.Nth(names[name])
		name = model.SuiteTestName(project, titles)
	}
	if outcome == model.E2EFailed || outcome == model.E2EFlaky {
		x := model.SuiteTest{Spec: f.name, Project: project, Title: titles, Outcome: outcome, DurationMS: ms, FromAttempt: f.from, At: at}
		if t.Retries != nil {
			n := whole(*t.Retries)
			x.Retries = &n
		}
		f.trouble = append(f.trouble, x)
	}
	if f.from == 0 {
		s.emit(model.TestResult{Pkg: f.name, Name: name, Outcome: plain(outcome), DurationS: seconds(ms), At: at})
	}
}

func plain(o model.E2EOutcome) string {
	switch o {
	case model.E2EFailed:
		return model.OutcomeFail
	case model.E2ESkipped, model.E2ENotRun:
		return model.OutcomeSkip
	}
	return model.OutcomePass
}

func (s *specs) emit(r model.TestResult) {
	switch {
	case s.fresh:
		s.tracker.add(r)
	case len(s.held) < maxPending:
		s.held = append(s.held, r)
	default:
		s.tracker.dropped++
	}
}

func (s *specs) snapshot() model.TestProgress {
	p := model.TestProgress{Runner: s.runner}
	for _, f := range s.files {
		if f.settled != s.round || f.running {
			continue
		}
		p.Done++
		if f.outcome == model.E2EFailed {
			p.Failed++
		}
		if f.from > 0 {
			p.Carried++
		}
	}
	total, blind := s.base, s.blind || (s.decided && s.given == nil)
	if s.decided && s.given != nil {
		total += *s.given
	}
	if !blind {
		p.Total = max(total, s.known())
	}
	if running := s.tracker.list(s.tracker.now()); len(running) > 0 {
		p.Current = running[0].Name
	}
	return p
}

func (s *specs) state() *model.SuiteState {
	out := &model.SuiteState{Shard: s.shard, Shards: s.shards, Together: !s.announced && !s.ended, Ended: s.ended, Status: s.status}
	var sum tally
	var bad []*specFile
	for _, f := range s.files {
		if f.settled == 0 {
			continue
		}
		if f.settled == s.round && !f.running {
			if f.outcome == model.E2ENotRun {
				out.NotRun++
			}
			if f.from > 0 {
				out.Carried++
			}
		}
		if f.told {
			out.Specs++
		} else if f.outcome != model.E2ENotRun {
			out.SpecsOnly++
		}
		sum = sum.plus(f.tests)
		out.TroubleMore += f.more
		if len(f.trouble) > 0 {
			bad = append(bad, f)
		}
	}
	out.Tests = sum.totals()
	slices.SortFunc(bad, func(a, b *specFile) int { return cmp.Compare(b.order, a.order) })
	for _, f := range bad {
		room := min(model.MaxSuiteTrouble-len(out.Trouble), len(f.trouble))
		out.Trouble = append(out.Trouble, f.trouble[:room]...)
		out.TroubleMore += len(f.trouble) - room
	}
	return out
}
