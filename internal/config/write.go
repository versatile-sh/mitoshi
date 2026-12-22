package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/atomicfile"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

// ErrFlowRoot is returned when a YAML file is written as one flow mapping, which Save cannot edit in place.
var ErrFlowRoot = errors.New("config: the file is one flow mapping; edit it by hand")

// Patch lists the managed keys Save rewrites; a nil field leaves the key as it is and an empty value removes it.
type Patch struct {
	Repos      *[]string
	Polling    *Polling
	Disable    *[]string
	Thresholds *map[string]map[string]float64
	Rules      *[]detect.RuleSpec
	Sinks      *[]notify.Spec
}

var errPatchText = errors.New("config: a repo, detector id or threshold key holds characters that cannot be written as a plain value")

func (p Patch) validate() error {
	var all []string
	if p.Repos != nil {
		all = append(all, *p.Repos...)
	}
	if p.Disable != nil {
		for _, id := range *p.Disable {
			if !detect.OfExtension(id) {
				all = append(all, id)
			}
		}
	}
	if p.Thresholds != nil {
		for id, m := range *p.Thresholds {
			all = append(all, id)
			for k := range m {
				all = append(all, k)
			}
		}
	}
	for _, v := range all {
		if v == "" || strings.TrimSpace(v) != v || strings.ContainsFunc(v, func(r rune) bool { return r < 0x20 || r == 0x7f || r == ':' || r == '#' }) {
			return errPatchText
		}
	}
	return nil
}

// UserPath returns where mitoshi creates its configuration when none exists: $XDG_CONFIG_HOME/mitoshi/mitoshi.yaml or ~/.config/mitoshi/mitoshi.yaml.
// It returns "" when neither variable is set.
func UserPath(env Env) string {
	if env == nil {
		return ""
	}
	if x := env("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "mitoshi", "mitoshi.yaml")
	}
	if h := env("HOME"); h != "" {
		return filepath.Join(h, ".config", "mitoshi", "mitoshi.yaml")
	}
	return ""
}

// Save applies p to the file at path, creating it when missing, and keeps every key it does not manage.
// The result is validated with Parse and written atomically; a file that fails validation is never replaced.
func Save(path string, p Patch, env Env) error {
	if err := p.validate(); err != nil {
		return err
	}
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}
	src, err := os.ReadFile(target)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("config: %w", err)
	}
	old := Default()
	if p.Rules != nil || p.Sinks != nil {
		if old, err = Parse(target, src, env); err != nil {
			return err
		}
	}
	var out []byte
	if strings.EqualFold(filepath.Ext(target), ".json") {
		out, err = editJSON(src, p)
	} else {
		out, err = editYAML(src, p, old)
	}
	if err != nil {
		return err
	}
	if _, err := Parse(target, out, env); err != nil {
		return err
	}
	return writeAtomic(target, out)
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	mode := os.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	tmp, err := os.CreateTemp(dir, ".mitoshi-*.tmp")
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	name := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return fmt.Errorf("config: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Chmod(mode); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("config: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("config: %w", err)
	}
	if err := atomicfile.SyncDir(dir); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return nil
}

func editJSON(src []byte, p Patch) ([]byte, error) {
	doc := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(src)) > 0 {
		if err := json.Unmarshal(src, &doc); err != nil {
			return nil, fmt.Errorf("config: %w", err)
		}
	}
	set := func(key string, v any, empty bool) error {
		if empty {
			delete(doc, key)
			return nil
		}
		text, err := scalarText(v)
		if err != nil {
			return err
		}
		doc[key] = json.RawMessage(text)
		return nil
	}
	if p.Repos != nil {
		if err := set("repos", *p.Repos, len(*p.Repos) == 0); err != nil {
			return nil, err
		}
	}
	if p.Polling != nil {
		if err := set("polling", *p.Polling, *p.Polling == (Polling{})); err != nil {
			return nil, err
		}
	}
	if p.Disable != nil {
		if err := set("disable", *p.Disable, len(*p.Disable) == 0); err != nil {
			return nil, err
		}
	}
	if p.Thresholds != nil {
		if err := set("thresholds", *p.Thresholds, len(*p.Thresholds) == 0); err != nil {
			return nil, err
		}
	}
	if p.Rules != nil {
		if err := set("rules", *p.Rules, len(*p.Rules) == 0); err != nil {
			return nil, err
		}
	}
	if p.Sinks != nil {
		if err := set("sinks", *p.Sinks, len(*p.Sinks) == 0); err != nil {
			return nil, err
		}
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	return out.Bytes(), nil
}

