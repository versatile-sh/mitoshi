package replay

import (
	"archive/zip"
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/bounded"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const (
	oldestTrace = 7
	newestTrace = 10

	maxParts     = 40
	maxEventText = 512 << 20
	maxEventLine = 48 << 20
	maxTree      = 16 << 20
	maxCalls     = 20_000
	maxShots     = 100_000
	maxFrames    = 20_000
	maxLoads     = 30_000
	maxLines     = 3_000
	maxFaults    = 20
	maxStack     = 8
	maxLog       = 40
	maxStacks    = 4 << 20
)

type part struct {
	origin   string
	shift    float64
	version  int
	tool     string
	browser  string
	language string
	wall     float64
	mono     float64
	size     [2]int
	dark     bool
}

type call struct {
	id, parent, step string
	part             int
	library          bool
	start, end       float64
	closed           bool
	class, method    string
	title, subtitle  string
	api, group       string
	given            params
	fault            string
	failed           bool
	stack            []site
	log              []string
	point            *Point
	shots            [3]int
	named            *named
}

type named struct{ kind, name, target string }

type params struct{ selector, locator, url, value, text, key string }

type site struct {
	file         string
	line, column int
}

type shot struct {
	part       int
	call       string
	phase      int
	frame      string
	url        string
	doctype    bool
	main       bool
	secret     bool
	dark       bool
	time       float64
	width      int
	height     int
	tree, over span
	place      int
	root       int
	point      *Point
}

func (s shot) held() bool { return s.tree.size > 0 || s.root > 0 }

type picture struct {
	at            float64
	width, height int
	name          string
}

type load struct {
	part    int
	at      float64
	frame   string
	name    string
	mime    string
	request Request
	key     string
}

type trace struct {
	tool   string
	x      *zipfetch.Index
	kept   *keeper
	values int64
	left   int64

	parts    []part
	calls    []*call
	byID     map[callKey]*call
	shots    []shot
	frames   map[frameKey][]int
	pictures []picture
	loads    []load
	byURL    map[string][]int
	lines    []Line
	lineAt   []float64
	faults   []string
	cut      map[string]bool
}

type callKey struct {
	part int
	id   string
}

type frameKey struct {
	part  int
	frame string
}

const (
	phaseBefore = iota
	phaseAction
	phaseAfter
)

func newTrace(tool string, kept *keeper, left int64) *trace {
	return &trace{
		tool: tool, kept: kept, left: left, byID: map[callKey]*call{}, frames: map[frameKey][]int{}, byURL: map[string][]int{}, cut: map[string]bool{},
	}
}

func readTrace(ctx context.Context, f zipfetch.File, kept *keeper, left int64) (*trace, error) {
	x, err := zipfetch.NewIndex(f)
	switch {
	case errors.Is(err, zip.ErrFormat), errors.Is(err, zipfetch.ErrTooManyEntries):
		return nil, ErrDamaged
	case err != nil:
		return nil, err
	}
	t := newTrace("playwright", kept, left)
	t.x = x
	var names []string
	for _, e := range x.Entries {
		if strings.HasSuffix(e.Name, ".trace") && !strings.Contains(e.Name, "/") {
			names = append(names, e.Name)
		}
	}
	if len(names) == 0 {
		return nil, ErrUnknown
	}
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(b2i(b == "test.trace"), b2i(a == "test.trace")) })
	if len(names) > maxParts {
		names = names[:maxParts]
		t.cut[PartSteps] = true
	}
	for _, name := range names {
		if err := t.part(ctx, name); err != nil {
			return nil, err
		}
	}
	return t, kept.flush()
}

func holdsSteps(r *Replay) error {
	if len(r.Steps) == 0 {
		return ErrDamaged
	}
	return nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (t *trace) part(ctx context.Context, name string) error {
	rc, err := t.x.Open(name, t.left)
	if err != nil {
		return notThere(err)
	}
	defer func() { _ = rc.Close() }()
	at := len(t.parts)
	t.parts = append(t.parts, part{})
	in := &eventReader{ctx: ctx, in: bufio.NewReaderSize(rc, 256<<10), divert: func(line []byte) (bool, error) {
		if !bytes.Contains(line[:min(len(line), 64)], []byte(`"frame-snapshot"`)) {
			return false, nil
		}
		return true, t.page(at, line)
	}}
	err = t.events(in, at)
	t.left -= in.read
	if in.long {
		t.cut[PartPages] = true
	}
	if err != nil {
		if cut := readFailure(ctx, err); cut != nil {
			return cut
		}
		t.cut[PartSteps] = true
	}
	base := strings.TrimSuffix(name, ".trace")
	if name == "test.trace" {
		return nil
	}
	if err := t.network(ctx, base+".network", at); err != nil {
		return err
	}
	return t.stacks(ctx, base+".stacks", at)
}

func readFailure(ctx context.Context, err error) error {
	var version *VersionError
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.As(err, &version):
		return version
	case errors.Is(err, errKeeper):
		return err
	}
	return nil
}

