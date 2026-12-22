package uicover

import (
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	maxMemory  = 24 << 20
	maxScreens = 12
	maxTools   = 10
	maxShards  = 1000
	maxTexts   = 20000
	maxCount   = 1e6

	sizeControl = 320
	sizeView    = 160
	sizeTest    = 160
	sizeRef     = 8
	sizePlace   = 48

	maxRole     = 40
	maxName     = 120
	maxSelector = 300
)

type view struct {
	model.UIView
	index map[string]int
	looks map[int][]int
}

// Builder joins interface files in bounded memory. What does not fit is left out and counted in Notes.
type Builder struct {
	Notes []model.CoverageNote

	out     model.UICoverage
	tests   map[string]int
	screens map[model.UISize]int
	views   map[string]*view
	order   []*view
	texts   map[string]string
	shards  map[int]bool
	total   int
	left    int
	lines   int
}

// NewBuilder returns an empty Builder.
func NewBuilder() *Builder {
	return &Builder{
		tests: map[string]int{}, screens: map[model.UISize]int{}, views: map[string]*view{}, texts: map[string]string{}, shards: map[int]bool{}, left: maxMemory,
	}
}

func addNote(notes []model.CoverageNote, reason string, n int) []model.CoverageNote {
	for i := range notes {
		if notes[i].Reason == reason {
			notes[i].Count += n
			return notes
		}
	}
	return append(notes, model.CoverageNote{Reason: reason, Count: n})
}

func (b *Builder) note(reason string, n int) {
	if n > 0 {
		b.Notes = addNote(b.Notes, reason, n)
	}
}

func (b *Builder) take(n int) bool {
	if n > b.left {
		return false
	}
	b.left -= n
	return true
}

func (b *Builder) text(s string, limit int) string {
	if s == "" {
		return ""
	}
	got, ok := b.texts[s]
	if !ok {
		got = e2ereport.Line(s)
		if len(s) <= maxSelector && len(b.texts) < maxTexts {
			b.texts[s] = got
		}
	}
	return textx.Clip(got, limit)
}

func isFrame(in string) bool {
	return in == "banner" || in == "navigation" || in == "contentinfo" || in == "complementary" || in == "shared"
}

func layerOf(in string) string {
	if isFrame(in) {
		return ""
	}
	return in
}

func keyOf(c model.UIControl) string {
	return strings.Join([]string{layerOf(c.In), c.Role, c.Name, c.To, c.TestID, c.Selector}, "\x00")
}

func (b *Builder) test(t model.UITest) int {
	at, seen := b.tests[t.ID]
	if seen {
		return at
	}
	if !b.take(sizeTest + len(t.Spec) + len(t.Project) + len(strings.Join(t.TitlePath, ""))) {
		return -1
	}
	at = len(b.out.Tests)
	b.tests[t.ID] = at
	b.out.Tests = append(b.out.Tests, t)
	return at
}

func (b *Builder) screen(size model.UISize) int {
	at, seen := b.screens[size]
	switch {
	case seen:
		return at
	case len(b.out.Screens) >= maxScreens:
		return -1
	}
	at = len(b.out.Screens)
	b.screens[size] = at
	b.out.Screens = append(b.out.Screens, size)
	return at
}

func (b *Builder) view(name string) *view {
	v := b.views[name]
	if v == nil && b.take(sizeView+len(name)) {
		v = &view{UIView: model.UIView{View: name}, index: map[string]int{}, looks: map[int][]int{}}
		b.views[name] = v
		b.order = append(b.order, v)
	}
	return v
}

func (b *Builder) tool(name string) {
	if name != "" && !slices.Contains(b.out.Tools, name) && len(b.out.Tools) < maxTools {
		b.out.Tools = append(b.out.Tools, name)
	}
}

func (b *Builder) shard(at, of int) {
	if at < 1 || at > of || of > maxShards {
		return
	}
	b.total = max(b.total, of)
	b.shards[at] = true
}

func addTo(list []int, n int) []int {
	if n < 0 || slices.Contains(list, n) {
		return list
	}
	return append(list, n)
}

func (v *view) seen(screen int, page model.UISize) {
	if screen < 0 {
		return
	}
	if !slices.ContainsFunc(v.Screens, func(s model.UIScreen) bool { return s.Screen == screen }) {
		v.Screens = append(v.Screens, model.UIScreen{Screen: screen, Page: page})
	}
}

// fuller says if a look at the view has more controls than the one that is kept, which then makes room for it.
func (v *view) fuller(screen, controls int, page model.UISize) bool {
	i := slices.IndexFunc(v.Screens, func(s model.UIScreen) bool { return s.Screen == screen })
	if i < 0 || controls <= v.Screens[i].Most {
		return false
	}
	v.Screens[i].Most, v.Screens[i].Page = controls, page
	for _, at := range v.looks[screen] {
		for j := range v.Controls[at].Places {
			if p := &v.Controls[at].Places[j]; p.Screen == screen {
				p.Look = false
			}
		}
	}
	v.looks[screen] = v.looks[screen][:0]
	return true
}

func (b *Builder) place(v *view, control int, p model.UIPlace) {
	c := &v.Controls[control]
	i := slices.IndexFunc(c.Places, func(o model.UIPlace) bool { return o.Screen == p.Screen })
	switch {
	case i < 0 && !b.take(sizePlace), i >= 0 && (!p.Look || c.Places[i].Look):
		return
	case i < 0:
		c.Places = append(c.Places, p)
	default:
		c.Places[i] = p
	}
	if p.Look {
		v.looks[p.Screen] = append(v.looks[p.Screen], control)
	}
}

