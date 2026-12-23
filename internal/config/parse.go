package config

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

type kind int

const (
	kindScalar kind = iota
	kindMap
	kindSeq
)

type node struct {
	kind   kind
	line   int
	str    string
	quoted bool
	pairs  []pair
	items  []*node
}

type pair struct {
	key  string
	line int
	val  *node
}

func (n *node) isNull() bool {
	return n.kind == kindScalar && !n.quoted && (n.str == "" || n.str == "null" || n.str == "~")
}

type syntaxError struct {
	line int
	msg  string
}

func (e *syntaxError) Error() string { return e.msg }

func synErr(line int, format string, a ...any) *syntaxError {
	return &syntaxError{line: line, msg: fmt.Sprintf(format, a...)}
}

type srcLine struct {
	num    int
	indent int
	text   string
}

type parser struct {
	lines []srcLine
	pos   int
}

const (
	maxDepth = 32
	maxBytes = 1 << 20
)

func parseDocument(src []byte) (*node, error) {
	if len(src) > maxBytes {
		return nil, synErr(1, "file is larger than %d bytes", maxBytes)
	}
	if !utf8.Valid(src) {
		return nil, synErr(1, "file is not valid UTF-8")
	}
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	text = strings.TrimPrefix(text, "\xef\xbb\xbf")
	p := &parser{}
	for i, raw := range strings.Split(text, "\n") {
		trimmed := strings.TrimLeft(raw, " ")
		if strings.HasPrefix(trimmed, "\t") {
			return nil, synErr(i+1, "tabs are not allowed for indentation")
		}
		body := strings.TrimRight(stripComment(trimmed), " \t")
		if body == "" {
			continue
		}
		if i == 0 || len(p.lines) == 0 {
			if body == "---" {
				continue
			}
		}
		p.lines = append(p.lines, srcLine{num: i + 1, indent: len(raw) - len(trimmed), text: body})
	}
	if len(p.lines) == 0 {
		return &node{kind: kindMap, line: 1}, nil
	}
	var root *node
	var err error
	if first := p.lines[0]; first.text[0] == '{' || first.text[0] == '[' {
		p.pos = 1
		root, err = p.inline(first, first.text, 0)
	} else {
		root, err = p.block(first.indent, 0)
	}
	if err != nil {
		return nil, err
	}
	if p.pos < len(p.lines) {
		l := p.lines[p.pos]
		return nil, synErr(l.num, "unexpected content at this indentation")
	}
	return root, nil
}

func stripComment(s string) string {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote == '"' && c == '\\':
			i++
		case quote == '\'' && c == '\'' && i+1 < len(s) && s[i+1] == '\'':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case (c == '"' || c == '\'') && (i == 0 || strings.ContainsRune(" [{,:", rune(s[i-1]))):
			quote = c
		case c == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			return s[:i]
		}
	}
	return s
}

func (p *parser) block(ind, depth int) (*node, error) {
	if depth > maxDepth {
		return nil, synErr(p.lines[p.pos].num, "nesting deeper than %d levels", maxDepth)
	}
	l := p.lines[p.pos]
	if l.indent != ind {
		return nil, synErr(l.num, "unexpected indentation")
	}
	if isItem(l.text) {
		return p.sequence(ind, depth)
	}
	return p.mapping(ind, depth)
}

func isItem(text string) bool { return text == "-" || strings.HasPrefix(text, "- ") }

func splitKey(text string) (key, rest string, ok bool, err error) {
	if text == "" {
		return "", "", false, nil
	}
	if text[0] == '"' || text[0] == '\'' {
		s, end, e := readQuoted(text, 0)
		if e != nil {
			return "", "", false, e
		}
		tail := strings.TrimLeft(text[end:], " ")
		if strings.HasPrefix(tail, ":") && (len(tail) == 1 || tail[1] == ' ') {
			return s, strings.TrimSpace(tail[1:]), true, nil
		}
		return "", "", false, nil
	}
	for i := 0; i < len(text); i++ {
		switch {
		case text[i] == ':' && (i == len(text)-1 || text[i+1] == ' '):
			return strings.TrimSpace(text[:i]), strings.TrimSpace(text[i+1:]), true, nil
		case text[i] == '{' || text[i] == '[':
			return "", "", false, nil
		}
	}
	return "", "", false, nil
}

func readQuoted(s string, at int) (string, int, error) {
	q := s[at]
	i := at + 1
	if q == '\'' {
		var b strings.Builder
		for i < len(s) {
			if s[i] == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					b.WriteByte('\'')
					i += 2
					continue
				}
				return b.String(), i + 1, nil
			}
			b.WriteByte(s[i])
			i++
		}
		return "", 0, fmt.Errorf("unterminated quote")
	}
	for i < len(s) {
		switch s[i] {
		case '\\':
			i += 2
		case '"':
			var v string
			if err := json.Unmarshal([]byte(escapeControls(s[at:i+1])), &v); err != nil {
				return "", 0, fmt.Errorf("invalid escape in quoted string")
			}
			return v, i + 1, nil
		default:
			i++
		}
	}
	return "", 0, fmt.Errorf("unterminated quote")
}