type eventReader struct {
	ctx    context.Context
	in     *bufio.Reader
	divert func(line []byte) (bool, error)
	line   []byte
	held   []byte
	long   bool
	read   int64
}

func (r *eventReader) Read(p []byte) (int, error) {
	for len(r.line) == 0 {
		line, err := r.next()
		if err != nil {
			return 0, err
		}
		if r.divert != nil {
			taken, err := r.divert(line)
			if err != nil {
				return 0, err
			}
			if taken {
				continue
			}
		}
		r.line = line
	}
	n := copy(p, r.line)
	r.line = r.line[n:]
	return n, nil
}

func (r *eventReader) next() ([]byte, error) {
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	r.held = r.held[:0]
	skip := false
	for {
		piece, err := r.in.ReadSlice('\n')
		r.read += int64(len(piece))
		if err == nil && len(r.held) == 0 && !skip {
			return piece, nil
		}
		if skip = skip || len(r.held)+len(piece) > maxEventLine; !skip {
			r.held = append(r.held, piece...)
		}
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case err != nil && !errors.Is(err, io.EOF), err != nil && len(r.held) == 0:
			return nil, err
		case skip:
			r.long = true
			return []byte("\n"), nil
		}
		return r.held, nil
	}
}

func (t *trace) events(in io.Reader, at int) error {
	j := bounded.NewJSON(in, true, &t.values)
	for first := true; j.Err == nil; first = false {
		e := event{given: params{}}
		j.Object(func(name []byte) { e.member(j, string(name)) })
		if j.Err != nil {
			break
		}
		if first && e.kind != "context-options" {
			return &VersionError{Oldest: oldestTrace, Newest: newestTrace}
		}
		if err := t.event(at, &e); err != nil {
			return err
		}
	}
	if errors.Is(j.Err, io.EOF) {
		return nil
	}
	return j.Err
}

type event struct {
	kind                            string
	version                         int
	origin, browser, tool, language string
	wall, mono                      float64
	size                            [2]int
	dark                            bool

	id, parent, step, class, method, group, title, subtitle, api string
	time, start, end                                             float64
	given                                                        params
	fault                                                        fault
	stack                                                        []site
	message, text, level                                         string
	args                                                         []string
	where                                                        string
	point                                                        *Point
	file                                                         string
	swap                                                         float64
	width, height                                                int
}

type fault struct {
	name, message, stack string
	set                  bool
}

func (f fault) text() string {
	switch {
	case f.message == "":
		return f.stack
	case f.name != "" && f.name != "Error" && !strings.HasPrefix(f.message, f.name):
		return f.name + ": " + f.message
	}
	return f.message
}

func readFault(j *bounded.JSON) fault {
	f := fault{set: !j.Null()}
	if !j.IsObject() {
		f.message = j.Text(maxError)
		return f
	}
	j.Object(func(name []byte) {
		switch string(name) {
		case "name":
			f.name = j.Text(maxTitle)
		case "message":
			f.message = j.Text(maxError)
		case "stack":
			f.stack = j.Text(maxError)
		case "error":
			if inner := readFault(j); inner.set {
				f = inner
			}
		case "value":
			if f.message == "" && !j.IsObject() {
				f.message = j.Text(maxError)
			}
		}
	})
	return f
}

