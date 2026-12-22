package e2ereport

import (
	"bytes"
	"cmp"
	"encoding/json/v2"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	maxGoOutput  = 32 << 10
	maxGoPending = 16 << 20
	maxGoBuilds  = 200
	goBuild      = "(build failed)"
	goMain       = "TestMain"
	goStopped    = "The package stopped while this test ran."
)

var (
	goHead  = regexp.MustCompile(`^\s*\{[^\n]*"Action"\s*:\s*"[a-z-]+"`)
	goPlace = regexp.MustCompile(`^\s*([^\s:]+\.go):(\d+)(?::\d+)?: ?`)
	goFrame = regexp.MustCompile(`^(?:===|---|\s+---) |^(?:PASS|FAIL|ok|exit status)\b`)
	goTrace = regexp.MustCompile(`(?m)^\s*Error Trace:\s+(?:.*/)?([^\s/:]+\.go):(\d+)`)
	goSaid  = regexp.MustCompile(`(?ms)^\s*Error:\s+(.*?)(?:^\s*(?:Test|Messages):|\z)`)
)

type goEvent struct {
	Time        time.Time
	Action      string
	Package     string
	Test        string
	Output      string
	OutputType  string
	ImportPath  string
	FailedBuild string
	Elapsed     *float64
}

type goTest struct {
	output, errors []byte
	child          rawError
}

type goPackage struct {
	start  time.Time
	tests  map[string]*goTest
	output []byte
	failed bool
	cached bool
}

type goDecoder struct {
	unit     *unit
	packages map[string]*goPackage
	builds   map[string][]byte
	pending  int
	ended    int
}

func decodeGo(r io.Reader, m *room) (*Report, error) {
	out := &Report{Framework: model.StackGo, Source: model.E2ESourceGoJSON}
	d := goDecoder{unit: newUnit(out, m), packages: map[string]*goPackage{}, builds: map[string][]byte{}}
	d.unit.raw = true
	raw, large := int64(0), false
	err := eachLine(io.TeeReader(r, writerFunc(func(p []byte) { raw += int64(len(p)) })), func(line []byte) {
		if large = large || raw > maxLog; large || len(line) == 0 || line[0] != '{' {
			return
		}
		var e goEvent
		if json.Unmarshal(line, &e) == nil && e.Action != "" {
			d.event(e)
		}
	})
	if err != nil {
		return nil, err
	}
	if large {
		out.note(model.SkipTooLarge, 1)
	}
	open := len(d.packages)
	for _, name := range sortedKeys(d.packages) {
		d.stop(name, d.packages[name], false)
	}
	switch {
	case len(out.Tests) == 0 && d.ended == 0:
		return nil, ErrNotAReport
	case slices.ContainsFunc(out.Tests, func(t model.E2ETestRecord) bool { return t.Test.Outcome == model.E2EFailed }):
		out.Status = model.E2EAttemptFailed
	case open > 0:
		out.Status = model.E2EAttemptInterrupted
	default:
		out.Status = model.E2EAttemptPassed
	}
	d.unit.finish()
	return out, nil
}

type writerFunc func([]byte)

func (f writerFunc) Write(p []byte) (int, error) {
	f(p)
	return len(p), nil
}

func (d *goDecoder) event(e goEvent) {
	if e.Package == "" {
		if e.Action == "build-output" && (d.builds[e.ImportPath] != nil || len(d.builds) < maxGoBuilds) {
			d.builds[e.ImportPath] = tail(d.builds[e.ImportPath], e.Output)
		}
		return
	}
	p := d.packages[e.Package]
	if p == nil {
		if len(d.packages) >= maxUnits {
			return
		}
		p = &goPackage{start: e.Time.UTC(), tests: map[string]*goTest{}}
		d.packages[e.Package] = p
	}
	if e.Test == "" {
		d.about(p, e)
		return
	}
	t := p.tests[e.Test]
	if t == nil {
		if len(p.tests) >= maxUnits {
			return
		}
		t = &goTest{}
		p.tests[e.Test] = t
	}
	switch e.Action {
	case "output":
		d.print(t, e)
	case "pass", "fail", "skip":
		d.end(p, t, e)
	}
}

