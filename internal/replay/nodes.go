package replay

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strconv"
	"strings"
)

const (
	maxDepth     = 400
	maxTreeNodes = 300_000
	maxTreeAttrs = 256
	maxTreeNamed = 1_200_000
	nodeWeight   = 128
	attrWeight   = 32
)

type attr struct{ name, value string }

type node struct {
	tag   string
	text  string
	attrs []attr
	kids  []*node
	state *live

	away     bool
	page, at int
}

type live struct {
	value             *string
	checked, selected string
	top, left         int
	target            *string
	source            *string
	frame, address    string
	picture           string
	box               *box
	shadow            bool
	sheet             *string
	open              bool
	modal, popover    bool
}

type box struct {
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
}

var still live

func (n *node) live() *live {
	if n.state == nil {
		return &still
	}
	return n.state
}

func (n *node) change() *live {
	if n.state == nil {
		n.state = &live{}
	}
	return n.state
}

func (n *node) attr(name string) string {
	for _, a := range n.attrs {
		if a.name == name {
			return a.value
		}
	}
	return ""
}

var lenient = json.JoinOptions(jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))

type treeReader struct {
	dec   *jsontext.Decoder
	own   bool
	place int
	line  []int
	nodes []*node
	made  int
	named int
}

func readTree(raw []byte, place int, line []int) ([]*node, int, error) {
	r := &treeReader{dec: jsontext.NewDecoder(bytes.NewBuffer(raw), lenient), place: place, line: line}
	root, err := r.node(0)
	if err == nil && root.away {
		r.nodes = append(r.nodes, root)
	}
	return r.nodes, len(raw) + r.weight(), err
}

func (r *treeReader) weight() int { return nodeWeight*r.made + attrWeight*r.named }

func (r *treeReader) make(n node) (*node, error) {
	if r.made++; r.made > maxTreeNodes {
		return nil, ErrTooLarge
	}
	return &n, nil
}

func (r *treeReader) node(depth int) (*node, error) {
	if depth > maxDepth {
		return nil, ErrTooLarge
	}
	switch r.dec.PeekKind() {
	case '"':
		tok, err := r.dec.ReadToken()
		if err != nil {
			return nil, err
		}
		n, err := r.make(node{text: tok.String()})
		if err == nil {
			r.nodes = append(r.nodes, n)
		}
		return n, err
	case '[':
		if _, err := r.dec.ReadToken(); err != nil {
			return nil, err
		}
		if r.dec.PeekKind() == '[' {
			return r.reference()
		}
		return r.element(depth)
	}
	return nil, ErrDamaged
}

func (r *treeReader) reference() (*node, error) {
	var at [2]int
	if err := json.UnmarshalDecode(r.dec, &at, lenient); err != nil {
		return nil, ErrDamaged
	}
	if _, err := r.dec.ReadToken(); err != nil || at[0] < 0 || at[1] < 0 {
		return nil, ErrDamaged
	}
	n := node{away: true, page: -1, at: at[1]}
	if from := r.place - at[0]; from >= 0 && from < len(r.line) {
		n.page = r.line[from]
	}
	return r.make(n)
}

func (r *treeReader) element(depth int) (*node, error) {
	tok, err := r.dec.ReadToken()
	if err != nil || tok.Kind() != '"' {
		return nil, ErrDamaged
	}
	n, err := r.make(node{tag: tagOf(tok.String())})
	if err != nil {
		return nil, err
	}
	if r.dec.PeekKind() == '{' {
		if err := r.attributes(n); err != nil {
			return nil, err
		}
	}
	for r.dec.PeekKind() != ']' {
		kid, err := r.node(depth + 1)
		if err != nil {
			return nil, err
		}
		n.kids = append(n.kids, kid)
	}
	if _, err := r.dec.ReadToken(); err != nil {
		return nil, err
	}
	r.nodes = append(r.nodes, n)
	return n, nil
}

func (r *treeReader) attributes(n *node) error {
	if _, err := r.dec.ReadToken(); err != nil {
		return err
	}
	for r.dec.PeekKind() != '}' {
		if r.named++; r.named > maxTreeNamed {
			return ErrTooLarge
		}
		name, err := r.dec.ReadToken()
		if err != nil {
			return err
		}
		key := name.String()
		value := ""
		if r.dec.PeekKind() == '"' {
			tok, err := r.dec.ReadToken()
			if err != nil {
				return err
			}
			value = tok.String()
		} else if err := r.dec.SkipValue(); err != nil {
			return err
		}
		if rest, ok := strings.CutPrefix(key, r.mark()); ok {
			n.change().note(strings.TrimRight(rest, "_"), value)
		} else if len(n.attrs) < maxTreeAttrs {
			n.attrs = append(n.attrs, attr{key, value})
		}
	}
	_, err := r.dec.ReadToken()
	if frame, ok := strings.CutPrefix(n.attr("src"), "/snapshot/"); ok && (n.tag == "iframe" || n.tag == "frame") {
		n.change().frame = frame
	}
	return err
}

func (r *treeReader) mark() string {
	if r.own {
		return ":"
	}
	return "__playwright_"
}

func (l *live) note(name, value string) {
	switch name {
	case "value":
		l.value = &value
	case "checked":
		l.checked = value
	case "selected":
		l.selected = value
	case "scroll_top":
		l.top = pixels(value)
	case "scroll_left":
		l.left = pixels(value)
	case "target":
		l.target = &value
	case "current_src":
		l.source = &value
	case "shadow_root":
		l.shadow = true
	case "style_sheet":
		l.sheet = &value
	case "bounding_rect":
		var b box
		if json.Unmarshal([]byte(value), &b, lenient) == nil {
			l.box = &b
		}
	case "address":
		l.address = value
	case "picture":
		l.picture = value
	case "popover_open":
		l.popover = value == "true"
	case "dialog_open":
		l.open, l.modal = value != "", value == "modal"
	}
}

func pixels(s string) int {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || !(v > 0) || v > 1<<30 {
		return 0
	}
	return int(v)
}

func tagOf(name string) string {
	if strings.IndexFunc(name, func(r rune) bool { return 'a' <= r && r <= 'z' }) < 0 {
		return strings.ToLower(name)
	}
	return name
}