func (e *event) member(j *bounded.JSON, name string) {
	switch name {
	case "type":
		e.kind = j.Text(maxWord)
	case "version":
		e.version = j.Integer()
	case "origin":
		e.origin = j.Text(maxWord)
	case "browserName":
		e.browser = j.Text(maxWord)
	case "playwrightVersion":
		e.tool = j.Text(maxWord)
	case "sdkLanguage":
		e.language = j.Text(maxWord)
	case "wallTime":
		e.wall = j.Number()
	case "monotonicTime":
		e.mono = j.Number()
	case "options":
		e.options(j)
	case "callId":
		e.id = j.Text(maxWord)
	case "parentId":
		e.parent = j.Text(maxWord)
	case "stepId":
		e.step = j.Text(maxWord)
	case "startTime":
		e.start = j.Number()
	case "endTime":
		e.end = j.Number()
	case "time", "timestamp":
		e.time = j.Number()
	case "class":
		e.class = j.Text(maxWord)
	case "method":
		e.method = j.Text(maxWord)
	case "group":
		e.group = j.Text(maxWord)
	case "title":
		e.title = j.Text(maxTitle)
	case "subtitle":
		e.subtitle = j.Text(maxTitle)
	case "apiName":
		e.api = j.Text(maxTitle)
	case "params":
		e.parameters(j)
	case "error":
		e.fault = readFault(j)
	case "stack":
		e.places(j)
	case "message":
		e.message = j.Text(maxError)
	case "text":
		e.text = j.Text(maxText)
	case "args":
		j.List(func() {
			j.Object(func(name []byte) {
				if string(name) == "preview" && len(e.args) < maxPrinted {
					e.args = append(e.args, j.Text(maxText))
				}
			})
		})
	case "messageType":
		e.level = j.Text(maxWord)
	case "location":
		e.where = readWhere(j)
	case "point":
		e.point = readPoint(j)
	case "file", "sha1":
		e.file = j.Text(maxTitle)
	case "frameSwapWallTime":
		e.swap = j.Number()
	case "width":
		e.width = pixelsOf(j)
	case "height":
		e.height = pixelsOf(j)
	}
}

func pixelsOf(j *bounded.JSON) int { return min(max(j.Integer(), 0), 100_000) }

func (e *event) options(j *bounded.JSON) {
	j.Object(func(name []byte) {
		switch string(name) {
		case "viewport":
			j.Object(func(name []byte) {
				switch string(name) {
				case "width":
					e.size[0] = pixelsOf(j)
				case "height":
					e.size[1] = pixelsOf(j)
				}
			})
		case "colorScheme":
			e.dark = j.Text(maxWord) == "dark"
		}
	})
}

func (e *event) parameters(j *bounded.JSON) {
	j.Object(func(name []byte) {
		switch string(name) {
		case "selector":
			e.given.selector = j.Text(maxTitle)
		case "locator":
			e.given.locator = j.Text(maxTitle)
		case "url":
			e.given.url = j.Text(maxAddress)
		case "value":
			e.given.value = j.Text(maxTitle)
		case "text":
			e.given.text = j.Text(maxTitle)
		case "key":
			e.given.key = j.Text(maxWord)
		case "error":
			e.fault = readFault(j)
		}
	})
}

func (e *event) places(j *bounded.JSON) {
	j.List(func() {
		var s site
		j.Object(func(name []byte) {
			switch string(name) {
			case "file":
				s.file = j.Text(maxAddress)
			case "line":
				s.line = j.Integer()
			case "column":
				s.column = j.Integer()
			}
		})
		if s.file != "" && len(e.stack) < maxStack {
			e.stack = append(e.stack, s)
		}
	})
}

func readWhere(j *bounded.JSON) string {
	address, at := "", 0
	j.Object(func(name []byte) {
		switch string(name) {
		case "url":
			address = j.Text(maxAddress)
		case "lineNumber":
			at = j.Integer()
		}
	})
	return where(address, at)
}

func readPoint(j *bounded.JSON) *Point {
	if !j.IsObject() {
		return nil
	}
	p := Point{X: -1, Y: -1}
	j.Object(func(name []byte) {
		switch string(name) {
		case "x":
			p.X = j.Number()
		case "y":
			p.Y = j.Number()
		}
	})
	if !(p.X >= 0 && p.Y >= 0 && p.X < 1e6 && p.Y < 1e6) {
		return nil
	}
	return &p
}

