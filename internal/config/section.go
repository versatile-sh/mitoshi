package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// SaveSection merges values into the top-level mapping key of the YAML or JSON file at path, creating the file when missing.
// check sees the whole result before it is written; a file that fails it is never replaced.
func SaveSection(path, key string, values map[string]any, check func(name string, doc []byte) error) error {
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}
	src, err := os.ReadFile(target)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("config: %w", err)
	}
	merged, err := mergeSection(target, src, key, values)
	if err != nil {
		return err
	}
	var out []byte
	if strings.EqualFold(filepath.Ext(target), ".json") {
		out, err = editJSONSection(src, key, merged)
	} else {
		out, err = editYAMLSection(src, key, merged)
	}
	if err != nil {
		return err
	}
	if check != nil {
		if err := check(filepath.Base(target), out); err != nil {
			return err
		}
	}
	return writeAtomic(target, out)
}

func mergeSection(name string, src []byte, key string, values map[string]any) (map[string]any, error) {
	merged := map[string]any{}
	if len(bytes.TrimSpace(src)) > 0 {
		raw, err := ToJSON(src)
		if err != nil {
			return nil, fmt.Errorf("config: %s: %w", filepath.Base(name), err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("config: %s: %w", filepath.Base(name), err)
		}
		if cur, ok := doc[key].(map[string]any); ok {
			merged = cur
		}
	}
	for k, v := range values {
		merged[k] = v
	}
	return merged, nil
}

func editJSONSection(src []byte, key string, section map[string]any) ([]byte, error) {
	doc := map[string]any{}
	if len(bytes.TrimSpace(src)) > 0 {
		if err := json.Unmarshal(src, &doc); err != nil {
			return nil, fmt.Errorf("config: %w", err)
		}
	}
	doc[key] = section
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	return buf.Bytes(), nil
}

func editYAMLSection(src []byte, key string, section map[string]any) ([]byte, error) {
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if strings.TrimSpace(text) == "" {
		lines = nil
	}
	for _, l := range lines {
		if isBlankOrComment(l) || l == "---" {
			continue
		}
		if l[0] == '{' || l[0] == '[' {
			return nil, ErrFlowRoot
		}
		break
	}
	keys := make([]string, 0, len(section))
	for k := range section {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	body := []string{key + ":"}
	for _, k := range keys {
		v, err := scalarText(section[k])
		if err != nil {
			return nil, err
		}
		body = append(body, "  "+k+": "+v)
	}
	lines = replaceBlock(lines, key, body)
	return []byte(strings.Join(lines, "\n") + "\n"), nil
}

func scalarText(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", fmt.Errorf("config: %w", err)
	}
	return strings.TrimSpace(buf.String()), nil
}
