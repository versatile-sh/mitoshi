package progress

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

var outputAction = []byte(`"Action":"output"`)

type event struct {
	Action  string
	Package string
	Test    string
	Elapsed float64
}

type goJSON struct {
	total   int
	done    int
	failed  int
	current string
	tasks   taskBuffer
}

func newGoJSON(total int) *goJSON { return &goJSON{total: total} }

func parseEvent(line []byte) (event, bool) {
	if len(line) == 0 || line[0] != '{' || bytes.Contains(line, outputAction) {
		return event{}, false
	}
	var e event
	if json.Unmarshal(line, &e) != nil {
		return event{}, false
	}
	return e, true
}

func topLevel(test string) bool { return test != "" && !strings.Contains(test, "/") }

func (g *goJSON) feed(line []byte) {
	e, ok := parseEvent(line)
	if !ok {
		return
	}
	if t, ok := taskOf(e, model.TaskTest); ok {
		g.tasks.add(t)
	}
	if !topLevel(e.Test) {
		return
	}
	switch e.Action {
	case "run":
		g.current = e.Test
	case "pass", "skip":
		g.done++
		g.clear(e.Test)
	case "fail":
		g.done++
		g.failed++
		g.clear(e.Test)
	}
}

func (g *goJSON) drainTasks() []model.Task { return g.tasks.drain() }

func (g *goJSON) clear(test string) {
	if g.current == test {
		g.current = ""
	}
}

func (g *goJSON) snapshot() model.TestProgress {
	return model.TestProgress{Runner: "go test", Done: g.done, Total: g.total, Failed: g.failed, Current: g.current}
}
