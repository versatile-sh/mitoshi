package provider

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

var unsupportedKeywords = []string{
	"$ref", "$defs", "definitions", "oneOf", "anyOf", "allOf", "not", "if", "then", "else", "const", "pattern",
	"patternProperties", "propertyNames", "uniqueItems", "multipleOf", "exclusiveMinimum", "exclusiveMaximum",
	"minProperties", "maxProperties", "dependentRequired", "dependentSchemas", "contains", "prefixItems",
}

// Schema is a parsed JSON Schema of the supported subset: type, enum, properties, required, additionalProperties, items, bounds and lengths.
type Schema struct{ root any }

// CompileSchema parses raw once and rejects any keyword outside the supported subset; an empty schema accepts everything.
func CompileSchema(raw json.RawMessage) (*Schema, error) {
	var s any = map[string]any{}
	if len(bytes.TrimSpace(raw)) != 0 {
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, fmt.Errorf("tool schema is not valid JSON: %w", err)
		}
	}
	if err := rejectUnsupported("schema", s); err != nil {
		return nil, err
	}
	return &Schema{root: s}, nil
}

func rejectUnsupported(path string, s any) error {
	x, ok := s.(map[string]any)
	if !ok {
		return nil
	}
	for _, k := range unsupportedKeywords {
		if _, ok := x[k]; ok {
			return fmt.Errorf("tool schema uses unsupported keyword %s at %s", k, path)
		}
	}
	props, _ := x["properties"].(map[string]any)
	for name, sub := range props {
		if err := rejectUnsupported(path+".properties."+name, sub); err != nil {
			return err
		}
	}
	for _, k := range []string{"items", "additionalProperties"} {
		if err := rejectUnsupported(path+"."+k, x[k]); err != nil {
			return err
		}
	}
	return nil
}

// ValidateJSON compiles schema and validates doc against it; see Schema.Validate.
func ValidateJSON(schema, doc json.RawMessage) error {
	s, err := CompileSchema(schema)
	if err != nil {
		return err
	}
	return s.Validate(doc)
}

// Validate checks doc against the schema.
func (s *Schema) Validate(doc json.RawMessage) error {
	var v any
	dec := json.NewDecoder(bytes.NewReader(doc))
	if err := dec.Decode(&v); err != nil {
		return fmt.Errorf("input is not valid JSON: %w", err)
	}
	if dec.More() {
		return errors.New("input has trailing data")
	}
	return check("input", s.root, v)
}

func check(path string, schema, v any) error {
	sm, ok := schema.(map[string]any)
	if !ok {
		return nil
	}
	if t, ok := sm["type"]; ok && !typeMatches(t, v) {
		return fmt.Errorf("%s must be of type %v", path, t)
	}
	if enum, ok := sm["enum"].([]any); ok && !slices.ContainsFunc(enum, func(e any) bool { return jsonEqual(e, v) }) {
		return fmt.Errorf("%s is not one of the allowed values: %s", path, listed(enum))
	}
	switch x := v.(type) {
	case map[string]any:
		return checkObject(path, sm, x)
	case []any:
		return checkArray(path, sm, x)
	case string:
		n := utf8.RuneCountInString(x)
		if m, ok := num(sm["minLength"]); ok && float64(n) < m {
			return fmt.Errorf("%s is shorter than %v", path, m)
		}
		if m, ok := num(sm["maxLength"]); ok && float64(n) > m {
			return fmt.Errorf("%s is longer than %v", path, m)
		}
	case float64:
		if m, ok := num(sm["minimum"]); ok && x < m {
			return fmt.Errorf("%s is below %v", path, m)
		}
		if m, ok := num(sm["maximum"]); ok && x > m {
			return fmt.Errorf("%s is above %v", path, m)
		}
	}
	return nil
}

func listed(enum []any) string {
	out := make([]string, len(enum))
	for i, v := range enum {
		out[i] = fmt.Sprint(v)
	}
	return strings.Join(out, ", ")
}

func checkObject(path string, sm map[string]any, obj map[string]any) error {
	props, _ := sm["properties"].(map[string]any)
	if req, ok := sm["required"].([]any); ok {
		for _, r := range req {
			name, _ := r.(string)
			if _, present := obj[name]; !present {
				return fmt.Errorf("%s.%s is required", path, name)
			}
		}
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		sub, known := props[k]
		if !known {
			if ap, ok := sm["additionalProperties"]; ok {
				if b, isBool := ap.(bool); isBool && !b {
					return fmt.Errorf("%s.%s is not allowed; %s takes %s", path, k, path, cmp.Or(strings.Join(slices.Sorted(maps.Keys(props)), ", "), "nothing"))
				}
				if _, isMap := ap.(map[string]any); isMap {
					sub = ap
				}
			}
		}
		if err := check(path+"."+k, sub, obj[k]); err != nil {
			return err
		}
	}
	return nil
}

func checkArray(path string, sm map[string]any, arr []any) error {
	if m, ok := num(sm["minItems"]); ok && float64(len(arr)) < m {
		return fmt.Errorf("%s has fewer than %v items", path, m)
	}
	if m, ok := num(sm["maxItems"]); ok && float64(len(arr)) > m {
		return fmt.Errorf("%s has more than %v items", path, m)
	}
	for i, e := range arr {
		if err := check(fmt.Sprintf("%s[%d]", path, i), sm["items"], e); err != nil {
			return err
		}
	}
	return nil
}

func typeMatches(t any, v any) bool {
	switch x := t.(type) {
	case string:
		return oneType(x, v)
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok && oneType(s, v) {
				return true
			}
		}
	}
	return false
}

func oneType(t string, v any) bool {
	switch t {
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "null":
		return v == nil
	case "number":
		_, ok := v.(float64)
		return ok
	case "integer":
		f, ok := v.(float64)
		return ok && f == math.Trunc(f)
	}
	return false
}

func num(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
