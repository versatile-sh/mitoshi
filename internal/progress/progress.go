// Package progress turns the output of test runners into model.TestProgress by tailing the file the runner is teed into.
package progress

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/junit"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// Supported formats of Options.Format; empty or auto detects from the first bytes.
const (
	FormatAuto    = "auto"
	FormatGoJSON  = "gojson"
	FormatVTC     = "vtc"
	FormatJUnit   = "junit"
	FormatTRX     = junit.FormatTRX
	FormatJest    = junit.FormatJest
	FormatTAP     = junit.FormatTAP
	FormatLibtest = junit.FormatLibtest
)

const (
	maxChunk     = 4 << 20
	maxLine      = 1 << 20
	maxJUnitFile = 32 << 20
	sniffWait    = 64 << 10
	headBytes    = 256
)

// Options configures a Tailer; Total is the expected number of tests (0 when unknown), PlanPath and Shard feed the vtc adapter.
// Since is when the job was first watched: a browser suite whose last line is older belongs to an earlier job.
type Options struct {
	Path     string
	Format   string
	Total    int
	PlanPath string
	Shard    int
	Since    time.Time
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
	skip    bool
	head    []byte
	file    os.FileInfo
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
	if !knownFormat(f) {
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
	b := t.live.batch(runner, p.Done, p.Total, p.Failed)
	if s, ok := t.parser.(suiteSource); ok && b != nil {
		b.Suite = s.state()
	}
	return b
}

// Suite returns where the browser suite stands with the specs that run and that ended, or nil when the file is not the progress file of one.
func (t *Tailer) Suite() *model.SuiteState {
	s, ok := t.parser.(suiteSource)
	if !ok || !t.have {
		return nil
	}
	out := s.state()
	running := t.live.list(t.live.now())
	out.Running, out.Finished = running[:min(len(running), model.MaxLiveRunning)], s.results()
	return out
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
	if t.isDoc() {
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
	if t.isDoc() {
		t.pollDoc(st)
		return t.current()
	}
	if st.Size() < t.offset || (t.file != nil && !os.SameFile(t.file, st)) {
		t.reset()
	}
	t.file = st
	if st.Size() == t.offset {
		t.flushParser()
		return t.current()
	}
	t.pollLines(st.Size())
	if t.isDoc() {
		t.pollDoc(st)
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
	t.offset, t.partial, t.skip, t.head = 0, nil, false, nil
	if _, ok := t.parser.(suiteSource); ok {
		return
	}
	t.parser = nil
	t.live = newTracker(t.opts.Now)
	t.have = false
	t.seen = nil
	if !knownFormat(t.opts.Format) {
		t.format = ""
	}
}

func (t *Tailer) pollLines(size int64) {
	f, err := os.Open(t.opts.Path)
	if err != nil {
		return
	}
	defer f.Close()
	if t.replaced(f) {
		t.reset()
	}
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
	if t.offset == 0 {
		t.head = bytes.Clone(buf[:min(got, headBytes)])
	}
	t.offset += int64(got)
	data := buf
	if len(t.partial) > 0 {
		data = append(t.partial, buf...)
	}
	t.partial = nil
	if t.format == "" {
		if head := bytes.TrimSpace(data); len(head) > 0 {
			t.format = detect(head, bytes.IndexByte(data, '\n') >= 0)
			if t.format == "" {
				t.partial = append([]byte(nil), data...)
				return
			}
		}
	}
	if t.isDoc() {
		return
	}
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			if t.skip = t.skip || len(data) > maxLine; !t.skip {
				t.partial = append([]byte(nil), data...)
			}
			break
		}
		if !t.skip && i <= maxLine {
			t.consume(data[:i])
		}
		t.skip = false
		data = data[i+1:]
	}
	if t.parser == nil {
		return
	}
	if s, ok := t.parser.(suiteSource); ok && s.idle() {
		return
	}
	t.last, t.have = t.parser.snapshot(), true
}

func (t *Tailer) replaced(f *os.File) bool {
	if t.offset == 0 {
		return false
	}
	now := make([]byte, len(t.head))
	n, err := f.ReadAt(now, 0)
	return (err == nil || errors.Is(err, io.EOF)) && !bytes.Equal(now[:n], t.head)
}

func (t *Tailer) consume(line []byte) {
	raw := bytes.TrimRight(line, "\r")
	line = bytes.TrimSpace(line)
	if len(line) == 0 || t.isDoc() {
		return
	}
	if t.format == "" {
		if t.format = detect(line, true); t.format == "" {
			t.format = FormatGoJSON
		}
		if t.isDoc() {
			return
		}
	}
	if t.parser == nil {
		t.parser = t.newParser()
	}
	if _, own := t.parser.(liveOwner); own {
		t.parser.feed(raw)
		return
	}
	t.parser.feed(line)
	t.live.feed(line)
}

type liveOwner interface{ ownsLive() }

type suiteSource interface {
	idle() bool
	state() *model.SuiteState
	results() []model.TestResult
}

type flusher interface{ flush() }

func (t *Tailer) flushParser() {
	if f, ok := t.parser.(flusher); ok {
		f.flush()
		t.last = t.parser.snapshot()
	}
}

func (t *Tailer) isDoc() bool {
	return t.format == FormatJUnit || t.format == FormatTRX || t.format == FormatJest
}

func knownFormat(f string) bool {
	switch f {
	case FormatGoJSON, FormatVTC, FormatJUnit, FormatTRX, FormatJest, FormatTAP, FormatLibtest, FormatSpecs:
		return true
	}
	return false
}

func (t *Tailer) newParser() lineParser {
	if t.format == FormatVTC {
		if units, err := loadShardUnits(t.opts.PlanPath, t.opts.Shard); err == nil && len(units) > 0 {
			return newVTC(units)
		}
	}
	if t.format == FormatTAP || t.format == FormatLibtest {
		return newEventParser(t.format, t.opts.Total, t.live)
	}
	if t.format == FormatSpecs {
		return newSpecs(t.opts.Since, t.live)
	}
	return newGoJSON(t.opts.Total)
}

func detect(head []byte, complete bool) string {
	if isSpecs(head) {
		return FormatSpecs
	}
	if f := junit.Detect(head); f != "" {
		return f
	}
	if head[0] == '{' && !complete && len(head) < sniffWait {
		return ""
	}
	return FormatGoJSON
}

func (t *Tailer) pollDoc(st os.FileInfo) {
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
	if t.format != FormatJUnit {
		t.pollReport(data)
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
			t.live.addExternal(cases[i].pkg, cases[i].name, task.Status, task.DurationS, nil)
		}
	}
	t.last.Tasks = nil
	t.have = true
}