func (t *trace) event(at int, e *event) error {
	p := &t.parts[at]
	switch e.kind {
	case "context-options":
		if e.version < oldestTrace || e.version > newestTrace {
			return &VersionError{Version: e.version, Tool: word(e.tool), Oldest: oldestTrace, Newest: newestTrace}
		}
		*p = part{
			origin: e.origin, shift: e.wall - e.mono, version: e.version, tool: word(e.tool), browser: word(e.browser), language: e.language,
			wall: e.wall, mono: e.mono, size: e.size, dark: e.dark,
		}
	case "before":
		if len(t.calls) >= maxCalls {
			t.cut[PartSteps] = true
			return nil
		}
		c := &call{
			id: e.id, parent: e.parent, step: cmp.Or(e.step, e.id), part: at, library: p.origin != "testRunner", start: e.start + p.shift, class: e.class,
			method: e.method, title: e.title, subtitle: e.subtitle, api: e.api, group: e.group, given: e.given, stack: e.stack,
		}
		t.calls = append(t.calls, c)
		t.byID[callKey{at, e.id}] = c
	case "input", "after", "log":
		if c := t.byID[callKey{at, e.id}]; c != nil {
			c.add(e, p.shift)
		}
	case "event":
		if e.method == "pageError" {
			t.line(Line{Level: "error", Text: message(cmp.Or(e.fault.stack, e.fault.text()), maxText), Where: e.where, Uncaught: true}, e.time+p.shift)
		}
	case "console":
		text := e.text
		if len(e.args) > 0 && strings.Contains(e.args[0], "%") {
			text = printed(e.args[0], e.args[1:])
		}
		t.line(Line{Level: level(e.level), Text: message(text, maxText), Where: e.where}, e.time+p.shift)
	case "stdout", "stderr":
		if text := message(e.text, maxText); text != "" {
			t.line(Line{Level: map[bool]string{true: "error", false: "log"}[e.kind == "stderr"], Text: text, Test: true}, e.time+p.shift)
		}
	case "error":
		if text := message(e.message, maxError); text != "" && len(t.faults) < maxFaults && !slices.Contains(t.faults, text) {
			t.faults = append(t.faults, text)
		}
	case "screencast-frame":
		t.picture(p, e)
	}
	return nil
}

func (c *call) add(e *event, shift float64) {
	switch e.kind {
	case "input":
		c.point = cmp.Or(e.point, c.point)
	case "log":
		if text := message(e.message, maxTitle); text != "" && len(c.log) < maxLog {
			c.log = append(c.log, text)
		}
	case "after":
		c.end, c.closed = e.end+shift, true
		c.point = cmp.Or(c.point, e.point)
		if e.fault.set {
			c.failed, c.fault = true, message(e.fault.text(), maxError)
		}
	}
}

func (t *trace) line(l Line, at float64) {
	if len(t.lines) >= maxLines {
		t.cut[PartConsole] = true
		return
	}
	t.lines, t.lineAt = append(t.lines, l), append(t.lineAt, at)
}

func (t *trace) picture(p *part, e *event) {
	name := e.file
	if !strings.Contains(name, "/") {
		name = "resources/" + name
	}
	if _, ok := t.x.Lookup(name); !ok {
		return
	}
	if len(t.pictures) >= maxFrames {
		t.cut[PartFrames] = true
		return
	}
	at := e.time + p.shift
	if e.swap > 0 {
		at = e.swap
	}
	t.pictures = append(t.pictures, picture{at: at, width: e.width, height: e.height, name: name})
}

func members(dec *jsontext.Decoder, visit func(name string) error) error {
	if dec.PeekKind() != '{' {
		return dec.SkipValue()
	}
	if _, err := dec.ReadToken(); err != nil {
		return err
	}
	for dec.PeekKind() != '}' {
		name, err := dec.ReadToken()
		if err != nil {
			return err
		}
		if err := visit(name.String()); err != nil {
			return err
		}
	}
	_, err := dec.ReadToken()
	return err
}

func readText(dec *jsontext.Decoder, limit int) (string, error) {
	if dec.PeekKind() != '"' {
		return "", dec.SkipValue()
	}
	tok, err := dec.ReadToken()
	if err != nil {
		return "", err
	}
	s := tok.String()
	return strings.Clone(s[:min(len(s), limit)]), nil
}

func readNumber(dec *jsontext.Decoder) (float64, error) {
	if dec.PeekKind() != '0' {
		return 0, dec.SkipValue()
	}
	tok, err := dec.ReadToken()
	if err != nil {
		return 0, err
	}
	v, _ := tok.Float()
	return v, nil
}

