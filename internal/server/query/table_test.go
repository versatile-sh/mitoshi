package query

import (
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	root    = "../../.."
	endless = 1 << 30
)

func tableOf(t *testing.T) known {
	t.Helper()
	k, err := load()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestEveryReadHasItsLineInTheTable(t *testing.T) {
	k, s := tableOf(t), readSource(t)
	for _, path := range slices.Sorted(maps.Keys(s.routes)) {
		r, ok := k.reads[path]
		if !ok {
			names, _ := s.readBy(s.routes[path][0])
			t.Errorf("reads.json has no line for %s, which reads %q", path, slices.Sorted(maps.Keys(names)))
			continue
		}
		for _, h := range s.routes[path] {
			names, limits := s.readBy(h)
			got, want := slices.Sorted(maps.Keys(names)), slices.Sorted(slices.Values(slices.Concat(r.names, r.ignores)))
			if !slices.Equal(got, want) {
				t.Errorf("%s reads %q, and reads.json says that it takes %q and ignores %q", path, got, r.names, r.ignores)
			}
			for name, most := range limits {
				if p, takes := r.params[name]; takes && most < endless && (p.Max == nil || *p.Max != int64(most)) {
					t.Errorf("%s takes %s up to %d, and reads.json says something else", path, name, most)
				}
			}
		}
	}
	for _, path := range slices.Sorted(maps.Keys(k.reads)) {
		if s.routes[path] == nil {
			t.Errorf("reads.json has a line for %s, which no route serves", path)
		}
	}
}

func TestTheTableSaysWhatEachParameterIs(t *testing.T) {
	k := tableOf(t)
	used := map[string]bool{}
	for path, r := range k.reads {
		if all := slices.Concat(r.names, r.ignores); len(slices.Compact(slices.Sorted(slices.Values(all)))) != len(all) {
			t.Errorf("%s names a parameter twice: %q", path, all)
		}
		for name, p := range r.params {
			used[name] = true
			if !slices.Contains([]string{"text", "time", typeNumber}, p.Type) || !strings.HasSuffix(p.Text, ".") || strings.Contains(p.Text, "\n") {
				t.Errorf("%s of %s is no text, time or number with a sentence about it: %+v", name, path, p)
			}
			if p.Type != typeNumber && (p.Min != nil || p.Max != nil) || p.Min != nil && p.Max != nil && *p.Min > *p.Max {
				t.Errorf("%s of %s has a range that means nothing", name, path)
			}
		}
	}
	for name, others := range k.alike {
		for _, other := range others {
			if !used[other] {
				t.Errorf("%q is said to be like %q, which no read takes", name, other)
			}
		}
	}
}

var (
	example  = regexp.MustCompile("(?:([A-Z]+) )?(/api/[a-z0-9/_{}-]+)\\?([^\\s\"'`<>)|]*)")
	optional = strings.NewReplacer("[", "", "]", "", "\\", "")
)

func TestTheDocumentsAskOnlyForWhatAReadTakes(t *testing.T) {
	k := tableOf(t)
	asked := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && slices.Contains([]string{".git", "node_modules", "testdata", "static"}, d.Name()):
			return filepath.SkipDir
		case d.IsDir() || strings.HasSuffix(path, "_test.go") || !slices.Contains([]string{".go", ".md", ".sh", ".txt", ".yaml", ".yml"}, filepath.Ext(path)):
			return nil
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, found := range example.FindAllStringSubmatch(string(text), -1) {
			r, ok := k.reads[found[2]]
			if !ok || found[1] != "" && found[1] != http.MethodGet {
				continue
			}
			asked++
			values, err := url.ParseQuery(strings.TrimRight(optional.Replace(found[3]), ".,;:"))
			if err != nil {
				t.Errorf("%s: %s: %v", path, found[0], err)
			}
			for name := range values {
				if _, ok := r.params[name]; !ok {
					t.Errorf("%s asks for %s: %s", path, found[0], k.unknown(r, name))
				}
			}
		}
		return nil
	})
	if err != nil || asked < 50 {
		t.Errorf("%d addresses were looked at, %v", asked, err)
	}
}

func TestTheContractHasEveryParameter(t *testing.T) {
	text, err := os.ReadFile(root + "/docs/CONTRACT.md")
	if err != nil {
		t.Fatal(err)
	}
	k := tableOf(t)
	said := map[string]map[string]bool{}
	for line := range strings.Lines(string(text)) {
		cell, _, _ := strings.Cut(strings.ReplaceAll(strings.TrimPrefix(line, "| "), `\|`, "/"), " | ")
		if !strings.HasPrefix(cell, "`GET "+apiPrefix) {
			continue
		}
		at := ""
		for _, code := range regexp.MustCompile("`([^`]*)`").FindAllStringSubmatch(cell, -1) {
			path, raw, _ := strings.Cut(strings.TrimPrefix(optional.Replace(code[1]), "GET "), "?")
			if strings.HasPrefix(path, apiPrefix) {
				at = path
			} else {
				raw = path
			}
			if said[at] == nil {
				said[at] = map[string]bool{}
			}
			for part := range strings.SplitSeq(raw, "&") {
				if name, _, ok := strings.Cut(part, "="); ok {
					said[at][name] = true
				}
			}
		}
	}
	for _, path := range slices.Sorted(maps.Keys(k.reads)) {
		names, ok := said[path]
		if !ok {
			t.Errorf("docs/CONTRACT.md has no row for GET %s", path)
			continue
		}
		if got, want := slices.Sorted(maps.Keys(names)), slices.Sorted(slices.Values(k.reads[path].names)); !slices.Equal(got, want) {
			t.Errorf("docs/CONTRACT.md says that GET %s takes %q, and it takes %q", path, got, want)
		}
	}
}
