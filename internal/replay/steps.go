package replay

import (
	"cmp"
	"crypto/sha1"
	"encoding/hex"
	"math"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	maxSteps    = 10_000
	maxRequests = 3_000
	maxNested   = 40
	maxFiles    = 200
	minSecret   = 6
	longWord    = 12
	slowStep    = 500
	earliest    = 1e12
	latest      = 1e14
)

type entry struct {
	c        *call
	from     []*call
	parent   int
	kids     []int
	hidden   bool
	first    int
	last     int
	end      float64
	own      bool
	troubled bool
}

type builder struct {
	t       *trace
	out     *Replay
	entries []*entry
	zero    float64
	finish  float64
	mains   []int
	pages   map[int]int
	pageOf  []int
	order   []*entry
	sources []string
	files   map[string]int
	secrets map[callKey]bool
	hidden  map[string]bool
	mask    *strings.Replacer
}

func (t *trace) build(spec string, files []string, held func(path string) string) (*Replay, *builder) {
	b := &builder{t: t, pages: map[int]int{}, files: map[string]int{}, secrets: map[callKey]bool{}, out: &Replay{Format: Format, Tool: t.tool}}
	b.head()
	b.shots()
	b.hide()
	b.join()
	b.span()
	b.tree()
	b.lists()
	b.sourceFiles(spec, files, held)
	b.cut()
	return b.out, b
}

func (b *builder) head() {
	for _, p := range b.t.parts {
		b.out.Version = cmp.Or(b.out.Version, p.tool)
		b.out.Browser = cmp.Or(b.out.Browser, p.browser)
	}
}

func (b *builder) shots() {
	for i, s := range b.t.shots {
		if s.secret {
			b.secrets[callKey{s.part, s.call}] = true
		}
		if !s.main || !s.held() {
			continue
		}
		b.mains = append(b.mains, i)
		if c := b.t.byID[callKey{s.part, s.call}]; c != nil && s.phase >= 0 && c.shots[s.phase] == 0 {
			c.shots[s.phase] = i + 1
		}
	}
	sort.SliceStable(b.mains, func(i, j int) bool { return b.moment(b.mains[i]) < b.moment(b.mains[j]) })
}

func (b *builder) hide() {
	b.hidden = map[string]bool{}
	var pairs []string
	for _, c := range b.t.calls {
		if value := cmp.Or(c.given.value, c.given.text); b.secrets[callKey{c.part, c.id}] && value != "" && !b.hidden[value] {
			b.hidden[value] = true
			pairs = append(pairs, strconv.Quote(value), `"•••"`)
			if len(value) > longWord || len(value) >= minSecret && strings.ContainsFunc(value, func(r rune) bool { return r < 'a' || r > 'z' }) {
				pairs = append(pairs, value, "•••")
			}
		}
	}
	b.mask = strings.NewReplacer(pairs...)
}

func (b *builder) moment(shot int) float64 {
	s := b.t.shots[shot]
	return s.time + b.t.parts[s.part].shift
}

func (b *builder) join() {
	runner := slices.ContainsFunc(b.t.parts, func(p part) bool { return p.origin == "testRunner" })
	index := map[string]int{}
	for _, c := range b.t.calls {
		if runner && c.library {
			continue
		}
		e := &entry{c: c, parent: -1}
		if at, ok := index[c.parent]; ok && c.parent != "" {
			e.parent = at
		}
		if !runner {
			e.from = []*call{c}
		}
		if _, ok := index[c.id]; !ok {
			index[c.id] = len(b.entries)
		}
		b.entries = append(b.entries, e)
	}
	if !runner {
		return
	}
	for _, c := range b.t.calls {
		if !c.library {
			continue
		}
		if at, ok := index[c.step]; ok {
			b.entries[at].from = append(b.entries[at].from, c)
		} else if c.shots != [3]int{} && !c.noise() {
			b.entries = append(b.entries, &entry{c: c, from: []*call{c}, parent: -1})
		}
	}
}

func (b *builder) span() {
	if len(b.entries) == 0 {
		return
	}
	b.zero = math.Inf(1)
	for _, e := range b.entries {
		b.zero = min(b.zero, e.c.start)
		b.finish = max(b.finish, e.c.start, e.c.end)
	}
	for i := len(b.entries) - 1; i >= 0; i-- {
		e := b.entries[i]
		if e.end = max(e.end, e.c.end); !e.c.closed && e.end == 0 {
			e.end = b.finish
		}
		e.end = max(e.end, e.c.start)
		if e.parent >= 0 && !b.entries[e.parent].c.closed {
			b.entries[e.parent].end = max(b.entries[e.parent].end, e.end)
		}
	}
	if b.zero > earliest && b.zero < latest && slices.ContainsFunc(b.t.parts, func(p part) bool { return p.wall > 0 }) {
		at := time.UnixMilli(int64(b.zero)).UTC()
		b.out.StartedAt = &at
	}
	b.out.DurationMS = b.at(b.finish)
}

