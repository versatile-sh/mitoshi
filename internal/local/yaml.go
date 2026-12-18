package local

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

type yamlParser struct {
	lines []string
	pos   int
	tab   int
}

func parseYAML(src string) (any, error) {
	p := &yamlParser{lines: strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")}
	if _, text, ok := p.peek(); ok && text == "---" {
		p.pos++
	}
	doc, err := p.node(-1)
	if p.tab != 0 {
		return nil, errors.New("yaml: tab indentation is not supported at line " + strconv.Itoa(p.tab))
	}
	if err != nil {
		return nil, err
	}
	if _, _, ok := p.peek(); ok {
		return nil, errors.New("yaml: unexpected content at line " + strconv.Itoa(p.pos+1) + "; check the indentation")
	}
	return doc, nil
}

var anchorOrAlias = regexp.MustCompile(`^[&*][A-Za-z0-9_-]+$`)

func unsupported(v string, line int) error {
	at := " at line " + strconv.Itoa(line+1)
	switch {
	case strings.HasPrefix(v, "{") && strings.HasSuffix(v, "}"):
		return errors.New("yaml: flow mappings are not supported" + at)
	case strings.HasPrefix(v, "[") && !strings.HasSuffix(v, "]"):
		return errors.New("yaml: multi-line flow sequences are not supported" + at)
	case anchorOrAlias.MatchString(v):
		return errors.New("yaml: anchors and aliases are not supported" + at)
	}
	return nil
}

func stripComment(s string) string {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			if i == 0 || s[i-1] == ' ' || s[i-1] == '[' || s[i-1] == ',' || s[i-1] == ':' {
				quote = c
			}
		case c == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			return s[:i]
		}
	}
	return s
}

func lineInfo(s string) (int, string, bool) {
	trimmed := strings.TrimLeft(s, " ")
	text := strings.TrimRight(stripComment(trimmed), " \t\r")
	return len(s) - len(trimmed), text, text != ""
}

func (p *yamlParser) peek() (int, string, bool) {
	for p.pos < len(p.lines) {
		if ind, text, ok := lineInfo(p.lines[p.pos]); ok {
			if p.tab == 0 && strings.HasPrefix(strings.TrimLeft(p.lines[p.pos], " "), "\t") {
				p.tab = p.pos + 1
			}
			return ind, text, true
		}
		p.pos++
	}
	return 0, "", false
}

func isSeqItem(text string) bool {
	return text == "-" || strings.HasPrefix(text, "- ")
}

func isBlockHeader(v string) bool {
	if v == "" || (v[0] != '|' && v[0] != '>') {
		return false
	}
	return strings.Trim(v[1:], "+-0123456789") == ""
}

func splitKey(text string) (string, string, bool) {
	var quote byte
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case (c == '"' || c == '\'') && i == 0:
			quote = c
		case c == ':' && (i == len(text)-1 || text[i+1] == ' '):
			return unquote(strings.TrimSpace(text[:i])), strings.TrimSpace(text[i+1:]), true
		}
	}
	return "", "", false
}

func unquote(v string) string {
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		if u, err := strconv.Unquote(v); err == nil {
			return u
		}
		return v[1 : len(v)-1]
	}
	if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
		return strings.ReplaceAll(v[1:len(v)-1], "''", "'")
	}
	return v
}

func scalar(v string) any {
	if strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") {
		inner := strings.TrimSpace(v[1 : len(v)-1])
		out := []any{}
		if inner == "" {
			return out
		}
		for _, part := range strings.Split(inner, ",") {
			out = append(out, unquote(strings.TrimSpace(part)))
		}
		return out
	}
	return unquote(v)
}

func (p *yamlParser) node(parent int) (any, error) {
	ind, text, ok := p.peek()
	if !ok || ind <= parent {
		return nil, nil
	}
	if isSeqItem(text) {
		return p.seq(ind)
	}
	if _, _, found := splitKey(text); found {
		return p.mapping(ind)
	}
	if err := unsupported(text, p.pos); err != nil {
		return nil, err
	}
	p.pos++
	return scalar(text), nil
}

func (p *yamlParser) mapping(ind int) (map[string]any, error) {
	m := map[string]any{}
	for {
		i, text, ok := p.peek()
		if !ok || i != ind || isSeqItem(text) {
			return m, nil
		}
		key, val, found := splitKey(text)
		if !found {
			return nil, errors.New("yaml: expected key: value at line " + strconv.Itoa(p.pos+1))
		}
		line := p.pos
		p.pos++
		if _, dup := m[key]; dup {
			return nil, errors.New("yaml: duplicate key " + strconv.Quote(key) + " at line " + strconv.Itoa(line+1))
		}
		var v any
		var err error
		switch {
		case val == "":
			ni, nt, nok := p.peek()
			switch {
			case nok && ni == ind && isSeqItem(nt):
				v, err = p.seq(ind)
			case nok && ni > ind:
				v, err = p.node(ind)
			}
		case isBlockHeader(val):
			v = p.block(ind, val)
		default:
			if err = unsupported(val, line); err == nil {
				v = scalar(val)
			}
		}
		if err != nil {
			return nil, err
		}
		m[key] = v
	}
}

func (p *yamlParser) seq(ind int) ([]any, error) {
	out := []any{}
	for {
		i, text, ok := p.peek()
		if !ok || i != ind || !isSeqItem(text) {
			return out, nil
		}
		rest := strings.TrimLeft(text[1:], " ")
		offset := ind + 1 + (len(text[1:]) - len(rest))
		switch {
		case rest == "":
			p.pos++
			v, err := p.node(ind)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		case isBlockHeader(rest):
			p.pos++
			out = append(out, p.block(ind, rest))
		default:
			if err := unsupported(rest, p.pos); err != nil {
				return nil, err
			}
			if _, _, found := splitKey(rest); found {
				p.lines[p.pos] = strings.Repeat(" ", offset) + rest
				m, err := p.mapping(offset)
				if err != nil {
					return nil, err
				}
				out = append(out, m)
				continue
			}
			p.pos++
			out = append(out, scalar(rest))
		}
	}
}

func (p *yamlParser) block(ind int, header string) string {
	var raw []string
	for p.pos < len(p.lines) {
		line := strings.TrimRight(p.lines[p.pos], "\r")
		if strings.TrimSpace(line) != "" && len(line)-len(strings.TrimLeft(line, " ")) <= ind {
			break
		}
		raw = append(raw, line)
		p.pos++
	}
	for len(raw) > 0 && strings.TrimSpace(raw[len(raw)-1]) == "" {
		raw = raw[:len(raw)-1]
	}
	base := -1
	for _, l := range raw {
		if strings.TrimSpace(l) != "" {
			base = len(l) - len(strings.TrimLeft(l, " "))
			break
		}
	}
	for i, l := range raw {
		if len(l) >= base && base >= 0 {
			raw[i] = l[base:]
		} else {
			raw[i] = strings.TrimLeft(l, " ")
		}
	}
	sep := "\n"
	if header[0] == '>' {
		sep = " "
	}
	out := strings.Join(raw, sep)
	if !strings.Contains(header, "-") && len(raw) > 0 {
		out += "\n"
	}
	return out
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asStringMap(v any) map[string]string {
	out := map[string]string{}
	for k, x := range asMap(v) {
		out[k] = asString(x)
	}
	return out
}
