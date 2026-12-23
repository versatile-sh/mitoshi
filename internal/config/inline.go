package config

import "errors"

// Inline reads the { } or [ ] that text is, in the YAML subset of mitoshi.yaml, as maps, lists and strings; line is where it begins in its file.
// open is true when a later line closes the bracket: add that line to text and ask again. An error is an *Error without the name of the file.
func Inline(text string, line int) (v any, open bool, err error) {
	depth, err := flowDepth(text)
	switch {
	case err != nil:
		return nil, false, &Error{Line: line, Msg: err.Error()}
	case depth > 0:
		return nil, true, nil
	}
	n, err := readFlow(text, line)
	if se := (*syntaxError)(nil); errors.As(err, &se) {
		return nil, false, &Error{Line: se.line, Msg: se.msg}
	}
	return n.texts(), false, err
}

func (n *node) texts() any {
	switch {
	case n == nil || n.isNull():
		return nil
	case n.kind == kindMap:
		out := make(map[string]any, len(n.pairs))
		for _, p := range n.pairs {
			out[p.key] = p.val.texts()
		}
		return out
	case n.kind == kindSeq:
		out := make([]any, len(n.items))
		for i, it := range n.items {
			out[i] = it.texts()
		}
		return out
	}
	return n.str
}