func (d *goDecoder) print(t *goTest, e goEvent) {
	if e.OutputType == "frame" || d.pending > maxGoPending || goFrame.MatchString(e.Output) {
		return
	}
	before := len(t.output) + len(t.errors)
	if strings.HasPrefix(e.OutputType, "error") && len(t.errors) < maxGoOutput {
		t.errors = append(t.errors, e.Output...)
	}
	t.output = tail(t.output, e.Output)
	d.pending += len(t.output) + len(t.errors) - before
}

func tail(held []byte, more string) []byte {
	if held = append(held, more...); len(held) > 2*maxGoOutput {
		held = slices.Clone(held[len(held)-maxGoOutput:])
	}
	return held
}

func (d *goDecoder) about(p *goPackage, e goEvent) {
	switch e.Action {
	case "output":
		p.cached = p.cached || strings.HasSuffix(e.Output, "\t(cached)\n")
		if e.OutputType != "frame" {
			p.output = tail(p.output, e.Output)
		}
	case "pass", "fail", "skip":
		if e.Action == "fail" {
			if fault, name, ok := d.packageFault(p, e); ok {
				d.stop(e.Package, p, true)
				d.unit.add(unitCase{spec: e.Package, titles: []string{name}, status: model.E2EAttemptFailed, faults: faults(fault)})
			}
		}
		d.stop(e.Package, p, e.Action == "fail")
		if d.ended++; e.Elapsed == nil || e.Action == "skip" || p.cached {
			return
		}
		if took := time.Duration(*e.Elapsed * float64(time.Second)); d.unit.clocks[SpecKey("", e.Package)] == nil {
			d.unit.ran("", e.Package, p.start, took)
		} else {
			d.unit.whole.add(p.start, took)
		}
	}
}

func (d *goDecoder) packageFault(p *goPackage, e goEvent) (fault rawError, name string, ok bool) {
	if e.FailedBuild != "" || bytes.Contains(p.output, []byte("[build failed]")) {
		text := string(d.builds[e.FailedBuild])
		if strings.HasPrefix(text, "# ") {
			_, text, _ = strings.Cut(text, "\n")
		}
		fault = goPlaced(cmp.Or(strings.TrimSpace(text), strings.TrimSpace(string(p.output))))
		return fault, goBuild, true
	}
	if p.failed || len(p.tests) > 0 {
		return rawError{}, "", false
	}
	return goFault(nil, p.output), goMain, true
}

func (d *goDecoder) stop(name string, p *goPackage, failed bool) {
	for _, test := range slices.Backward(sortedKeys(p.tests)) {
		t := p.tests[test]
		c := unitCase{spec: name, titles: []string{test}, status: model.E2EAttemptInterrupted}
		if failed {
			c.status, c.faults = model.E2EAttemptFailed, faults(d.fault(t, goStopped))
		}
		d.unit.add(c)
		d.pending -= len(t.output) + len(t.errors)
	}
	delete(d.packages, name)
}

func (d *goDecoder) end(p *goPackage, t *goTest, e goEvent) {
	c := unitCase{spec: e.Package, titles: []string{e.Test}, status: model.E2EAttemptPassed}
	if e.Elapsed != nil {
		c.took = ptr(millis(*e.Elapsed * 1000))
	}
	switch e.Action {
	case "skip":
		c.status = model.E2EAttemptSkipped
	case "fail":
		p.failed = true
		fault := d.fault(t, "")
		c.status, c.faults = model.E2EAttemptFailed, faults(fault)
		for above, _, ok := cutLast(e.Test, "/"); ok; above, _, ok = cutLast(above, "/") {
			if parent := p.tests[above]; parent != nil {
				parent.child = cmp.Or(parent.child, fault)
				break
			}
		}
	}
	d.unit.add(c)
	d.pending -= len(t.output) + len(t.errors)
	delete(p.tests, e.Test)
}

