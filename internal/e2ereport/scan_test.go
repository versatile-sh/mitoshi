package e2ereport

import (
	"maps"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type reader struct {
	pattern *regexp.Regexp
	found   func(s string, m []string) []string
	read    func(s string) []string
	shape   [][]string
}

func lineReaders() map[string]reader {
	groups := func(_ string, m []string) []string { return m[1:3] }
	nothing := func(string, []string) []string { return []string{} }
	when := func(ok bool, found ...string) []string {
		if !ok {
			return nil
		}
		return append([]string{}, found...)
	}
	blank := []string{"", " ", "    ", "\t", "\r", "\n", "\f ", "\v", "\u00a0"}
	name := []string{"cart", "/w/a b", "C:", "é", "\xff", "", ":1", "a.b", "a\nb", "...", "x_1"}
	number := []string{"1", "12", "007", "", "x", "٣", "1x"}
	ending := []string{
		"js", "ts", "jsx", "tsx", "cjs", "cts", "cjsx", "ctsx", "mjs", "mts", "mjsx", "mtsx", "JS", "j\u017f", "xjs", "jss", "cs", "c\u017f", "k",
		"py", "rb", "ex", "exs", "EXS", "exss", "bats", "rs", "go", "feature", "Feature", "swift", "dart", "lua", "sh", "java", "kt", "\u212at", "php",
	}
	field := [][]string{{"location", "duration_ms", "_a1", "a-b", "é", ""}, {":", ":", ": ", "::", ""}, blank, {"|", "|-", "'a b'", "text", "", "a: b", "a\nb", "a\r"}}
	return map[string]reader{
		"script": {
			regexp.MustCompile(`\.[cm]?[jt]sx?$`), nothing, func(s string) []string { return when(isScript(s)) },
			[][]string{name, {".", ".", "", "..", ". "}, ending, {"", "", "", "\n", " ", "."}},
		},
		"source": {
			regexp.MustCompile(`(?i)\.(py|rb|[cm]?[jt]sx?|php|exs?|bats|rs|go|feature|swift|dart|lua|sh|cs|java|kt)$`), nothing,
			func(s string) []string { return when(looksLikeFile(s)) },
			[][]string{name, {".", ".", "", "..", ". "}, ending, {"", "", "", "\n", " ", "."}},
		},
		"place": {
			regexp.MustCompile(`^(.+?):(\d+)(?::\d+)?$`), groups,
			func(s string) []string {
				file, line, ok := placeIn(s)
				return when(ok, file, line)
			},
			[][]string{name, {"", ".js"}, {":", ":", "", "::"}, number, {"", ":", ":"}, number, {"", "", ":", "\n"}},
		},
		"field": {
			regexp.MustCompile(`^(\w+):\s*(.*)$`), groups,
			func(s string) []string {
				key, value, ok := yamlField(s)
				return when(ok && !strings.Contains(value, "\n"), key, value)
			},
			field,
		},
		"inner field": {
			regexp.MustCompile(`^\s+(\w+):\s*(.*)$`), groups,
			func(s string) []string {
				key, value, ok := innerField(s)
				return when(ok && !strings.Contains(value, "\n"), key, value)
			},
			append([][]string{blank}, field...),
		},
		"go place": {
			regexp.MustCompile(`^\s*([^\s:]+\.go):(\d+)(?::\d+)?: ?`),
			func(s string, m []string) []string { return []string{m[1], m[2], s[len(m[0]):]} },
			func(s string) []string {
				file, line, rest, ok := goPlace(s)
				return when(ok, file, line, rest)
			},
			[][]string{
				blank, {"cart", "cart", "/w/a", "é", "\xff", "a.b", "", "C:", "a b"}, {".go", ".go", "_test.go", "_test.go", "go", ".gox"}, {":", ":", ":", ":", " :", ""},
				{"1", "12", "007", "34", "5", "", "x", "٣"}, {":", ":", ":", ":", ""}, {"1", "12", "", "", "", "x"}, {":", ":", "", ""}, {" ", "  ", "", "\n"}, name,
			},
		},
		"go frame": {
			regexp.MustCompile(`^(?:===|---|\s+---) |^(?:PASS|FAIL|ok|exit status)\b`), nothing, func(s string) []string { return when(isGoFrame(s)) },
			[][]string{{"", "", "", "", " ", "\t", "\n  ", "\u00a0"}, {"===", "---", "---", "PASS", "FAIL", "ok", "exit status", "exit", "okay", "pass"}, {" ", " ", "", "\t", "_", "é", "1", "\n", ":"}, name},
		},
	}
}

func linesOf(shapes [][][]string) (lines []string) {
	rnd := rand.New(rand.NewPCG(7, 11))
	for _, shape := range shapes {
		for range 1000 {
			var line strings.Builder
			for _, slot := range shape {
				if rnd.IntN(12) == 0 {
					other := shapes[rnd.IntN(len(shapes))]
					slot = other[rnd.IntN(len(other))]
				}
				line.WriteString(slot[rnd.IntN(len(slot))])
			}
			lines = append(lines, line.String())
		}
	}
	return lines
}

func shapesOf(readers map[string]reader) [][][]string {
	shapes := [][][]string{
		{{"", "# "}, {"(in ", "(in ", "(in ", "(in", "( in "}, {"", "test "}, {"file ", "file ", "file ", "file"}, {"a.bats", "/w/a b", "x", "", "a\nb"}, {", line ", ", line ", ", line ", ", line"}, {"3", "12", "007", ""}, {")", ""}},
		{{"", "text\n", "    "}, {"Error:", "Error Trace:", "error:"}, {" ", "\n", ""}, {"Not equal", "/w/a_test.go:3", ""}, {"\n", ""}, {" Test:", "Messages:", ""}},
	}
	for _, name := range sortedKeys(readers) {
		shapes = append(shapes, readers[name].shape)
	}
	return shapes
}

func readLikePatterns(t *testing.T, readers map[string]reader, s string) (found []string) {
	t.Helper()
	for name, r := range readers {
		var want []string
		if m := r.pattern.FindStringSubmatch(s); m != nil {
			want, found = r.found(s, m), append(found, name)
		}
		if got := r.read(s); !slices.Equal(got, want) || (got == nil) != (want == nil) {
			t.Fatalf("%s of %q = %q, its pattern finds %q", name, s, got, want)
		}
	}
	for mark, pattern := range map[string]*regexp.Regexp{inFile: tapInFile, saidError: goSaid} {
		if pattern.MatchString(s) {
			if found = append(found, mark); !strings.Contains(s, mark) {
				t.Fatalf("%q is not looked for in %q", pattern, s)
			}
		}
	}
	return found
}

func TestLinesAreReadLikeTheirPatterns(t *testing.T) {
	t.Parallel()
	readers, reached := lineReaders(), map[string]int{}
	for _, s := range linesOf(shapesOf(readers)) {
		for _, name := range readLikePatterns(t, readers, s) {
			reached[name]++
		}
	}
	for _, name := range append(sortedKeys(readers), inFile, saidError) {
		if reached[name] < 50 {
			t.Errorf("only %d lines have what %s looks for", reached[name], name)
		}
	}
}

func FuzzLinesAreReadLikeTheirPatterns(f *testing.F) {
	readers := lineReaders()
	for lines := range slices.Chunk(linesOf(shapesOf(readers)), 200) {
		f.Add(lines[0])
	}
	f.Fuzz(func(t *testing.T, s string) { readLikePatterns(t, readers, s) })
}

func TestATestIsKnownByItsCleanNameInEveryForm(t *testing.T) {
	t.Parallel()
	out := &Report{Framework: model.StackGo, Source: model.E2ESourceGoJSON}
	u := newUnit(out, newRoom())
	for _, name := range []string{
		"|cart|adds", "|cart|adds\x01", "|cart|adds", "|cart| adds", "web|cart|adds", "web\x01|cart|adds", "|pay|adds", "|cart|a|b", "|cart|a\x00b", "|cart|a|b", "|cart|ab", "|cart|ab", "|cart|a\x00|b", "a|cart|b",
	} {
		parts := strings.Split(name, "|")
		u.add(unitCase{project: parts[0], spec: parts[1], titles: parts[2:], status: model.E2EAttemptPassed})
	}
	got := map[string]int{}
	for _, x := range out.Tests {
		got[strings.Join(append([]string{x.Test.Project, x.Test.Spec}, x.Test.TitlePath...), "|")] = len(x.Tries())
	}
	if want := map[string]int{"|cart|adds": 4, "web|cart|adds": 2, "|pay|adds": 1, "|cart|a|b": 3, "|cart|ab": 3, "a|cart|b": 1}; !maps.Equal(got, want) {
		t.Errorf("tests and their attempts = %v, want %v", got, want)
	}
}