func (t *trace) page(at int, line []byte) error {
	if len(t.shots) >= maxShots {
		t.cut[PartPages] = true
		return nil
	}
	s := shot{part: at, phase: -1, dark: t.parts[at].dark}
	dec := jsontext.NewDecoder(bytes.NewBuffer(line), lenient)
	err := members(dec, func(name string) error {
		if name != "snapshot" {
			return dec.SkipValue()
		}
		return members(dec, func(name string) error { return t.member(dec, &s, name) })
	})
	if errors.Is(err, errKeeper) {
		return err
	}
	if err != nil {
		t.cut[PartPages] = true
		s.tree = span{}
	}
	key := frameKey{at, s.frame}
	s.place = len(t.frames[key])
	t.frames[key] = append(t.frames[key], len(t.shots))
	t.shots = append(t.shots, s)
	return nil
}

func (t *trace) member(dec *jsontext.Decoder, s *shot, name string) (err error) {
	var text string
	var number float64
	switch name {
	case "callId":
		s.call, err = readText(dec, maxWord)
	case "phase", "snapshotName":
		if text, err = readText(dec, maxWord); text != "" {
			s.phase = phaseOf(text)
		}
	case "frameId":
		s.frame, err = readText(dec, maxWord)
	case "frameUrl":
		s.url, err = readText(dec, maxAddress)
	case "doctype":
		text, err = readText(dec, maxWord)
		s.doctype = text != ""
	case "isMainFrame":
		var tok jsontext.Token
		if k := dec.PeekKind(); k != 't' && k != 'f' {
			return dec.SkipValue()
		}
		tok, err = dec.ReadToken()
		s.main = err == nil && tok.Bool()
	case "timestamp":
		s.time, err = readNumber(dec)
	case "viewport":
		return members(dec, func(name string) error {
			number, err = readNumber(dec)
			switch v := int(min(max(number, 0), 100_000)); name {
			case "width":
				s.width = v
			case "height":
				s.height = v
			}
			return err
		})
	case "html", "resourceOverrides":
		var raw jsontext.Value
		if raw, err = dec.ReadValue(); err != nil {
			return err
		}
		if len(raw) > maxTree {
			t.cut[PartPages] = true
			return nil
		}
		if name == "html" {
			s.secret = typesSecret(raw)
			s.tree, err = t.kept.put(raw)
		} else if len(raw) > len("[]") {
			s.over, err = t.kept.put(raw)
		}
	default:
		return dec.SkipValue()
	}
	return err
}

func phaseOf(name string) int {
	word, _, _ := strings.Cut(name, "@")
	switch word {
	case "before":
		return phaseBefore
	case "action", "input":
		return phaseAction
	case "after":
		return phaseAfter
	}
	return -1
}

func typesSecret(raw []byte) bool {
	i := bytes.Index(raw, []byte(`"__playwright_target__"`))
	if i < 0 {
		return false
	}
	from := bytes.LastIndexByte(raw[:i], '[')
	if from < 0 {
		return false
	}
	r := &treeReader{dec: jsontext.NewDecoder(bytes.NewBuffer(raw[from:]), lenient)}
	if _, err := r.dec.ReadToken(); err != nil {
		return false
	}
	name, err := r.dec.ReadToken()
	if err != nil || name.Kind() != '"' {
		return false
	}
	n := &node{tag: tagOf(name.String())}
	return r.dec.PeekKind() == '{' && r.attributes(n) == nil && n.tag == "input" && secret(n)
}

func (t *trace) network(ctx context.Context, name string, at int) error {
	if _, ok := t.x.Lookup(name); !ok {
		return nil
	}
	rc, err := t.x.Open(name, t.left)
	if err != nil {
		return notThere(err)
	}
	defer func() { _ = rc.Close() }()
	in := &eventReader{ctx: ctx, in: bufio.NewReaderSize(rc, 64<<10)}
	j := bounded.NewJSON(in, true, &t.values)
	for j.Err == nil {
		var l load
		j.Object(func(name []byte) {
			if string(name) == "snapshot" {
				l = readLoad(j)
			}
		})
		if j.Err != nil || l.request.URL == "" {
			continue
		}
		if len(t.loads) >= maxLoads {
			t.cut[PartRequests] = true
			break
		}
		l.part = at
		t.byURL[l.key] = append(t.byURL[l.key], len(t.loads))
		t.loads = append(t.loads, l)
	}
	t.left -= in.read
	if j.Err != nil && !errors.Is(j.Err, io.EOF) {
		if err := readFailure(ctx, j.Err); err != nil {
			return err
		}
		t.cut[PartRequests] = true
	}
	return nil
}

