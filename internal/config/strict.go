package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/cli"
)

var readsItself = reflect.TypeFor[json.Unmarshaler]()

// DecodeStrict reads src, the mitoshi.yaml YAML subset or JSON, into dst. It refuses every unknown key and every value of a wrong type; each problem reads name:line: message.
func DecodeStrict(name string, src []byte, dst any) error {
	root, err := parseDocument(src)
	if err != nil {
		var se *syntaxError
		if errors.As(err, &se) {
			return fmt.Errorf("%s:%d: %s", name, se.line, se.msg)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	v, err := toValue(root)
	if err != nil {
		msg := strings.TrimPrefix(err.Error(), "line ")
		return fmt.Errorf("%s:%s", name, msg)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	var wrong []error
	for _, m := range misfits(place{line: root.line}, root, reflect.TypeOf(dst)) {
		wrong = append(wrong, fmt.Errorf("%s:%d: %s", name, m.line, m.msg))
	}
	if len(wrong) > 0 {
		return errors.Join(wrong...)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("%s: %s", name, strings.TrimPrefix(err.Error(), "json: "))
	}
	return nil
}

type place struct {
	line int
	path []string
	item bool
}

func (p place) String() string {
	name := strings.Join(p.path, ".")
	switch {
	case name == "":
		return "the file"
	case p.item:
		return "each of " + name
	}
	return name
}

func (p place) under(at pair) place {
	return place{line: at.line, path: append(slices.Clone(p.path), at.key)}
}

func misfits(at place, n *node, t reflect.Type) []*syntaxError {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if reflect.PointerTo(t).Implements(readsItself) {
		return refused(at, n, t)
	}
	var found []*syntaxError
	switch {
	case n.kind == kindSeq && t.Kind() == reflect.Slice:
		for _, it := range n.items {
			found = append(found, misfits(place{line: it.line, path: at.path, item: true}, it, t.Elem())...)
		}
	case n.kind == kindMap && t.Kind() == reflect.Map:
		for _, p := range n.pairs {
			found = append(found, misfits(at.under(p), p.val, t.Elem())...)
		}
	case n.kind == kindMap && t.Kind() == reflect.Struct:
		keys, types := settingsOf(t)
		for _, p := range n.pairs {
			i := slices.IndexFunc(keys, func(key string) bool { return strings.EqualFold(key, p.key) })
			if i >= 0 {
				found = append(found, misfits(at.under(p), p.val, types[i])...)
				continue
			}
			hint := " (allowed: " + strings.Join(keys, ", ") + ")"
			if near := cli.Closest(p.key, keys); near != "" {
				hint = "; did you mean " + near + "?"
			}
			found = append(found, synErr(p.line, "unknown key %q%s", p.key, hint))
		}
	default:
		return refused(at, n, t)
	}
	return found
}

func refused(at place, n *node, t reflect.Type) []*syntaxError {
	v, err := toValue(n)
	if err != nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	err = json.Unmarshal(raw, reflect.New(t).Interface())
	if err == nil {
		return nil
	}
	te, ok := errors.AsType[*json.UnmarshalTypeError](err)
	switch {
	case !ok:
		return []*syntaxError{synErr(at.line, "%s: %s", at, strings.TrimPrefix(err.Error(), "json: "))}
	case te.Type.Kind() != reflect.String:
		return []*syntaxError{synErr(at.line, "%s must be %s, got %s", at, n.bare(expected(te.Type)), n.given())}
	case n.kind == kindScalar:
		return []*syntaxError{synErr(at.line, "%s must be text: write %q with its quotes", at, n.str)}
	}
	return []*syntaxError{synErr(at.line, "%s must be text, got %s", at, n.given())}
}

func settingsOf(t reflect.Type) (keys []string, types []reflect.Type) {
	for i := range t.NumField() {
		f := t.Field(i)
		key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		switch {
		case f.Anonymous && key == "" && f.Type.Kind() == reflect.Struct:
			k, of := settingsOf(f.Type)
			keys, types = append(keys, k...), append(types, of...)
		case key != "" && key != "-":
			keys, types = append(keys, key), append(types, f.Type)
		}
	}
	return keys, types
}

func expected(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Slice:
		return "a list"
	case reflect.Map:
		return "a group of settings"
	case reflect.Struct:
		keys, _ := settingsOf(t)
		return "a group of settings (" + strings.Join(keys, ", ") + ")"
	case reflect.Bool:
		return "true or false"
	case reflect.Float32, reflect.Float64:
		return "a number"
	}
	return "a whole number"
}