func (p *parser) mapping(ind, depth int) (*node, error) {
	n := &node{kind: kindMap, line: p.lines[p.pos].num}
	seen := map[string]bool{}
	for p.pos < len(p.lines) {
		l := p.lines[p.pos]
		if l.indent < ind {
			break
		}
		if l.indent > ind {
			return nil, synErr(l.num, "unexpected indentation")
		}
		if isItem(l.text) {
			break
		}
		key, rest, ok, err := splitKey(l.text)
		if err != nil {
			return nil, synErr(l.num, "%v", err)
		}
		if !ok {
			return nil, synErr(l.num, "expected \"key: value\"")
		}
		if key == "" {
			return nil, synErr(l.num, "empty key")
		}
		if seen[key] {
			return nil, synErr(l.num, "duplicate key %q", key)
		}
		seen[key] = true
		p.pos++
		val, err := p.value(l, rest, ind, depth)
		if err != nil {
			return nil, err
		}
		n.pairs = append(n.pairs, pair{key: key, line: l.num, val: val})
	}
	return n, nil
}

func (p *parser) value(l srcLine, rest string, ind, depth int) (*node, error) {
	if rest == "" {
		if p.pos < len(p.lines) {
			nx := p.lines[p.pos]
			if nx.indent > ind {
				return p.block(nx.indent, depth+1)
			}
			if nx.indent == ind && isItem(nx.text) {
				return p.sequence(ind, depth+1)
			}
		}
		return &node{kind: kindScalar, line: l.num}, nil
	}
	return p.inline(l, rest, depth)
}

func (p *parser) inline(l srcLine, rest string, depth int) (*node, error) {
	switch rest[0] {
	case '{', '[':
		text, err := p.flowText(l, rest)
		if err != nil {
			return nil, err
		}
		return readFlow(text, l.num)
	case '|', '>':
		return nil, synErr(l.num, "block scalars are not supported: quote the value if it starts with | or >")
	case '&', '*', '!':
		return nil, synErr(l.num, "anchors, aliases and tags are not supported")
	}
	return scalarNode(rest, l.num)
}

func readFlow(text string, line int) (*node, error) {
	f := &flow{s: text, line: line}
	n, err := f.value(0)
	if err != nil {
		return nil, err
	}
	if f.skip(); f.i < len(f.s) {
		return nil, synErr(f.line, "unexpected text after the closing bracket")
	}
	return n, nil
}

func scalarNode(s string, line int) (*node, error) {
	if s[0] == '"' || s[0] == '\'' {
		v, end, err := readQuoted(s, 0)
		if err != nil {
			return nil, synErr(line, "%v", err)
		}
		if strings.TrimSpace(s[end:]) != "" {
			return nil, synErr(line, "unexpected text after the closing quote")
		}
		return &node{kind: kindScalar, line: line, str: v, quoted: true}, nil
	}
	if strings.Contains(s, ": ") {
		return nil, synErr(line, "a value cannot contain \": \" unless it is quoted")
	}
	return &node{kind: kindScalar, line: line, str: s}, nil
}

func (p *parser) flowText(l srcLine, rest string) (string, error) {
	text := rest
	line := l.num
	for {
		d, err := flowDepth(text)
		if err != nil {
			return "", synErr(line, "%v", err)
		}
		if d == 0 {
			return text, nil
		}
		if p.pos >= len(p.lines) {
			return "", synErr(l.num, "unterminated flow collection")
		}
		nx := p.lines[p.pos]
		p.pos++
		for ; line < nx.num-1; line++ {
			text += "\n"
		}
		text += "\n" + nx.text
		line = nx.num
	}
}

func escapeControls(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 {
			fmt.Fprintf(&b, `\u%04x`, s[i])
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func opensQuote(s string, i int) bool {
	for j := i - 1; j >= 0; j-- {
		switch s[j] {
		case ' ', '\t':
			continue
		case '[', '{', ',', ':':
			return true
		}
		return false
	}
	return true
}

func flowDepth(s string) (int, error) {
	d := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote == '"' && c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case (c == '"' || c == '\'') && opensQuote(s, i):
			quote = c
		case c == '{' || c == '[':
			d++
		case c == '}' || c == ']':
			d--
			if d < 0 {
				return 0, fmt.Errorf("unbalanced bracket")
			}
		}
	}
	if quote != 0 {
		return 0, fmt.Errorf("unterminated quote")
	}
	return d, nil
}

