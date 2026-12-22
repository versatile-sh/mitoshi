package extension

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/bounded"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	maxNodes  = 1_000_000
	maxVisits = 20_000_000
	maxText   = 4 << 10
	maxRoute  = 200

	rootNode = int32(0)
	noNode   = int32(-1)
)

var (
	errReportSize = errors.New("the report holds more than a reader takes")
	routeStep     = regexp.MustCompile(`^("[^"]+"|[^".]+)(\.|$)`)
)

type node struct {
	key, text       string
	up, first, last int32
	next            int32
	list            bool
}

type tree struct {
	nodes []node
	names map[string]string
}

func newTree() *tree {
	return &tree{nodes: []node{{up: noNode, first: noNode, last: noNode, next: noNode}}, names: map[string]string{}}
}

func (t *tree) reset() {
	t.nodes = t.nodes[:1]
	t.nodes[0].first, t.nodes[0].last = noNode, noNode
}

func (t *tree) add(up int32, key, text string, list bool) (int32, error) {
	if len(t.nodes) >= maxNodes {
		return noNode, errReportSize
	}
	if known, ok := t.names[key]; ok {
		key = known
	} else {
		key = strings.Clone(textx.Clip(key, maxText))
		if len(t.names) < 10_000 {
			t.names[key] = key
		}
	}
	at := int32(len(t.nodes))
	t.nodes = append(t.nodes, node{key: key, text: strings.Clone(textx.Clip(text, maxText)), up: up, first: noNode, last: noNode, next: noNode, list: list})
	if p := &t.nodes[up]; p.first == noNode {
		p.first, p.last = at, at
	} else {
		t.nodes[p.last].next = at
		p.last = at
	}
	return at, nil
}

func (t *tree) json(dec *jsontext.Decoder) error {
	at, name := rootNode, ""
	for {
		kind, n := dec.StackIndex(dec.StackDepth())
		tok, err := dec.ReadToken()
		if err != nil {
			return err
		}
		switch k := tok.Kind(); {
		case k == '}' || k == ']':
			at = t.nodes[at].up
		case kind == '{' && n%2 == 0:
			name = tok.String()
			continue
		case k == '{' || k == '[':
			if at, err = t.add(at, name, "", k == '['); err != nil {
				return err
			}
		default:
			text := tok.String()
			if k == 'n' {
				text = ""
			}
			if _, err := t.add(at, name, text, false); err != nil {
				return err
			}
		}
		if name = ""; at == rootNode {
			return nil
		}
	}
}

func (t *tree) xml(r io.Reader) error {
	dec, at := xml.NewDecoder(bounded.NewXML(r)), rootNode
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if errors.Is(err, bounded.ErrTooLarge) {
			return errReportSize
		}
		if err != nil {
			return err
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			if at, err = t.add(at, tok.Name.Local, "", false); err != nil {
				return err
			}
			for _, a := range tok.Attr {
				if _, err := t.add(at, "@"+a.Name.Local, a.Value, false); err != nil {
					return err
				}
			}
		case xml.CharData:
			if n := &t.nodes[at]; len(n.text) < maxText {
				n.text += textx.Clip(string(tok), maxText)
			}
		case xml.EndElement:
			t.nodes[at].text = strings.TrimSpace(t.nodes[at].text)
			at = t.nodes[at].up
		}
	}
}

type step struct {
	does byte
	name string
}

type route []step

const (
	toName   = byte('n')
	toEach   = byte('*')
	toAny    = byte('d')
	toUp     = byte('^')
	toAround = byte('a')
	toKey    = byte('k')
)

func parseRoute(s string) (route, error) {
	if s == "" || s == "." {
		return nil, nil
	}
	if len(s) > maxRoute {
		return nil, fmt.Errorf("the path is longer than %d characters", maxRoute)
	}
	var out route
	deep := false
	for rest := s; rest != ""; {
		m := routeStep.FindStringSubmatch(rest)
		if m == nil || m[2] == "." && len(m[0]) == len(rest) {
			return nil, fmt.Errorf("%q is not a path: write names with dots between them, such as suites.cases", s)
		}
		rest = rest[len(m[0]):]
		switch name := m[1]; {
		case name == "*":
			out = append(out, step{does: toEach})
		case name == "**" && (deep || rest == ""):
			return nil, fmt.Errorf("%q: ** stands once in a path, and a name comes after it", s)
		case name == "**":
			deep = true
			out = append(out, step{does: toAny})
		case name == "^":
			out = append(out, step{does: toUp})
		case name == "^^":
			out = append(out, step{does: toAround})
		case name == "#key" && rest != "":
			return nil, fmt.Errorf("%q: #key ends a path", s)
		case name == "#key":
			out = append(out, step{does: toKey})
		default:
			out = append(out, step{does: toName, name: strings.Trim(name, `"`)})
		}
	}
	return out, nil
}

type search struct {
	*tree
	visits int
	over   bool
}

func (s *search) find(at int32, p route, found func(at int32, text string) bool) bool {
	if s.visits++; s.visits > maxVisits {
		s.over = true
		return false
	}
	n := s.nodes[at]
	if len(p) == 0 && !n.list {
		return found(at, n.text)
	}
	if len(p) == 0 || n.list && p[0].does == toName {
		return s.each(at, p, found)
	}
	switch p[0].does {
	case toKey:
		return found(at, s.keyOf(at))
	case toUp:
		if up := s.around(at); up != noNode {
			return s.find(up, p[1:], found)
		}
		return true
	case toAround:
		var ups []int32
		for up := s.around(at); up != noNode; up = s.around(up) {
			ups = append(ups, up)
		}
		for i := len(ups) - 1; i >= 0; i-- {
			if !s.find(ups[i], p[1:], found) {
				return false
			}
		}
		return true
	case toAny:
		return (n.list || s.find(at, p[1:], found)) && s.each(at, p, found)
	case toEach:
		return s.each(at, p[1:], found)
	}
	for c := n.first; c != noNode; c = s.nodes[c].next {
		if s.nodes[c].key == p[0].name && !s.find(c, p[1:], found) {
			return false
		}
	}
	return true
}

func (s *search) each(at int32, p route, found func(int32, string) bool) bool {
	for c := s.nodes[at].first; c != noNode; c = s.nodes[c].next {
		if !strings.HasPrefix(s.nodes[c].key, "@") && !s.find(c, p, found) {
			return false
		}
	}
	return true
}

func (s *search) around(at int32) int32 {
	for at = s.nodes[at].up; at != noNode && s.nodes[at].list; {
		at = s.nodes[at].up
	}
	if at == rootNode {
		return noNode
	}
	return at
}

func (s *search) keyOf(at int32) string {
	for s.nodes[at].key == "" && s.nodes[at].up != noNode && s.nodes[s.nodes[at].up].list {
		at = s.nodes[at].up
	}
	return s.nodes[at].key
}

func eachLine(content []byte, read func(line []byte) error) error {
	for len(content) > 0 {
		line, rest, _ := bytes.Cut(content, []byte("\n"))
		content = rest
		if line = bytes.TrimSpace(line); len(line) == 0 {
			continue
		}
		if err := read(line); err != nil {
			return err
		}
	}
	return nil
}
