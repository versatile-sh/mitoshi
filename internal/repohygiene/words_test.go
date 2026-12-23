package repohygiene

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

const refusedWords = "docs/site/src/plain-words.ts"

var published = sync.OnceValues(func() (map[string][]byte, error) {
	texts := []string{".go", ".ts", ".tsx", ".css", ".md", ".html", ".json", ".csv", ".txt", ".yml", ".yaml"}
	root, all := os.DirFS("../.."), map[string][]byte{}
	parts := []string{"README.md", "llms.txt", "action", "cmd", "deploy", "docs", "e2e", "examples", "internal", "skills", "tools", "web/DESIGN.md", "web/e2e", "web/src", "web/public/demo"}
	if _, err := fs.Stat(root, refusedWords); err == nil {
		parts = append(parts, "docs/site/app", "docs/site/src", "docs/site/scripts", "docs/site/README.md", "docs/site/DESIGN.md")
	}
	for _, part := range parts {
		err := fs.WalkDir(root, part, func(name string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case name == "docs/site", d.Name() == "node_modules":
				return fs.SkipDir
			case d.IsDir(), !slices.Contains(texts, path.Ext(name)), strings.HasSuffix(name, "_test.go"), strings.Contains(name, ".test."):
				return nil
			}
			all[name], err = fs.ReadFile(root, name)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return all, nil
})

func saysOnly(t *testing.T, explained map[string]int, want string, count func(low []byte) int) {
	t.Helper()
	all, err := published()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < 1000 {
		t.Errorf("only %d files were read", len(all))
	}
	for name, data := range all {
		if name == refusedWords {
			continue
		}
		if n := count(bytes.ToLower(data)); n != explained[name] {
			t.Errorf("%s says it %d times, want %d: %s", name, n, explained[name], want)
		}
	}
}

func TestTheLongestPathHasOneName(t *testing.T) {
	t.Parallel()
	explained := map[string]int{"docs/CONTRACT.md": 1, "docs/guide/14-concepts.md": 1, "web/src/features/help/glossary.ts": 1}
	saysOnly(t, explained, "critical path is called the longest path, only the glossaries and the list of refused words name the other one", func(low []byte) int {
		return bytes.Count(low, []byte("critical path")) + bytes.Count(low, []byte("critical-path"))
	})
}

func TestEveryRuleHasOneName(t *testing.T) {
	t.Parallel()
	old := []string{
		"shard imbalance", "dominant step", "duplicate work", "setup overhead", "underused runner", "cpu saturation", "memory pressure",
		"i/o bound", "timeout proximity", "waiting time p95", "history median", "infrastructure failure", "duration regression",
	}
	explained := map[string]int{
		"docs/CONTRACT.md": 10, "docs/guide/09-detectors-and-diagnosis.md": 6, "docs/guide/14-concepts.md": 1, "docs/pt-br/guide/14-concepts.md": 1, "web/src/features/help/glossary.ts": 2,
	}
	saysOnly(t, explained, "a rule has the name that internal/detect/describe.go gives it, only its page in the guide, the contract and the glossaries say the word of the specialists behind it, in brackets", func(low []byte) int {
		n := 0
		for _, word := range old {
			n += bytes.Count(low, []byte(word))
		}
		return n
	})
}

func TestTheFiguresHaveOneName(t *testing.T) {
	t.Parallel()
	old := []string{"wall time", "wall clock", "runner time", "queue time", "queue wait"}
	explained := map[string]int{"docs/guide/14-concepts.md": 3, "web/src/features/help/glossary.ts": 3, "web/src/features/search/places.ts": 1}
	want := "wall time is Duration, queue time and queue wait are Waiting time, runner time is Machine time, only the glossaries and the old names that the search still finds say the other words"
	saysOnly(t, explained, want, func(low []byte) int {
		n := -bytes.Count(low, []byte("wall clock of `zone`"))
		for _, word := range old {
			n += bytes.Count(low, []byte(word))
		}
		return n
	})
}

func TestQueueIsTheNameOfAPageAndOfNoFigure(t *testing.T) {
	t.Parallel()
	all, err := published()
	if err != nil {
		t.Fatal(err)
	}
	label := regexp.MustCompile(`(?:title|label|short|name)(?:=|: )["']Queue["']|>\s*Queue\s*<`)
	pages := map[string]int{"web/src/features/help/pageHelp.ts": 1, "web/src/features/queue/FleetQueuePage.tsx": 1, "web/src/features/trends/repoViews.ts": 1, "web/src/shell/nav.ts": 2}
	for name, data := range all {
		shown := strings.HasPrefix(name, "web/src/") || strings.HasPrefix(name, "docs/site/") && name != refusedWords
		if !shown || pages[name] == 0 && !bytes.Contains(data, []byte("Queue")) {
			continue
		}
		if n := len(label.FindAll(data, -1)); n != pages[name] {
			t.Errorf("%s names something Queue %d times, want %d: a figure is called Waiting time, a column Waited", name, n, pages[name])
		}
	}
}