func (b *builder) at(wall float64) int64 {
	d := wall - b.zero
	if !(d > 0) {
		return 0
	}
	return int64(min(math.Round(d), 1e10))
}

func (b *builder) tree() {
	for _, e := range b.entries {
		e.hidden = e.c.noise() && !e.c.failed
	}
	for i := len(b.entries) - 1; i >= 0; i-- {
		e := b.entries[i]
		if e.c.kind() == KindHook && len(e.kids) == 0 && !e.c.failed {
			e.hidden = true
		}
		if e.hidden {
			if e.parent >= 0 {
				up := b.entries[e.parent]
				up.kids = append(up.kids, e.kids...)
			}
			continue
		}
		if e.parent >= 0 {
			b.entries[e.parent].kids = append(b.entries[e.parent].kids, i)
		}
	}
	var roots []int
	for i, e := range b.entries {
		if e.parent < 0 {
			if e.hidden {
				roots = append(roots, e.kids...)
			} else {
				roots = append(roots, i)
			}
		}
	}
	b.sorted(roots)
	for _, i := range roots {
		b.emit(i, 0, 0)
	}
	b.fail()
}

func (b *builder) sorted(list []int) {
	slices.SortFunc(list, func(i, j int) int {
		return cmp.Or(cmp.Compare(b.entries[i].c.start, b.entries[j].c.start), cmp.Compare(i, j))
	})
}

func (b *builder) emit(i, parent, depth int) {
	if len(b.out.Steps) >= maxSteps {
		b.t.cut[PartSteps] = true
		return
	}
	e := b.entries[i]
	b.out.Steps, b.order = append(b.out.Steps, b.step(e, parent)), append(b.order, e)
	at, own := len(b.out.Steps), e.own
	b.sorted(e.kids)
	for _, k := range e.kids {
		if depth < maxNested {
			b.emit(k, at, depth+1)
		} else {
			b.emit(k, parent, depth)
		}
	}
	s := &b.out.Steps[at-1]
	for _, k := range e.kids {
		kid := b.entries[k]
		e.troubled = e.troubled || kid.troubled || kid.c.failed
		if kid.own && !own {
			e.first, e.last, e.own = cmp.Or(e.first, kid.first), kid.last, true
		}
	}
	if e.troubled {
		s.Error = ""
	}
	if !e.own {
		e.last = b.near(e.end)
		e.first, s.Near = cmp.Or(b.near(e.c.start), e.last), e.last > 0
	}
	s.Before, s.After = b.page(e.first), b.page(e.last)
}

func (b *builder) step(e *entry, parent int) Step {
	c := e.c
	var with *call
	if len(e.from) > 0 {
		with = e.from[0]
	}
	name, target := c.label(with)
	s := Step{Parent: parent, Kind: c.kind(), Name: name, Target: target, StartMS: b.at(c.start), EndMS: b.at(e.end), Open: !c.closed}
	if c.failed {
		s.Error = b.mask.Replace(cmp.Or(c.fault, "Failed"))
	}
	for _, l := range e.from {
		if e.first == 0 {
			e.first = cmp.Or(l.shots[phaseAction], l.shots[phaseBefore])
		}
		e.last = cmp.Or(l.shots[phaseAfter], e.last)
		if s.Point == nil {
			s.Point = l.point
		}
		if b.secrets[callKey{l.part, l.id}] {
			s.Name = hideTyped(s.Name)
		}
		if len(s.Log) == 0 && (c.failed || s.Open || s.EndMS-s.StartMS >= slowStep) {
			for _, line := range l.log {
				s.Log = append(s.Log, b.mask.Replace(line))
			}
		}
	}
	e.first, e.last = cmp.Or(e.first, e.last), cmp.Or(e.last, e.first)
	e.own = e.first > 0
	if s.Name == "" {
		s.Name = "Step"
	}
	return s
}

func (b *builder) near(at float64) int {
	i := sort.Search(len(b.mains), func(i int) bool { return b.moment(b.mains[i]) > at })
	if i == 0 {
		return 0
	}
	return b.mains[i-1] + 1
}