var topKey = regexp.MustCompile(`^(?:"[^"]*"|'[^']*'|[A-Za-z0-9_-]+)\s*:`)

func isBlankOrComment(line string) bool {
	t := strings.TrimSpace(line)
	return t == "" || strings.HasPrefix(t, "#")
}

func editYAML(src []byte, p Patch, old *Config) ([]byte, error) {
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	text = strings.TrimPrefix(text, "\xef\xbb\xbf")
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if text == "" {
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
	blocks := []struct {
		key  string
		body []string
		set  bool
	}{
		{"repos", reposBlock(p.Repos), p.Repos != nil},
		{"polling", pollingBlock(p.Polling), p.Polling != nil},
		{"disable", disableBlock(p.Disable), p.Disable != nil},
		{"thresholds", thresholdsBlock(p.Thresholds), p.Thresholds != nil},
	}
	for _, b := range blocks {
		if b.set {
			lines = replaceBlock(lines, b.key, b.body)
		}
	}
	if p.Rules != nil {
		lines = replaceItems(lines, "rules", ruleItems(old.Rules, *p.Rules))
	}
	if p.Sinks != nil {
		lines = replaceItems(lines, "sinks", sinkItems(old.Sinks, *p.Sinks))
	}
	if len(lines) == 0 {
		return []byte{}, nil
	}
	return []byte(strings.Join(lines, "\n") + "\n"), nil
}

func blockOf(lines []string, key string) (start, end int) {
	start, end = -1, len(lines)
	for i, l := range lines {
		if l == "" || l[0] == ' ' || l[0] == '#' || l[0] == '-' || !topKey.MatchString(l) {
			continue
		}
		name := strings.Trim(strings.TrimSpace(l[:strings.Index(l, ":")]), `"'`)
		if start >= 0 {
			end = i
			break
		}
		if name == key {
			start = i
		}
	}
	for start >= 0 && end > start+1 && isBlankOrComment(lines[end-1]) {
		end--
	}
	return start, end
}

func replaceBlock(lines []string, key string, body []string) []string {
	start, end := blockOf(lines, key)
	if start < 0 {
		return append(lines, body...)
	}
	out := append([]string(nil), lines[:start]...)
	out = append(out, body...)
	return append(out, lines[end:]...)
}

func reposBlock(v *[]string) []string {
	if v == nil || len(*v) == 0 {
		return nil
	}
	out := []string{"repos:"}
	for _, r := range *v {
		out = append(out, "  - "+r)
	}
	return out
}

func disableBlock(v *[]string) []string {
	if v == nil || len(*v) == 0 {
		return nil
	}
	ids := append([]string(nil), *v...)
	sort.Strings(ids)
	out := []string{"disable:"}
	for _, id := range ids {
		out = append(out, "  - "+wordText(id))
	}
	return out
}

func pollingBlock(v *Polling) []string {
	if v == nil || *v == (Polling{}) {
		return nil
	}
	out := []string{"polling:"}
	if v.FastS > 0 {
		out = append(out, "  fast_s: "+strconv.Itoa(v.FastS))
	}
	if v.SlowS > 0 {
		out = append(out, "  slow_s: "+strconv.Itoa(v.SlowS))
	}
	if v.ReconcileS > 0 {
		out = append(out, "  reconcile_s: "+strconv.Itoa(v.ReconcileS))
	}
	if v.IdleMaxS > 0 {
		out = append(out, "  idle_max_s: "+strconv.Itoa(v.IdleMaxS))
	}
	if v.HookWindowS > 0 {
		out = append(out, "  hook_window_s: "+strconv.Itoa(v.HookWindowS))
	}
	if v.Sync != "" {
		out = append(out, "  sync: "+v.Sync)
	}
	return out
}

func thresholdsBlock(v *map[string]map[string]float64) []string {
	if v == nil {
		return nil
	}
	ids := make([]string, 0, len(*v))
	for id, m := range *v {
		if len(m) > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Strings(ids)
	out := []string{"thresholds:"}
	for _, id := range ids {
		out = append(out, "  "+id+":")
		keys := make([]string, 0, len((*v)[id]))
		for k := range (*v)[id] {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			out = append(out, "    "+k+": "+strconv.FormatFloat((*v)[id][k], 'f', -1, 64))
		}
	}
	return out
}
