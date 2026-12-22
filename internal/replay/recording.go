package replay

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/bounded"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const (
	maxRecording = 256 << 20
	maxResources = 20_000
	maxSources   = 100
	formatName   = "mitoshi.replay/"
	recordedPart = 0

	recordingVersion = 1
)

type batch struct {
	from int
	raw  span
}

type resource struct {
	line int
	raw  span
}

type ending struct {
	at     float64
	fault  string
	failed bool
}

type recording struct {
	t         *trace
	line      int
	pageLine  []int
	batches   []batch
	resources map[string][]resource
	held      int
	pictures  []span
	sources   map[string]span
	files     []string
	ends      map[string]ending
	done      bool

	trees  *recent[int, []*node]
	hidden map[string]bool
	names  []string
	pages  []int
}

func openRecording(ctx context.Context, f zipfetch.File, kept *keeper, opt Options) (*Replay, body, error) {
	if f.Size() > maxRecording {
		return nil, nil, ErrTooLarge
	}
	r := &recording{t: newTrace("", kept, 0), ends: map[string]ending{}, resources: map[string][]resource{}, sources: map[string]span{}, trees: newRecent[int, []*node](keptTrees)}
	r.t.parts = []part{{origin: "recording"}}
	in := &eventReader{ctx: ctx, in: bufio.NewReaderSize(io.NewSectionReader(f, 0, f.Size()), 256<<10), divert: r.divert}
	err := r.read(in)
	if cut := readFailure(ctx, err); cut != nil {
		return nil, nil, cut
	}
	if err != nil || !r.done {
		r.t.cut[PartSteps] = true
	}
	if in.long {
		r.t.cut[PartPages] = true
	}
	if len(r.t.calls) == 0 {
		return nil, nil, ErrDamaged
	}
	if err := kept.flush(); err != nil {
		return nil, nil, err
	}
	r.reorder()
	out, b := r.t.build(opt.Spec, r.files, func(path string) string {
		if _, ok := r.sources[path]; ok {
			return path
		}
		return ""
	})
	r.hidden, r.names, r.pages = b.hidden, b.sources, b.pageOf
	return out, r, holdsSteps(out)
}

func (r *recording) reorder() {
	slices.SortStableFunc(r.t.calls, func(a, b *call) int {
		return cmp.Or(cmp.Compare(a.start, b.start), cmp.Compare(len(a.id), len(b.id)), cmp.Compare(a.id, b.id))
	})
	for _, c := range r.t.calls {
		if e, ok := r.ends[c.id]; ok {
			c.end, c.closed, c.failed, c.fault = e.at, true, e.failed, e.fault
		}
	}
	for _, s := range r.t.shots {
		if c := r.t.byID[callKey{recordedPart, s.call}]; c != nil && c.point == nil {
			c.point = s.point
		}
	}
	order := make([]int, len(r.t.pictures))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int { return cmp.Compare(r.t.pictures[i].at, r.t.pictures[j].at) })
	spans := make([]span, len(order))
	for to, from := range order {
		spans[to] = r.pictures[from]
	}
	r.pictures = spans
}

func (r *recording) divert(line []byte) (bool, error) {
	r.line++
	head, ok := bytes.CutPrefix(line, []byte(`{"type":"`))
	if !ok {
		return false, nil
	}
	kind, _, _ := bytes.Cut(head[:min(len(head), 16)], []byte(`"`))
	var err error
	switch string(kind) {
	case "page":
		err = r.onPage(line)
	case "resource":
		err = r.onResource(line)
	case "picture":
		err = r.onPicture(line)
	case "source":
		err = r.onSource(line)
	default:
		return false, nil
	}
	return true, err
}

func (r *recording) read(in io.Reader) error {
	t := r.t
	j := bounded.NewJSON(in, true, &t.values)
	for first := true; j.Err == nil; first = false {
		var l recorded
		j.Object(func(name []byte) { l.member(j, string(name)) })
		if j.Err != nil {
			break
		}
		if first {
			if err := r.head(&l); err != nil {
				return err
			}
			continue
		}
		r.entry(&l)
	}
	if errors.Is(j.Err, io.EOF) {
		return nil
	}
	return j.Err
}

type recorded struct {
	kind, format, tool, version, browser, started       string
	id, parent, line, column                            int
	at, duration                                        float64
	what, name, target, file, fault, text, level, where string
	uncaught, test, failed                              bool
	method, url, statusText, failure, part              string
	status                                              int
	sent, size                                          int64
	timing                                              Timing
	timed, sized, sentKnown                             bool
}