func (p *parser) sequence(ind, depth int) (*node, error) {
	n := &node{kind: kindSeq, line: p.lines[p.pos].num}
	for p.pos < len(p.lines) {
		l := p.lines[p.pos]
		if l.indent != ind || !isItem(l.text) {
			if l.indent > ind {
				return nil, synErr(l.num, "unexpected indentation")
			}
			break
		}
		after := strings.TrimLeft(strings.TrimPrefix(l.text, "-"), " ")
		if after == "" {
			p.pos++
			if p.pos < len(p.lines) && p.lines[p.pos].indent > ind {
				child, err := p.block(p.lines[p.pos].indent, depth+1)
				if err != nil {
					return nil, err
				}
				n.items = append(n.items, child)
				continue
			}
			n.items = append(n.items, &node{kind: kindScalar, line: l.num})
			continue
		}
		offset := len(l.text) - len(after)
		_, _, isKey, err := splitKey(after)
		if err != nil {
			return nil, synErr(l.num, "%v", err)
		}
		if isKey {
			p.lines[p.pos] = srcLine{num: l.num, indent: ind + offset, text: after}
			child, err := p.mapping(ind+offset, depth+1)
			if err != nil {
				return nil, err
			}
			n.items = append(n.items, child)
			continue
		}
		p.pos++
		item, err := p.inline(l, after, depth+1)
		if err != nil {
			return nil, err
		}
		n.items = append(n.items, item)
	}
	return n, nil
}

type flow struct {
	s    string
	i    int
	line int
}

func (f *flow) skip() {
	for f.i < len(f.s) {
		switch f.s[f.i] {
		case '\n':
			f.line++
			f.i++
		case ' ', '\t':
			f.i++
		default:
			return
		}
	}
}

func (f *flow) value(depth int) (*node, error) {
	if depth > maxDepth {
		return nil, synErr(f.line, "nesting deeper than %d levels", maxDepth)
	}
	f.skip()
	if f.i >= len(f.s) {
		return nil, synErr(f.line, "missing value")
	}
	switch f.s[f.i] {
	case '{':
		return f.object(depth)
	case '[':
		return f.array(depth)
	case '"', '\'':
		start := f.line
		v, end, err := readQuoted(f.s, f.i)
		if err != nil {
			return nil, synErr(f.line, "%v", err)
		}
		f.i = end
		return &node{kind: kindScalar, line: start, str: v, quoted: true}, nil
	}
	start := f.i
	for f.i < len(f.s) {
		c := f.s[f.i]
		if c == ',' || c == '}' || c == ']' || c == '\n' || (c == ':' && (f.i+1 == len(f.s) || f.s[f.i+1] == ' ' || f.s[f.i+1] == '\n')) {
			break
		}
		f.i++
	}
	txt := strings.TrimSpace(f.s[start:f.i])
	if txt == "" {
		return nil, synErr(f.line, "missing value")
	}
	return &node{kind: kindScalar, line: f.line, str: txt}, nil
}

func (f *flow) object(depth int) (*node, error) {
	n := &node{kind: kindMap, line: f.line}
	f.i++
	seen := map[string]bool{}
	for {
		f.skip()
		if f.i >= len(f.s) {
			return nil, synErr(f.line, "unterminated mapping")
		}
		if f.s[f.i] == '}' {
			f.i++
			return n, nil
		}
		k, err := f.value(depth + 1)
		if err != nil {
			return nil, err
		}
		if k.kind != kindScalar {
			return nil, synErr(k.line, "a mapping key must be a plain value")
		}
		f.skip()
		if f.i >= len(f.s) || f.s[f.i] != ':' {
			return nil, synErr(k.line, "key %q has no value (expected \":\")", k.str)
		}
		f.i++
		v, err := f.value(depth + 1)
		if err != nil {
			return nil, err
		}
		if seen[k.str] {
			return nil, synErr(k.line, "duplicate key %q", k.str)
		}
		seen[k.str] = true
		n.pairs = append(n.pairs, pair{key: k.str, line: k.line, val: v})
		f.skip()
		if f.i < len(f.s) && f.s[f.i] == ',' {
			f.i++
		}
	}
}

func (f *flow) array(depth int) (*node, error) {
	n := &node{kind: kindSeq, line: f.line}
	f.i++
	for {
		f.skip()
		if f.i >= len(f.s) {
			return nil, synErr(f.line, "unterminated sequence")
		}
		if f.s[f.i] == ']' {
			f.i++
			return n, nil
		}
		v, err := f.value(depth + 1)
		if err != nil {
			return nil, err
		}
		n.items = append(n.items, v)
		f.skip()
		if f.i < len(f.s) && f.s[f.i] == ',' {
			f.i++
		}
	}
}