func (b *Builder) control(v *view, c model.UIControl) bool {
	key := keyOf(c)
	at, seen := v.index[key]
	if !seen {
		if !b.take(sizeControl + len(key)) {
			return false
		}
		at = len(v.Controls)
		v.index[key] = at
		first := c
		first.Tests, first.Places = nil, nil
		v.Controls = append(v.Controls, first)
	}
	old := &v.Controls[at]
	old.Count, old.Off = max(old.Count, c.Count), old.Off && c.Off
	if old.In == "" {
		old.In = c.In
	}
	for _, t := range c.Tests {
		if t >= 0 && !slices.Contains(old.Tests, t) && b.take(sizeRef) {
			old.Tests = append(old.Tests, t)
		}
	}
	for _, p := range c.Places {
		b.place(v, at, p)
	}
	return true
}

func hasBox(e element) bool { return e.Box != nil && e.Box[2] > 0 && e.Box[3] > 0 }

func standing(list []element) (n int) {
	for _, e := range list {
		if hasBox(e) && layerOf(e.In) == "" {
			n++
		}
	}
	return n
}

func (b *Builder) add(l *line) {
	b.lines++
	name := b.text(l.View, maxView)
	if name == "" {
		b.note(model.SkipFailed, 1)
		return
	}
	if len(l.Shard) == 2 {
		b.shard(l.Shard[0], l.Shard[1])
	}
	v := b.view(name)
	if v == nil {
		b.note(model.SkipTruncated, 1)
		return
	}
	who := e2ereport.Named(l.Tool, l.Project, l.Spec, l.Title)
	b.tool(who.Tool)
	test, screen := b.test(who), b.screen(sizeOf(l.Viewport))
	v.Tests = addTo(v.Tests, test)
	v.seen(screen, sizeOf(l.Size))
	cut, look := l.Elements.cut, v.fuller(screen, standing(l.Elements.list), sizeOf(l.Size))
	for _, e := range l.Elements.list {
		c := model.UIControl{
			Role: b.text(e.Role, maxRole), Name: b.text(e.Name, maxName), To: b.text(e.To, maxView), TestID: b.text(e.TestID, maxName),
			Selector: b.text(e.At, maxSelector), In: b.text(e.In, maxName), Count: int(min(max(e.Count, 1), maxCount)), Off: e.Off,
		}
		if c.Role == "" {
			continue
		}
		if e.Used {
			c.Tests = []int{test}
		}
		if screen >= 0 && hasBox(e) {
			box := model.UIBox{pixels(e.Box[0]), pixels(e.Box[1]), pixels(e.Box[2]), pixels(e.Box[3])}
			c.Places = []model.UIPlace{{Screen: screen, Box: box, Look: look && layerOf(c.In) == ""}}
		}
		if !b.control(v, c) {
			cut++
		}
	}
	b.note(model.SkipTruncated, cut)
}

// Part returns what was read so far, to be kept and merged later; nil when no line was read.
func (b *Builder) Part() *model.UICoverage {
	if b.lines == 0 {
		return nil
	}
	out := b.out
	out.Views = make([]model.UIView, 0, len(b.order))
	for _, v := range b.order {
		out.Views = append(out.Views, v.UIView)
	}
	if b.total > 0 {
		out.Shards = &model.E2EShards{Total: b.total}
		for i := range b.total {
			if b.shards[i+1] {
				out.Shards.Reported = append(out.Shards.Reported, i+1)
			}
		}
	}
	return &out
}

func at(list []int, i int) int {
	if i < 0 || i >= len(list) {
		return -1
	}
	return list[i]
}

// Merge adds a part that another Builder returned.
func (b *Builder) Merge(part *model.UICoverage) {
	if part == nil {
		return
	}
	b.lines++
	for _, t := range part.Tools {
		b.tool(t)
	}
	if part.Shards != nil {
		for _, i := range part.Shards.Reported {
			b.shard(i, part.Shards.Total)
		}
	}
	tests, screens := make([]int, len(part.Tests)), make([]int, len(part.Screens))
	for i, t := range part.Tests {
		tests[i] = b.test(t)
	}
	for i, s := range part.Screens {
		screens[i] = b.screen(s)
	}
	cut := 0
	for _, pv := range part.Views {
		v := b.view(pv.View)
		if v == nil {
			cut += 1 + len(pv.Controls)
			continue
		}
		for _, t := range pv.Tests {
			v.Tests = addTo(v.Tests, at(tests, t))
		}
		looks := map[int]bool{}
		for _, s := range pv.Screens {
			screen := at(screens, s.Screen)
			v.seen(screen, s.Page)
			looks[screen] = v.fuller(screen, s.Most, s.Page)
		}
		for _, c := range pv.Controls {
			used, places := c.Tests, c.Places
			c.Tests, c.Places = nil, nil
			for _, t := range used {
				c.Tests = addTo(c.Tests, at(tests, t))
			}
			for _, p := range places {
				if s := at(screens, p.Screen); s >= 0 {
					c.Places = append(c.Places, model.UIPlace{Screen: s, Box: p.Box, Look: p.Look && looks[s]})
				}
			}
			if !b.control(v, c) {
				cut++
			}
		}
	}
	b.note(model.SkipTruncated, cut)
}