func (l *recorded) member(j *bounded.JSON, name string) {
	switch name {
	case "type":
		l.kind = j.Text(maxWord)
	case "format":
		l.format = j.Text(maxWord)
	case "tool":
		l.tool = j.Text(maxWord)
	case "version":
		l.version = j.Text(maxWord)
	case "browser":
		l.browser = j.Text(maxWord)
	case "started_at":
		l.started = j.Text(maxWord)
	case "id":
		l.id = j.Integer()
	case "parent":
		l.parent = j.Integer()
	case "at":
		l.at = j.Number()
	case "duration":
		l.duration = j.Number()
	case "kind":
		l.what = j.Text(maxWord)
	case "name":
		l.name = j.Text(maxTitle)
	case "target":
		l.target = j.Text(maxTitle)
	case "file":
		l.file = j.Text(maxAddress)
	case "line":
		l.line = j.Integer()
	case "column":
		l.column = j.Integer()
	case "error":
		l.fault = j.Text(maxError)
		l.failed = true
	case "text":
		l.text = j.Text(maxError)
	case "level":
		l.level = j.Text(maxWord)
	case "where":
		l.where = j.Text(maxAddress)
	case "uncaught":
		l.uncaught = j.Bool()
	case "test":
		l.test = j.Bool()
	case "part":
		l.part = j.Text(maxWord)
	default:
		l.request(j, name)
	}
}

func (l *recorded) request(j *bounded.JSON, name string) {
	switch name {
	case "method":
		l.method = j.Text(maxWord)
	case "url":
		l.url = j.Text(maxAddress)
	case "status":
		l.status = j.Integer()
	case "status_text":
		l.statusText = j.Text(maxWord)
	case "failure":
		l.failure = j.Text(maxTitle)
	case "sent":
		l.sent, l.sentKnown = bytesOf(j), true
	case "size":
		l.size, l.sized = bytesOf(j), true
	case "timing":
		l.timing = noTiming
		l.timed = true
		readTiming(j, &l.timing)
	}
}

func (r *recording) head(l *recorded) error {
	version, ok := strings.CutPrefix(l.format, formatName)
	if l.kind != "replay" || !ok {
		return &VersionError{Oldest: recordingVersion, Newest: recordingVersion}
	}
	if n, _ := strconv.Atoi(version); n != recordingVersion {
		return &VersionError{Version: n, Oldest: recordingVersion, Newest: recordingVersion}
	}
	p := &r.t.parts[recordedPart]
	r.t.tool, p.tool, p.browser = word(l.tool), word(l.version), word(l.browser)
	if at, err := time.Parse(time.RFC3339, l.started); err == nil && at.Year() > 2000 && at.Year() < 3000 {
		p.wall = float64(at.UnixMilli())
	}
	p.shift = p.wall
	return nil
}

func (r *recording) entry(l *recorded) {
	t := r.t
	at := t.parts[recordedPart].shift + min(max(l.at, 0), 1e10)
	switch l.kind {
	case "step":
		r.step(l, at)
	case "end":
		if len(r.ends) < maxCalls {
			r.ends[strconv.Itoa(l.id)] = ending{at, message(l.fault, maxError), l.failed}
		}
	case "console":
		t.line(Line{Level: level(l.level), Text: message(l.text, maxText), Where: address(l.where), Uncaught: l.uncaught, Test: l.test}, at)
	case "request":
		r.request(l)
	case "error":
		if text := message(l.text, maxError); text != "" && len(t.faults) < maxFaults && !slices.Contains(t.faults, text) {
			t.faults = append(t.faults, text)
		}
	case "cut":
		if slices.Contains([]string{PartSteps, PartPages, PartFrames, PartConsole, PartRequests, PartSource}, l.part) {
			t.cut[l.part] = true
		}
	case "done":
		r.done = true
	}
}

func (r *recording) step(l *recorded, at float64) {
	t := r.t
	if len(t.calls) >= maxCalls {
		t.cut[PartSteps] = true
		return
	}
	kind := l.what
	if !slices.Contains([]string{KindAction, KindAssert, KindGroup, KindHook}, kind) {
		kind = KindAction
	}
	c := &call{id: strconv.Itoa(l.id), step: strconv.Itoa(l.id), part: recordedPart, start: at, named: &named{kind, l.name, l.target}}
	if l.parent > 0 {
		c.parent = strconv.Itoa(l.parent)
	}
	if l.file != "" {
		c.stack = []site{{l.file, l.line, l.column}}
	}
	t.calls = append(t.calls, c)
	if key := (callKey{recordedPart, c.id}); t.byID[key] == nil {
		t.byID[key] = c
	}
}