func (b *builder) page(shot int) int {
	if shot == 0 {
		return 0
	}
	if at, ok := b.pages[shot]; ok {
		return at
	}
	s := b.t.shots[shot-1]
	b.out.Pages = append(b.out.Pages, Page{AtMS: b.at(b.moment(shot - 1)), URL: address(s.url), Width: s.width, Height: s.height})
	b.pageOf = append(b.pageOf, shot-1)
	b.pages[shot] = len(b.out.Pages)
	return len(b.out.Pages)
}

func (b *builder) fail() {
	said := map[string]bool{}
	for i, s := range b.out.Steps {
		if s.Error == "" {
			continue
		}
		if b.out.Failed == 0 {
			b.out.Failed = i + 1
		}
		said[s.Error] = true
	}
	for _, f := range b.t.faults {
		if f = b.mask.Replace(f); !said[f] {
			b.out.Errors = append(b.out.Errors, f)
		}
	}
}

func (b *builder) cut() {
	for part := range b.t.cut {
		b.out.Cut = append(b.out.Cut, part)
	}
	slices.Sort(b.out.Cut)
	slices.Sort(b.out.Missing)
}

func (b *builder) lists() {
	t, out := b.t, b.out
	for i := range t.lines {
		t.lines[i].AtMS, t.lines[i].Text = b.at(t.lineAt[i]), b.mask.Replace(t.lines[i].Text)
	}
	out.Console = t.lines
	slices.SortStableFunc(out.Console, func(x, y Line) int { return cmp.Compare(x.AtMS, y.AtMS) })
	for _, l := range t.loads {
		l.request.AtMS, l.request.URL = b.at(l.at+t.parts[l.part].shift), b.mask.Replace(l.request.URL)
		out.Requests = append(out.Requests, l.request)
	}
	slices.SortStableFunc(out.Requests, func(x, y Request) int { return cmp.Compare(x.AtMS, y.AtMS) })
	if len(out.Requests) > maxRequests {
		out.Requests = out.Requests[:maxRequests]
		t.cut[PartRequests] = true
	}
	slices.SortStableFunc(t.pictures, func(x, y picture) int { return cmp.Compare(x.at, y.at) })
	for _, p := range t.pictures {
		out.Frames = append(out.Frames, Frame{AtMS: b.at(p.at), Width: p.width, Height: p.height})
	}
	for part, lacks := range map[string]bool{PartPages: len(b.mains) == 0, PartFrames: len(t.pictures) == 0, PartRequests: len(t.loads) == 0} {
		if lacks {
			out.Missing = append(out.Missing, part)
		}
	}
}

func (t *trace) sourcesHeld() func(path string) string {
	held := map[string]string{}
	for _, e := range t.x.Entries {
		name, ok := strings.CutPrefix(e.Name, "src/")
		if !ok {
			name, ok = strings.CutPrefix(e.Name, "resources/src@")
		}
		if ok {
			held[strings.TrimSuffix(name, path.Ext(name))] = e.Name
		}
	}
	return func(path string) string {
		sum := sha1.Sum([]byte(path))
		return held[hex.EncodeToString(sum[:])]
	}
}

func (b *builder) sourceFiles(spec string, more []string, held func(path string) string) {
	var paths []string
	number := func(file string) int {
		i, ok := b.files[file]
		if !ok && len(paths) < maxFiles {
			i = len(paths) + 1
			b.files[file] = i
			paths, b.sources = append(paths, slashed(file)), append(b.sources, held(file))
		}
		return i
	}
	for at, e := range b.order {
		s, stack := &b.out.Steps[at], e.c.stack
		for _, l := range e.from {
			if len(stack) == 0 {
				stack = l.stack
			}
		}
		for _, place := range stack {
			if i := number(place.file); i > 0 {
				s.Source = append(s.Source, Place{File: i, Line: max(place.line, 0), Column: max(place.column, 0)})
			}
		}
	}
	for _, file := range more {
		number(file)
	}
	found := false
	for i, p := range shorten(paths, spec) {
		b.out.Files = append(b.out.Files, File{Path: p, Held: b.sources[i] != ""})
		found = found || b.sources[i] != ""
	}
	if !found {
		b.out.Missing = append(b.out.Missing, PartSource)
	}
}

func shorten(paths []string, spec string) []string {
	root := ""
	spec = strings.TrimPrefix(slashed(spec), "/")
	for _, p := range paths {
		if spec != "" && spec != "." && strings.HasSuffix(p, "/"+spec) {
			root = strings.TrimSuffix(p, spec)
			break
		}
	}
	out := make([]string, len(paths))
	for i, p := range paths {
		short, ok := strings.CutPrefix(p, root)
		if root == "" || !ok {
			parts := strings.Split(p, "/")
			short = strings.Join(parts[max(len(parts)-3, 0):], "/")
		}
		out[i] = short
	}
	return out
}
