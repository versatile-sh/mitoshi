package progress

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/redact"
)

const (
	maxTracked     = 2000
	maxPending     = 4 * model.MaxBatchResults
	heartbeatEvery = 10 * time.Second
)

type fullEvent struct {
	Time       time.Time
	Action     string
	Package    string
	ImportPath string
	Test       string
	Elapsed    float64
	Output     string
}

type lineRing struct {
	lines []string
	next  int
}

func (r *lineRing) push(s string) {
	if len(r.lines) < model.MaxResultOutput {
		r.lines = append(r.lines, s)
		return
	}
	r.lines[r.next] = s
	r.next = (r.next + 1) % model.MaxResultOutput
}

func (r *lineRing) list() []string {
	if r == nil {
		return nil
	}
	out := make([]string, 0, len(r.lines))
	out = append(out, r.lines[r.next:]...)
	return append(out, r.lines[:r.next]...)
}

type runningTest struct {
	pkg, name string
	start     time.Time
	pausedAt  time.Time
	pausedFor time.Duration
	out       lineRing
}

func (r *runningTest) elapsed(now time.Time) float64 {
	end := now
	if !r.pausedAt.IsZero() {
		end = r.pausedAt
	}
	return max(end.Sub(r.start)-r.pausedFor, 0).Seconds()
}

type tracker struct {
	now      func() time.Time
	running  map[string]*runningTest
	pkgOut   map[string]*lineRing
	pending  []model.TestResult
	seq      int64
	batchSeq int64
	dropped  int
	sent     int
	seen     bool
	suite    bool
	rev      int
	lastSig  string
	lastSent time.Time
}

func newTracker(now func() time.Time) *tracker {
	if now == nil {
		now = time.Now
	}
	return &tracker{now: now, running: map[string]*runningTest{}, pkgOut: map[string]*lineRing{}}
}

func parseFull(line []byte) (fullEvent, bool) {
	if len(line) == 0 || line[0] != '{' {
		return fullEvent{}, false
	}
	var e fullEvent
	if json.Unmarshal(line, &e) != nil {
		return fullEvent{}, false
	}
	return e, true
}

func key(pkg, test string) string { return pkg + "\x00" + test }

func (t *tracker) feed(line []byte) {
	e, ok := parseFull(bytes.TrimSpace(line))
	if !ok {
		return
	}
	at := e.Time
	if at.IsZero() {
		at = t.now()
	}
	switch e.Action {
	case "run":
		t.start(e, at)
	case "pause":
		if r := t.running[key(e.Package, e.Test)]; r != nil && r.pausedAt.IsZero() {
			r.pausedAt = at
		}
	case "cont":
		if r := t.running[key(e.Package, e.Test)]; r != nil && !r.pausedAt.IsZero() {
			r.pausedFor += max(at.Sub(r.pausedAt), 0)
			r.pausedAt = time.Time{}
		}
	case "output", "build-output":
		t.output(e)
	case "pass", "fail", "skip":
		t.finish(e, at)
	case "build-fail":
		t.buildFail(e, at)
	}
}

func (t *tracker) start(e fullEvent, at time.Time) {
	if e.Test == "" || len(e.Test) > model.MaxTestNameLen || len(t.running) >= maxTracked {
		return
	}
	t.seen = true
	t.running[key(e.Package, e.Test)] = &runningTest{pkg: e.Package, name: e.Test, start: at}
}

func (t *tracker) output(e fullEvent) {
	line := strings.TrimRight(e.Output, "\r\n")
	if line == "" {
		return
	}
	if len(line) > model.MaxOutputLine {
		line = line[:model.MaxOutputLine]
	}
	pkg := e.Package
	if e.Action == "build-output" {
		pkg = e.ImportPath
	}
	if e.Test != "" {
		if r := t.running[key(pkg, e.Test)]; r != nil {
			r.out.push(line)
		}
		return
	}
	r := t.pkgOut[pkg]
	if r == nil {
		if len(t.pkgOut) >= maxTracked {
			return
		}
		r = &lineRing{}
		t.pkgOut[pkg] = r
	}
	r.push(line)
}

func (t *tracker) finish(e fullEvent, at time.Time) {
	if e.Package == "" {
		return
	}
	t.seen = true
	outcome := e.Action
	if e.Test == "" {
		t.finishPackage(e, at, outcome)
		return
	}
	k := key(e.Package, e.Test)
	r := t.running[k]
	delete(t.running, k)
	dur := e.Elapsed
	if dur <= 0 && r != nil {
		dur = r.elapsed(at)
	}
	var out []string
	if outcome == model.OutcomeFail && r != nil {
		out = scrub(r.out.list())
	}
	t.add(model.TestResult{Pkg: e.Package, Name: e.Test, Outcome: outcome, DurationS: dur, At: at, Output: out})
}