func (r *recording) request(l *recorded) {
	t := r.t
	if len(t.loads) >= maxLoads {
		t.cut[PartRequests] = true
		return
	}
	q := Request{
		DurationMS: int64(min(max(l.duration, 0), 1e9)), Method: strings.ToUpper(word(l.method)), URL: address(withoutFragment(l.url)), Kind: requestKind(l.what, ""),
		Status: max(l.status, 0), StatusText: title(l.statusText), Failure: title(l.failure), Sent: -1, Size: -1, Timing: noTiming,
	}
	if l.sentKnown {
		q.Sent = l.sent
	}
	if l.sized {
		q.Size = l.size
	}
	if l.timed {
		q.Timing = l.timing
	}
	t.loads = append(t.loads, load{part: recordedPart, at: min(max(l.at, 0), 1e10), request: q})
}

type recordedPage struct {
	Step   int            `json:"step"`
	When   string         `json:"when"`
	At     float64        `json:"at"`
	URL    string         `json:"url"`
	Width  float64        `json:"width"`
	Height float64        `json:"height"`
	Dark   bool           `json:"dark"`
	Quirks bool           `json:"quirks"`
	From   int            `json:"from"`
	Root   int            `json:"root"`
	Nodes  jsontext.Value `json:"nodes"`
	X      *float64       `json:"x"`
	Y      *float64       `json:"y"`
}

func (r *recording) onPage(line []byte) error {
	t := r.t
	var p recordedPage
	if len(t.shots) >= maxShots || json.Unmarshal(line, &p, lenient) != nil {
		t.cut[PartPages] = true
		return nil
	}
	if last := len(r.batches) - 1; len(p.Nodes) > len("[]") {
		if p.From < 1 || last >= 0 && p.From <= r.batches[last].from || len(p.Nodes) > maxTree {
			t.cut[PartPages] = true
			return nil
		}
		raw, err := t.kept.put(p.Nodes)
		if err != nil {
			return err
		}
		r.batches = append(r.batches, batch{p.From, raw})
	}
	if p.Root < 1 {
		return nil
	}
	s := shot{
		part: recordedPart, call: strconv.Itoa(p.Step), phase: phaseBefore, url: p.URL[:min(len(p.URL), maxAddress)], doctype: !p.Quirks, main: true, dark: p.Dark, time: min(max(p.At, 0), 1e10),
		width: int(min(max(p.Width, 0), 100_000)), height: int(min(max(p.Height, 0), 100_000)), root: p.Root,
	}
	if p.When == "after" {
		s.phase = phaseAfter
	}
	if p.X != nil && p.Y != nil && *p.X >= 0 && *p.Y >= 0 && *p.X < 1e6 && *p.Y < 1e6 {
		s.point = &Point{*p.X, *p.Y}
	}
	t.shots, r.pageLine = append(t.shots, s), append(r.pageLine, r.line)
	return nil
}