func cutLast(s, sep string) (before, after string, found bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}

func (d *goDecoder) fault(t *goTest, otherwise string) rawError {
	e := goFault(t.errors, t.output)
	if len(t.errors) == 0 && t.child != (rawError{}) && !strings.HasPrefix(e.message, "panic: ") {
		return t.child
	}
	e.message = cmp.Or(e.message, otherwise)
	return e
}

func (r *Report) explainGo(e rawError) rawError {
	if e.message != "Failed" || r.Source != model.E2ESourceJUnit {
		return e
	}
	var said []byte
	for l := range strings.Lines(e.stack) {
		if !goFrame.MatchString(l) || strings.Contains(l, "[build failed]") {
			said = append(said, l...)
		}
	}
	got := goFault(nil, said)
	got.stack = cmp.Or(got.stack, e.stack)
	return got
}

func (r *Report) blameSubtests() {
	silent := map[digest]int{}
	each := func(visit func(i int, spec, title string, last *model.E2EAttempt)) {
		for i := range r.Tests {
			if t := &r.Tests[i]; t.Test.Outcome == model.E2EFailed && len(t.Attempts) > 0 && len(t.Test.TitlePath) == 1 {
				visit(i, t.Test.Spec, t.Test.TitlePath[0], &t.Attempts[len(t.Attempts)-1])
			}
		}
	}
	each(func(i int, spec, title string, last *model.E2EAttempt) {
		if len(last.Errors) == 0 || last.Errors[0].Message == "" {
			silent[digestOf(spec, title)] = i
		}
	})
	if len(silent) == 0 {
		return
	}
	each(func(_ int, spec, title string, last *model.E2EAttempt) {
		if len(last.Errors) == 0 || last.Errors[0].Message == "" {
			return
		}
		for above, _, ok := cutLast(title, "/"); ok; above, _, ok = cutLast(above, "/") {
			i, found := silent[digestOf(spec, above)]
			if !found {
				continue
			}
			for j := range r.Tests[i].Attempts {
				if a := &r.Tests[i].Attempts[j]; a.Status == model.E2EAttemptFailed {
					a.Errors = slices.Clone(last.Errors)
				}
			}
			delete(silent, digestOf(spec, above))
		}
	})
}

func goFault(errs, output []byte) rawError {
	text := string(output)
	if at := panicAt(text); at >= 0 {
		first, _, _ := strings.Cut(text[at:], "\n")
		first = strings.TrimSuffix(strings.TrimSuffix(first, " [recovered, repanicked]"), " [recovered]")
		return rawError{message: first, stack: text}
	}
	if m := goSaid.FindStringSubmatch(text); m != nil {
		e := rawError{message: unindent(m[1]), stack: text}
		if at := goTrace.FindStringSubmatch(text); at != nil {
			e.file, e.line = at[1], leading(at[2])
		}
		return e
	}
	said := string(errs)
	if said == "" {
		said = lastSaid(text)
	}
	e := goPlaced(said)
	e.stack = text
	return e
}

func panicAt(text string) int {
	if strings.HasPrefix(text, "panic: ") {
		return 0
	}
	if i := strings.Index(text, "\npanic: "); i >= 0 {
		return i + 1
	}
	return -1
}

func lastSaid(text string) string {
	from, at := 0, 0
	for l := range strings.Lines(text) {
		if goPlace.MatchString(l) {
			from = at
		}
		at += len(l)
	}
	return text[from:]
}

func goPlaced(text string) rawError {
	text = strings.TrimRight(text, " \n\t")
	m := goPlace.FindStringSubmatch(text)
	if m == nil {
		return rawError{message: textx.Clip(strings.TrimSpace(text), maxMessage), stack: text}
	}
	return rawError{message: textx.Clip(unindent(text[len(m[0]):]), maxMessage), file: m[1], line: leading(m[2])}
}

func unindent(text string) string {
	lines := strings.Split(strings.TrimRight(text, " \n\t"), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.Join(lines, "\n")
}
