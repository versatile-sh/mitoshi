// Package progress turns the output of test runners into model.TestProgress by tailing the file the runner is teed into.
package progress

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Supported formats of Options.Format; empty or auto detects from the first bytes.
const (
	FormatAuto   = "auto"
	FormatGoJSON = "gojson"
	FormatVTC    = "vtc"
	FormatJUnit  = "junit"
)

const (
	maxChunk     = 4 << 20
	maxJUnitFile = 32 << 20
)

// Options configures a Tailer; Total is the expected number of tests (0 when unknown), PlanPath and Shard feed the vtc adapter.
type Options struct {
	Path     string
	Format   string
	Total    int
	PlanPath string
	Shard    int
	Now      func() time.Time
}

type lineParser interface {
	feed(line []byte)
	snapshot() model.TestProgress
}

// Tailer reads a growing test output file incrementally and reports the latest progress.
type Tailer struct {
	opts    Options
	format  string
	parser  lineParser
	offset  int64
	partial []byte
	modTime time.Time
	size    int64
	last    model.TestProgress
	have    bool
	seen    map[string]bool
	junit   taskBuffer
	live    *tracker
}

// NewTailer returns a Tailer for o; the file may not exist yet.
func NewTailer(o Options) *Tailer {
	f := o.Format
	if f == FormatAuto {
		f = ""
	}
	return &Tailer{opts: o, format: f, live: newTracker(o.Now)}
}

// Tests returns the per-test batch since the previous call, or nil when nothing changed or no test event was seen yet.
// The caller sets JobID.
func (t *Tailer) Tests() *model.TestBatch {
	if t.live == nil {
		return nil
	}
	p := t.last
	if !t.have {
		p = model.TestProgress{}
	}
	runner := p.Runner
	if runner == "" {
		runner = "go test"
	}
	return t.live.batch(runner, p.Done, p.Total, p.Failed)
}

// Poll reads what was appended since the last call and returns the latest progress, or nil before any test output was seen.
// Tasks holds only the packages, tests and targets that finished since the previous call, at most 100, slowest kept.
func (t *Tailer) Poll() *model.TestProgress {
	p := t.poll()
	if p == nil {
		return nil
	}
	if src, ok := t.parser.(taskSource); ok {
		p.Tasks = src.drainTasks()
	}
	if t.format == FormatJUnit {
		p.Tasks = t.junit.drain()
	}
	return p
}

func (t *Tailer) poll() *model.TestProgress {
	if t.opts.Path == "" {
		return nil
	}
	st, err := os.Stat(t.opts.Path)
	if err != nil || st.IsDir() {
		return t.current()
	}
	if t.format == FormatJUnit {
		t.pollJUnit(st)
		return t.current()
	}
	if st.Size() < t.offset {
		t.reset()
	}
	if st.Size() == t.offset {
		return t.current()
	}
	t.pollLines(st.Size())
	if t.format == FormatJUnit {
		t.pollJUnit(st)
	}
	return t.current()
}

func (t *Tailer) current() *model.TestProgress {
	if !t.have {
		return nil
	}
	p := t.last
	return &p
}

func (t *Tailer) reset() {
	t.offset = 0
	t.partial = t.partial[:0]
	t.parser = nil
	t.live = newTracker(t.opts.Now)
	t.have = false
	t.seen = nil
	if t.opts.Format == "" || t.opts.Format == FormatAuto {
		t.format = ""
	}
}

func (t *Tailer) pollLines(size int64) {
	f, err := os.Open(t.opts.Path)
	if err != nil {
		return
	}
	defer f.Close()
	n := size - t.offset
	if n > maxChunk {
		n = maxChunk
	}
	buf := make([]byte, n)
	got, err := f.ReadAt(buf, t.offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return
	}
	buf = buf[:got]
	t.offset += int64(got)
	data := buf
	if len(t.partial) > 0 {
		data = append(t.partial, buf...)
	}
	t.partial = nil
	if t.format == "" {
		if head := bytes.TrimSpace(data); len(head) > 0 {
			t.format = detect(head)
		}
	}
	if t.format == FormatJUnit {
		return
	}
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			t.partial = append([]byte(nil), data...)
			break
		}
		t.consume(data[:i])
		data = data[i+1:]
	}
	if t.format == FormatJUnit {
		return
	}
	if t.parser != nil {
		t.last = t.parser.snapshot()
		t.have = true
	}
}

func (t *Tailer) consume(line []byte) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 || t.format == FormatJUnit {
		return
	}
	if t.format == "" {
		t.format = detect(line)
		if t.format == FormatJUnit {
			return
		}
	}
	if t.parser == nil {
		t.parser = t.newParser()
	}
	t.parser.feed(line)
	t.live.feed(line)
}

func (t *Tailer) newParser() lineParser {
	if t.format == FormatVTC {
		if units, err := loadShardUnits(t.opts.PlanPath, t.opts.Shard); err == nil && len(units) > 0 {
			return newVTC(units)
		}
	}
	return newGoJSON(t.opts.Total)
}

func detect(line []byte) string {
	if line[0] == '<' {
		return FormatJUnit
	}
	return FormatGoJSON
}

func (t *Tailer) pollJUnit(st os.FileInfo) {
	if st.Size() == t.size && st.ModTime().Equal(t.modTime) {
		return
	}
	t.size, t.modTime = st.Size(), st.ModTime()
	if st.Size() > maxJUnitFile {
		return
	}
	data, err := os.ReadFile(t.opts.Path)
	if err != nil {
		return
	}
	var cases []junitCase
	t.last, cases = parseJUnitCases(data, t.opts.Total)
	if t.seen == nil {
		t.seen = map[string]bool{}
	}
	for i, task := range t.last.Tasks {
		key := task.Name + "\x00" + strconv.FormatFloat(task.DurationS, 'g', -1, 64)
		if !t.seen[key] {
			t.seen[key] = true
			t.junit.add(task)
			t.live.addExternal(cases[i].pkg, cases[i].name, task.Status, task.DurationS)
		}
	}
	t.last.Tasks = nil
	t.have = true
}