type recordedFile struct {
	URL    string  `json:"url"`
	File   string  `json:"file"`
	Text   *string `json:"text"`
	Data   []byte  `json:"data"`
	At     float64 `json:"at"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func (f *recordedFile) bytes() []byte {
	if f.Text != nil {
		return []byte(*f.Text)
	}
	return f.Data
}

func (r *recording) onResource(line []byte) error {
	var f recordedFile
	if json.Unmarshal(line, &f, lenient) != nil || f.URL == "" || r.held >= maxResources || len(f.bytes()) > maxSheet {
		r.t.cut[PartPages] = true
		return nil
	}
	raw, err := r.t.kept.put(f.bytes())
	r.held++
	key := canonical(f.URL)
	r.resources[key] = append(r.resources[key], resource{r.line, raw})
	return err
}

func (r *recording) onPicture(line []byte) error {
	var f recordedFile
	if json.Unmarshal(line, &f, lenient) != nil || len(f.Data) == 0 || len(f.Data) > maxFrame || len(r.pictures) >= maxFrames {
		r.t.cut[PartFrames] = true
		return nil
	}
	raw, err := r.t.kept.put(f.Data)
	r.pictures = append(r.pictures, raw)
	r.t.pictures = append(r.t.pictures, picture{
		at: r.t.parts[recordedPart].shift + min(max(f.At, 0), 1e10), width: int(min(max(f.Width, 0), 100_000)), height: int(min(max(f.Height, 0), 100_000)),
	})
	return err
}

func (r *recording) onSource(line []byte) error {
	var f recordedFile
	if json.Unmarshal(line, &f, lenient) != nil || f.File == "" || len(r.sources) >= maxSources || len(f.bytes()) > maxSource {
		return nil
	}
	raw, err := r.t.kept.put(f.bytes())
	if _, ok := r.sources[f.File]; !ok {
		r.files = append(r.files, f.File)
	}
	r.sources[f.File] = raw
	return err
}

func (r *recording) page(n int) ([]byte, error) {
	at := r.pages[n-1]
	s := r.t.shots[at]
	return writePage(r, &document{
		root: &node{away: true, at: s.root}, base: s.url, doctype: s.doctype, dark: s.dark, at: at, width: s.width, height: s.height, hidden: r.hidden,
	})
}

func (r *recording) follow(n *node) (*node, error) {
	i := sort.Search(len(r.batches), func(i int) bool { return r.batches[i].from > n.at }) - 1
	if i < 0 {
		return nil, nil
	}
	nodes, err := r.tree(i)
	if err != nil {
		return nil, err
	}
	if at := n.at - r.batches[i].from; at < len(nodes) {
		return nodes[at], nil
	}
	return nil, nil
}

func (r *recording) tree(i int) ([]*node, error) {
	if nodes, ok := r.trees.get(i); ok {
		return nodes, nil
	}
	raw, err := r.t.kept.get(r.batches[i].raw)
	if err != nil {
		return nil, err
	}
	nodes, weight, err := readBatch(raw, r.batches[i].from)
	if err != nil {
		return nil, err
	}
	r.trees.put(i, nodes, weight)
	return nodes, nil
}

func readBatch(raw []byte, from int) ([]*node, int, error) {
	r := &treeReader{dec: jsontext.NewDecoder(bytes.NewBuffer(raw), lenient), own: true}
	if tok, err := r.dec.ReadToken(); err != nil || tok.Kind() != '[' {
		return nil, 0, nil
	}
	for r.dec.PeekKind() == '[' {
		n, err := r.flat(from + len(r.nodes))
		if errors.Is(err, ErrTooLarge) {
			return nil, 0, err
		}
		if err != nil {
			break
		}
		r.nodes = append(r.nodes, n)
	}
	return r.nodes, len(raw) + r.weight(), nil
}

func (r *treeReader) flat(own int) (*node, error) {
	if _, err := r.dec.ReadToken(); err != nil {
		return nil, err
	}
	tok, err := r.dec.ReadToken()
	if err != nil || tok.Kind() != '"' {
		return nil, ErrDamaged
	}
	n, err := r.make(node{tag: tagOf(tok.String())})
	if err != nil {
		return nil, err
	}
	if n.tag == "" {
		return nil, ErrDamaged
	}
	if r.dec.PeekKind() == '{' {
		err = r.attributes(n)
	} else {
		err = r.dec.SkipValue()
	}
	for err == nil && r.dec.PeekKind() != ']' {
		var kid *node
		switch r.dec.PeekKind() {
		case '"':
			if tok, err = r.dec.ReadToken(); err == nil {
				kid, err = r.make(node{text: tok.String()})
			}
		case '0':
			if tok, err = r.dec.ReadToken(); err == nil {
				if at, _ := tok.Int(); at > 0 && at < int64(own) {
					kid, err = r.make(node{away: true, at: int(at)})
				}
			}
		default:
			err = r.dec.SkipValue()
		}
		if kid != nil {
			n.kids = append(n.kids, kid)
		}
	}
	if err == nil {
		_, err = r.dec.ReadToken()
	}
	return n, err
}

func (r *recording) inner(d *document, n *node) *document {
	if len(n.kids) == 0 || !n.kids[0].away {
		return nil
	}
	return &document{root: n.kids[0], base: n.live().address, doctype: true, dark: d.dark, at: d.at, hidden: d.hidden}
}

func (r *recording) load(d *document, at string) ([]byte, bool) {
	list := r.resources[at]
	if len(list) == 0 {
		return nil, false
	}
	found := list[0]
	for _, one := range list {
		if one.line <= r.pageLine[d.at] {
			found = one
		}
	}
	raw, err := r.t.kept.get(found.raw)
	return raw, err == nil
}

func (r *recording) screen(*document) []byte { return nil }

func (r *recording) frame(n int) ([]byte, error) { return r.t.kept.get(r.pictures[n-1]) }

func (r *recording) source(n int) ([]byte, error) {
	raw, ok := r.sources[r.names[n-1]]
	if !ok {
		return nil, ErrNotFound
	}
	return r.t.kept.get(raw)
}