func (t *tracker) finishPackage(e fullEvent, at time.Time, outcome string) {
	rest := make([]*runningTest, 0)
	for k, r := range t.running {
		if r.pkg == e.Package {
			rest = append(rest, r)
			delete(t.running, k)
		}
	}
	if outcome == model.OutcomeFail {
		sort.Slice(rest, func(i, j int) bool { return rest[i].name < rest[j].name })
		for _, r := range rest {
			t.add(model.TestResult{Pkg: r.pkg, Name: r.name, Outcome: model.OutcomeFail, DurationS: r.elapsed(at), At: at, Output: scrub(r.out.list())})
		}
	}
	var out []string
	if outcome == model.OutcomeFail {
		out = scrub(t.pkgOut[e.Package].list())
	}
	delete(t.pkgOut, e.Package)
	t.add(model.TestResult{Pkg: e.Package, Outcome: outcome, DurationS: e.Elapsed, At: at, Output: out})
}

func (t *tracker) buildFail(e fullEvent, at time.Time) {
	t.seen = true
	pkg := e.ImportPath
	if pkg == "" {
		pkg = e.Package
	}
	out := scrub(t.pkgOut[pkg].list())
	delete(t.pkgOut, pkg)
	t.add(model.TestResult{Pkg: pkg, Outcome: model.OutcomeFail, At: at, Output: out})
}

func scrub(lines []string) []string {
	if len(lines) == 0 {
		return nil
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = redact.Redact(l)
	}
	return out
}

func (t *tracker) add(r model.TestResult) {
	t.seq++
	r.Seq = t.seq
	if t.sent >= model.MaxJobResultsSent && r.Outcome != model.OutcomeFail && r.DurationS < model.SlowResultKeptS {
		t.dropped++
		return
	}
	t.sent++
	t.pending = append(t.pending, r)
	if len(t.pending) > maxPending+model.MaxBatchResults {
		t.trim(maxPending)
	}
}

func (t *tracker) addExternal(pkg, name, outcome string, dur float64, out []string) {
	t.seen = true
	if outcome != model.OutcomeFail {
		out = nil
	}
	t.add(model.TestResult{Pkg: pkg, Name: name, Outcome: outcome, DurationS: dur, At: t.now(), Output: scrub(out)})
}

func (t *tracker) begin(pkg, name string) {
	t.start(fullEvent{Package: pkg, Test: name}, t.now())
}

func (t *tracker) end(pkg, name, outcome string, dur float64, out []string) {
	k := key(pkg, name)
	if r := t.running[k]; r != nil && dur <= 0 {
		dur = r.elapsed(t.now())
	}
	delete(t.running, k)
	t.addExternal(pkg, name, outcome, dur, out)
}

func (t *tracker) trim(limit int) {
	kept, dropped := model.TrimResults(t.pending, limit, t.suite)
	t.pending, t.dropped = kept, t.dropped+dropped
}

func (t *tracker) capOutput() {
	total := 0
	for _, r := range t.pending {
		for _, l := range r.Output {
			total += len(l)
		}
	}
	for i := 0; i < len(t.pending) && total > model.MaxBatchOutput; i++ {
		for _, l := range t.pending[i].Output {
			total -= len(l)
		}
		t.pending[i].Output = nil
	}
}

func (t *tracker) signature(running []model.LiveTest, done, total, failed int) string {
	var b strings.Builder
	for _, r := range running {
		b.WriteString(r.Pkg)
		b.WriteByte(0)
		b.WriteString(r.Name)
		if r.Paused {
			b.WriteByte(1)
		}
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "%d/%d/%d/%d", done, total, failed, t.rev)
	return b.String()
}

func (t *tracker) list(now time.Time) []model.LiveTest {
	running := make([]model.LiveTest, 0, len(t.running))
	for _, r := range t.running {
		running = append(running, model.LiveTest{Pkg: r.pkg, Name: r.name, ElapsedS: r.elapsed(now), Paused: !r.pausedAt.IsZero()})
	}
	sort.Slice(running, func(i, j int) bool {
		if running[i].ElapsedS != running[j].ElapsedS {
			return running[i].ElapsedS > running[j].ElapsedS
		}
		return key(running[i].Pkg, running[i].Name) < key(running[j].Pkg, running[j].Name)
	})
	return running
}

func (t *tracker) batch(runner string, done, total, failed int) *model.TestBatch {
	if !t.seen {
		return nil
	}
	now := t.now()
	running := t.list(now)
	more := 0
	if len(running) > model.MaxLiveRunning {
		more = len(running) - model.MaxLiveRunning
		running = running[:model.MaxLiveRunning]
	}
	sig := t.signature(running, done, total, failed)
	if len(t.pending) == 0 && sig == t.lastSig && now.Sub(t.lastSent) < heartbeatEvery {
		return nil
	}
	t.lastSig, t.lastSent = sig, now
	t.trim(model.MaxBatchResults)
	t.capOutput()
	t.batchSeq++
	b := &model.TestBatch{
		Seq: t.batchSeq, T: now, Runner: runner, Done: done, Total: total, Failed: failed,
		Running: running, RunningMore: more, Finished: t.pending, Dropped: t.dropped,
	}
	t.pending = nil
	return b
}