func readLoad(j *bounded.JSON) load {
	l := load{request: Request{Sent: -1, Size: -1, Timing: noTiming}}
	body := int64(-1)
	j.Object(func(name []byte) {
		switch string(name) {
		case "_monotonicTime":
			l.at = j.Number()
		case "_frameref":
			l.frame = j.Text(maxWord)
		case "_resourceType":
			l.request.Kind = word(j.Text(maxWord))
		case "time":
			l.request.DurationMS = int64(min(max(j.Number(), 0), 1e9))
		case "request":
			j.Object(func(name []byte) {
				switch string(name) {
				case "method":
					l.request.Method = word(j.Text(maxWord))
				case "url":
					raw := j.Text(maxAddress)
					l.key, l.request.URL = canonical(raw), address(withoutFragment(raw))
				}
			})
		case "timings":
			readTiming(j, &l.request.Timing)
		case "response":
			j.Object(func(name []byte) {
				switch string(name) {
				case "status":
					l.request.Status = max(j.Integer(), 0)
				case "statusText":
					l.request.StatusText = title(j.Text(maxWord))
				case "_failureText":
					l.request.Failure = title(j.Text(maxTitle))
				case "_transferSize":
					l.request.Sent = bytesOf(j)
				case "bodySize":
					body = bytesOf(j)
				case "content":
					j.Object(func(name []byte) {
						switch string(name) {
						case "size":
							l.request.Size = bytesOf(j)
						case "mimeType":
							l.mime = strings.ToLower(j.Text(maxWord))
						case "_file":
							l.name = j.Text(maxTitle)
						case "_sha1":
							l.name = "resources/" + j.Text(maxTitle)
						}
					})
				}
			})
		}
	})
	if l.request.Size < 0 {
		l.request.Size = body
	}
	if strings.HasPrefix(l.request.URL, "http:") {
		l.request.Timing.TLS = -1
	}
	l.request.Kind = requestKind(l.request.Kind, l.mime)
	return l
}

var noTiming = Timing{-1, -1, -1, -1, -1, -1}

func bytesOf(j *bounded.JSON) int64 { return int64(max(j.Integer(), -1)) }

func readTiming(j *bounded.JSON, t *Timing) {
	into := map[string]*float64{"dns": &t.DNS, "connect": &t.Connect, "ssl": &t.TLS, "tls": &t.TLS, "send": &t.Send, "wait": &t.Wait, "receive": &t.Receive}
	j.Object(func(name []byte) {
		if to := into[string(name)]; to != nil {
			*to = float64(int64(min(max(j.Number(), -1), 1e9)*10)) / 10
		}
	})
}

func (t *trace) stacks(ctx context.Context, name string, at int) error {
	runner := slices.ContainsFunc(t.parts, func(p part) bool { return p.origin == "testRunner" })
	if _, ok := t.x.Lookup(name); !ok || runner {
		return nil
	}
	rc, err := t.x.Open(name, maxStacks)
	if err != nil {
		return notThere(err)
	}
	defer func() { _ = rc.Close() }()
	raw, err := io.ReadAll(rc)
	if err != nil {
		return err
	}
	var held struct {
		Files  []string           `json:"files"`
		Stacks [][]jsontext.Value `json:"stacks"`
	}
	if json.Unmarshal(raw, &held, lenient) != nil {
		return nil
	}
	for _, s := range held.Stacks {
		if len(s) == 2 {
			t.stackOf(at, held.Files, s[0], s[1])
		}
	}
	return nil
}

func (t *trace) stackOf(at int, files []string, id, places jsontext.Value) {
	name := "call@" + id.String()
	if id.Kind() == '"' {
		name = ""
		_ = json.Unmarshal(id, &name, lenient)
	}
	var list [][]jsontext.Value
	c := t.byID[callKey{at, name}]
	if c == nil || json.Unmarshal(places, &list, lenient) != nil {
		return
	}
	for _, p := range list[:min(len(list), maxStack)] {
		var v [3]int
		if len(p) < len(v) {
			continue
		}
		for i := range v {
			_ = json.Unmarshal(p[i], &v[i], lenient)
		}
		if v[0] >= 0 && v[0] < len(files) {
			c.stack = append(c.stack, site{files[v[0]], v[1], v[2]})
		}
	}
}
