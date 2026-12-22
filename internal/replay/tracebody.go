package replay

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"sort"

	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

type traceBody struct {
	t        *trace
	pages    []int
	sources  []string
	trees    *recent[int, []*node]
	contents *recent[string, []byte]
	given    map[int]map[string]string
	hidden   map[string]bool
}

func openTrace(ctx context.Context, f zipfetch.File, kept *keeper, opt Options) (*Replay, body, error) {
	t, err := readTrace(ctx, f, kept, maxEventText)
	if err != nil {
		return nil, nil, err
	}
	out, b := t.build(opt.Spec, nil, t.sourcesHeld())
	return out, &traceBody{
		t: t, pages: b.pageOf, sources: b.sources, trees: newRecent[int, []*node](keptTrees), contents: newRecent[string, []byte](keptContents),
		given: map[int]map[string]string{}, hidden: b.hidden,
	}, holdsSteps(out)
}

func (b *traceBody) page(n int) ([]byte, error) {
	clear(b.given)
	d, err := b.document(b.pages[n-1])
	if err != nil {
		return nil, err
	}
	return writePage(b, d)
}

func (b *traceBody) document(shot int) (*document, error) {
	nodes, err := b.tree(shot)
	if err != nil {
		return nil, err
	}
	s := b.t.shots[shot]
	return &document{
		root: nodes[len(nodes)-1], base: s.url, doctype: s.doctype, mark: s.call, dark: s.dark, at: shot, width: s.width, height: s.height,
		shares: b.t.parts[s.part].version == oldestTrace, hidden: b.hidden,
	}, nil
}

func (b *traceBody) screen(d *document) []byte {
	s := b.t.shots[d.at]
	at := s.time + b.t.parts[s.part].shift
	i := sort.Search(len(b.t.pictures), func(i int) bool { return b.t.pictures[i].at > at })
	if len(b.t.pictures) == 0 {
		return nil
	}
	raw, err := b.content(b.t.pictures[max(i-1, 0)].name, maxFrame)
	if err != nil {
		return nil
	}
	return raw
}

func (b *traceBody) tree(shot int) ([]*node, error) {
	if nodes, ok := b.trees.get(shot); ok {
		return nodes, nil
	}
	s := b.t.shots[shot]
	if !s.held() {
		return nil, ErrNotFound
	}
	raw, err := b.t.kept.get(s.tree)
	if err != nil {
		return nil, err
	}
	nodes, weight, err := readTree(raw, s.place, b.t.frames[frameKey{s.part, s.frame}])
	if err != nil {
		return nil, err
	}
	b.trees.put(shot, nodes, weight)
	return nodes, nil
}

func (b *traceBody) follow(n *node) (*node, error) {
	if n.page < 0 {
		return nil, nil
	}
	nodes, err := b.tree(n.page)
	if errors.Is(err, ErrNotFound) || err == nil && n.at >= len(nodes) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return nodes[n.at], nil
}

func (b *traceBody) inner(d *document, n *node) *document {
	outer := b.t.shots[d.at]
	if n.live().frame == "" || n.live().frame == outer.frame {
		return nil
	}
	found := -1
	for _, i := range b.t.frames[frameKey{outer.part, n.live().frame}] {
		if s := b.t.shots[i]; s.call == outer.call && s.phase == outer.phase {
			found = i
			break
		} else if s.time <= outer.time {
			found = i
		}
	}
	if found < 0 {
		return nil
	}
	sub, err := b.document(found)
	if err != nil {
		return nil
	}
	return sub
}

func (b *traceBody) load(d *document, at string) ([]byte, bool) {
	s := b.t.shots[d.at]
	given, ok := b.given[d.at]
	if !ok {
		given = b.t.overrides(s)
		b.given[d.at] = given
	}
	name := given[at]
	if name == "" {
		name = b.t.answer(s, at)
	}
	if name == "" {
		return nil, false
	}
	raw, err := b.content(name, maxSheet)
	return raw, err == nil
}

func (t *trace) answer(s shot, at string) string {
	same, other := "", ""
	for _, i := range t.byURL[at] {
		l := t.loads[i]
		if l.part != s.part || l.at > s.time || l.request.Method != "GET" || l.request.Status == 304 || l.name == "" {
			continue
		}
		if other = l.name; l.frame == s.frame {
			same = l.name
		}
	}
	if same != "" {
		return same
	}
	return other
}

type override struct {
	URL  string `json:"url"`
	File string `json:"file"`
	SHA1 string `json:"sha1"`
	Ref  int    `json:"ref"`
}

const maxOverrides = 2_000

func (t *trace) overrides(s shot) map[string]string {
	out := map[string]string{}
	line := t.frames[frameKey{s.part, s.frame}]
	back := map[int]map[string]bool{}
	for _, o := range t.overridesOf(s) {
		switch key := canonical(o.URL); {
		case o.name() != "":
			out[key] = o.name()
		case o.Ref > 0 && s.place-o.Ref >= 0:
			if back[o.Ref] == nil {
				back[o.Ref] = map[string]bool{}
			}
			back[o.Ref][key] = true
		}
	}
	for ref, wanted := range back {
		for _, o := range t.overridesOf(t.shots[line[s.place-ref]]) {
			if key := canonical(o.URL); wanted[key] && o.name() != "" {
				out[key] = o.name()
			}
		}
	}
	return out
}

func (o override) name() string {
	if o.File == "" && o.SHA1 != "" {
		return "resources/" + o.SHA1
	}
	return o.File
}

func (t *trace) overridesOf(s shot) []override {
	raw, err := t.kept.get(s.over)
	if err != nil || len(raw) == 0 {
		return nil
	}
	var list []override
	if json.Unmarshal(raw, &list, lenient) != nil {
		return nil
	}
	return list[:min(len(list), maxOverrides)]
}

func (b *traceBody) content(name string, limit int64) ([]byte, error) {
	if raw, ok := b.contents.get(name); ok {
		return raw, nil
	}
	rc, err := b.t.x.Open(name, limit)
	if err != nil {
		return nil, notThere(err)
	}
	defer func() { _ = rc.Close() }()
	raw, err := io.ReadAll(rc)
	if err != nil {
		return nil, notThere(err)
	}
	b.contents.put(name, raw, len(raw))
	return raw, nil
}

func notThere(err error) error {
	switch {
	case errors.Is(err, zipfetch.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, zipfetch.ErrTooLarge):
		return ErrTooLarge
	}
	return err
}

func (b *traceBody) frame(n int) ([]byte, error) { return b.content(b.t.pictures[n-1].name, maxFrame) }

func (b *traceBody) source(n int) ([]byte, error) {
	if b.sources[n-1] == "" {
		return nil, ErrNotFound
	}
	return b.content(b.sources[n-1], maxSource)
}
