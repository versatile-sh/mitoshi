package progress

import (
	"bytes"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/junit"
	"github.com/versatile-sh/mitoshi/internal/model"
)

var runnerNames = map[string]string{
	FormatTAP:     "tap",
	FormatLibtest: "cargo test",
	FormatTRX:     "dotnet test",
	FormatJest:    "jest",
	FormatJUnit:   "junit",
}

type eventParser struct {
	p       junit.LineParser
	runner  string
	tracker *tracker
	total   int
	planned int
	done    int
	failed  int
	current string
	tasks   taskBuffer
}

func newEventParser(format string, total int, tr *tracker) *eventParser {
	return &eventParser{p: junit.NewLineParser(format), runner: runnerNames[format], tracker: tr, total: total}
}

func (e *eventParser) ownsLive() {}

func (e *eventParser) feed(line []byte) {
	for _, ev := range e.p.Feed(line) {
		e.apply(ev)
	}
}

func (e *eventParser) flush() {
	for _, ev := range e.p.Flush() {
		e.apply(ev)
	}
}

func (e *eventParser) apply(ev junit.Event) {
	if ev.Planned > 0 {
		e.planned += ev.Planned
		return
	}
	c := ev.Case
	if ev.Started {
		e.current = c.Name
		e.tracker.begin(c.Suite, c.Name)
		return
	}
	outcome, status := outcomeOf(c.Status)
	if ev.Top {
		e.done++
		if outcome == model.OutcomeFail {
			e.failed++
		}
		if e.current == c.Name {
			e.current = ""
		}
	}
	if ev.Container {
		return
	}
	e.tracker.end(c.Suite, c.Name, outcome, c.DurationS, ev.Output)
	e.tasks.add(model.Task{Name: taskName(c), Kind: model.TaskTest, DurationS: c.DurationS, Status: status})
}

func (e *eventParser) drainTasks() []model.Task { return e.tasks.drain() }

func (e *eventParser) snapshot() model.TestProgress {
	total := max(e.planned, e.total, e.done)
	return model.TestProgress{Runner: e.runner, Done: e.done, Total: total, Failed: e.failed, Current: e.current}
}

func outcomeOf(s model.TestStatus) (outcome, task string) {
	switch s {
	case model.TestFailed, model.TestError:
		return model.OutcomeFail, "fail"
	case model.TestSkipped:
		return model.OutcomeSkip, "skip"
	}
	return model.OutcomePass, "pass"
}

func taskName(c model.TestCase) string {
	if c.Suite == "" {
		return c.Name
	}
	return c.Suite + " " + c.Name
}

func (t *Tailer) pollReport(data []byte) {
	res, err := junit.ParseResults(t.format, bytes.NewReader(data))
	if err != nil {
		return
	}
	failed := 0
	if t.seen == nil {
		t.seen = map[string]bool{}
	}
	for _, r := range res {
		outcome, status := outcomeOf(r.Case.Status)
		if outcome == model.OutcomeFail {
			failed++
		}
		k := r.Case.Suite + "\x00" + r.Case.Name + "\x00" + status + "\x00" + formatDuration(r.Case.DurationS)
		if t.seen[k] {
			continue
		}
		t.seen[k] = true
		t.junit.add(model.Task{Name: taskName(r.Case), Kind: model.TaskTest, DurationS: r.Case.DurationS, Status: status})
		t.live.addExternal(r.Case.Suite, r.Case.Name, outcome, r.Case.DurationS, r.Output)
	}
	t.last = model.TestProgress{Runner: runnerNames[t.format], Done: len(res), Total: max(t.opts.Total, len(res)), Failed: failed}
	t.have = true
}

func formatDuration(d float64) string { return strconv.FormatFloat(d, 'g', -1, 64) }
