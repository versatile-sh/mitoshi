package junit

import (
	"maps"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type reader struct {
	pattern *regexp.Regexp
	found   func(s string, m []string) []string
	read    func(s string) []string
	shape   [][]string
}

func lineReaders() map[string]reader {
	blank := []string{"", " ", "    ", "\t", "\r", "\n", "\f ", "\v", "\u00a0"}
	name := []string{"adds", "", "a # b", "é", "\xff", "a#", `\#`, "#", "a\nb"}
	return map[string]reader{
		"subtest": {
			regexp.MustCompile(`^(\s*)# Subtest:\s*(.*)$`),
			func(_ string, m []string) []string { return []string{strconv.Itoa(len(m[1])), m[2]} },
			func(s string) []string {
				indent, name, ok := tapSubtest(s)
				if !ok {
					return nil
				}
				return []string{strconv.Itoa(indent), name}
			},
			[][]string{blank, {"# Subtest:", "# Subtest:", "#Subtest:", "# subtest:"}, blank, name},
		},
		"plan": {
			regexp.MustCompile(`^1\.\.(\d+)`),
			func(_ string, m []string) []string {
				if n, err := strconv.Atoi(m[1]); err != nil || n == 0 {
					return nil
				}
				return []string{strings.TrimLeft(m[1], "0")}
			},
			func(s string) []string {
				n := tapPlan(s)
				if n == 0 {
					return nil
				}
				return []string{strconv.Itoa(n)}
			},
			[][]string{{"1..", "1..", " 1..", "1.", "11.."}, {"0", "12", "007", "99999999999999999999", "", "x", "٣"}, name},
		},
		"duration": {
			regexp.MustCompile(`^duration_ms:\s*([0-9.eE+-]+)`),
			func(_ string, m []string) []string { return m[1:2] },
			func(s string) []string {
				ms := tapDuration(s)
				if ms == "" {
					return nil
				}
				return []string{ms}
			},
			[][]string{{"duration_ms:", "duration_ms:", "duration_ms", " duration_ms:"}, blank, {"1.5", "2e-3", "+", "", "x", "1,5"}, name},
		},
		"time": {
			regexp.MustCompile(`\s+#\s*time=([0-9.]+)(ms|s)?$`),
			func(s string, m []string) []string { return []string{s[:len(s)-len(m[0])], m[1], m[2]} },
			func(s string) []string {
				before, took, unit, ok := tapTime(s)
				if !ok {
					return nil
				}
				return []string{before, took, unit}
			},
			[][]string{name, blank, {"#", "#", "#", "#", "##", ""}, blank, {"time=", "time=", "time=", "time=", "time", "Time="}, {"1.5", "12", "1.2.3", "."}, {"", "", "ms", "ms", "s", "s", "sm", "ms ", "s\n"}},
		},
		"directive": {
			regexp.MustCompile(`(?i)\s+#\s*(skip\w*|todo)\b.*$`),
			func(s string, m []string) []string {
				return []string{s[:len(s)-len(m[0])], strconv.FormatBool(strings.EqualFold(m[1], "todo"))}
			},
			func(s string) []string {
				before, todo, ok := tapDirective(s)
				if !ok {
					return nil
				}
				return []string{before, strconv.FormatBool(todo)}
			},
			[][]string{
				name, blank, {"#", "#", "# #", ""}, blank, {"skip", "SKIP", "\u017fkip", "s\u212aIp", "skp", "todo", "TODO", "ToDo", "tod"},
				{"", "ped", "_1", " why", "x", "\n", "é", "\u017f", ".", " # todo", " # skip\n"}, name,
			},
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

var colours = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

func shapesOf(readers map[string]reader) [][][]string {
	shapes := [][][]string{{{"", "a"}, {"\x1b[", "\x1b[", "\x1b", "["}, {"", "31", "1;31", ";", ":"}, {"m", "K", "", " ", "é", "\x1b[0m"}, {"b", "\x1b[", "\x1b[39m"}}}
	for _, name := range slices.Sorted(maps.Keys(readers)) {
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
	plain := colours.ReplaceAllString(s, "")
	if got := withoutColour(s); got != plain {
		t.Fatalf("%q without colour = %q, its pattern leaves %q", s, got, plain)
	}
	if plain != s {
		found = append(found, "colours")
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
	for _, name := range append(slices.Collect(maps.Keys(readers)), "colours") {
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
