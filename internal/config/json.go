package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
)

// ToJSON reads src in the same YAML subset as mitoshi.yaml, or JSON, and returns it as JSON so a strict decoder can read it.
func ToJSON(src []byte) ([]byte, error) {
	root, err := parseDocument(src)
	if err != nil {
		var se *syntaxError
		if errors.As(err, &se) {
			return nil, fmt.Errorf("line %d: %s", se.line, se.msg)
		}
		return nil, err
	}
	v, err := toValue(root)
	if err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

func toValue(n *node) (any, error) {
	switch n.kind {
	case kindMap:
		m := make(map[string]any, len(n.pairs))
		for _, p := range n.pairs {
			if _, dup := m[p.key]; dup {
				return nil, fmt.Errorf("line %d: duplicate key %q", p.line, p.key)
			}
			v, err := toValue(p.val)
			if err != nil {
				return nil, err
			}
			m[p.key] = v
		}
		return m, nil
	case kindSeq:
		out := make([]any, len(n.items))
		for i, it := range n.items {
			v, err := toValue(it)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	}
	if n.quoted {
		return n.str, nil
	}
	switch n.str {
	case "", "null", "~":
		return nil, nil
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	if i, err := strconv.ParseInt(n.str, 10, 64); err == nil {
		return i, nil
	}
	if f, err := strconv.ParseFloat(n.str, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return f, nil
	}
	return n.str, nil
}
