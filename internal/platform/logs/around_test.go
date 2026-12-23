package logs

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func numbersOf(a model.LogAround) []int {
	out := make([]int, len(a.Lines))
	for i, l := range a.Lines {
		out[i] = l.N
	}
	return out
}

func at(after time.Duration) Place { return Place{T: t0.Add(after)} }

func TestAroundGivesTheLinesBeforeAndAfterOneLine(t *testing.T) {
	t.Parallel()
	for name, place := range map[string]Place{"by its time": at(5 * time.Second), "by its number": {N: 7}} {
		got, ok := Around(model.JobLog{Text: sampleLog}, place, 2)
		if !ok || got.From != 7 || got.To != 7 || !slices.Equal(numbersOf(got), []int{4, 6, 7, 8, 9}) {
			t.Fatalf("%s: %+v, %v", name, got, ok)
		}
		if got.Lines[2].Text != "--- FAIL: TestThing (0.01s)" || got.Lines[0].Text != "##[group]Run go test ./..." {
			t.Fatalf("%s: lines = %+v", name, got.Lines)
		}
	}
}

func TestAroundStopsAtTheEndsOfTheLog(t *testing.T) {
	t.Parallel()
	first, ok := Around(model.JobLog{Text: "\ufeff" + sampleLog, SkippedLines: 100}, at(time.Second), 5)
	if !ok || first.From != 101 || !slices.Equal(numbersOf(first), []int{101, 103, 104, 106, 107, 108}) {
		t.Fatalf("first line: %+v, %v", first, ok)
	}
	last, ok := Around(model.JobLog{Text: sampleLog}, at(7*time.Second), 5)
	if !ok || last.To != 9 || !slices.Equal(numbersOf(last), []int{3, 4, 6, 7, 8, 9}) {
		t.Fatalf("last line: %+v, %v", last, ok)
	}
}

func TestAroundCountsNoLineThatOnlyDraws(t *testing.T) {
	t.Parallel()
	text := strings.Join([]string{
		"error[E0308]: mismatched types", "  --> src/main.rs:2:18", "   |", "2  | let x: i32 = \"a\";",
		"   |              ^^^ expected `i32`", "   |", "==========", "┌────┬────┐", "**** ----", "help: change the type",
	}, "\n")
	got, ok := Around(model.JobLog{Text: text}, Place{N: 5}, 3)
	if !ok || !slices.Equal(numbersOf(got), []int{1, 2, 4, 5, 10}) {
		t.Fatalf("%+v, %v", got, ok)
	}
	if got, ok := Around(model.JobLog{Text: text}, Place{N: 7}, 1); !ok || !slices.Equal(numbersOf(got), []int{5, 7, 10}) {
		t.Fatalf("an opened rule: %+v, %v", got, ok)
	}
}

func TestAroundFindsNoLineElsewhere(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{"another time": sampleLog, "no times": "compiling\n\ndone\n", "nothing": ""} {
		if got, ok := Around(model.JobLog{Text: text}, at(time.Hour), 5); ok {
			t.Errorf("%s: %+v", name, got)
		}
	}
	for name, place := range map[string]Place{"no time": {}, "a number past the end": {N: 40}, "a number left out": {N: 3}} {
		if got, ok := Around(model.JobLog{Text: "compiling\ndone\n", SkippedLines: 10}, place, 5); ok {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestAroundKeepsTheLinesOfOneMomentTogetherAndShort(t *testing.T) {
	t.Parallel()
	moment := t0.Add(1234567 * time.Nanosecond)
	var b strings.Builder
	for i := range 200 {
		fmt.Fprintf(&b, "%s line %d %s\r\n", moment.Format("2006-01-02T15:04:05.0000000Z"), i, strings.Repeat("x", 3000))
	}
	got, ok := Around(model.JobLog{Text: b.String()}, Place{T: moment.Truncate(time.Microsecond)}, 5)
	if !ok || got.From != 1 || got.To != maxTwins || len(got.Lines) != maxTwins+5 {
		t.Fatalf("from %d to %d, %d lines, %v", got.From, got.To, len(got.Lines), ok)
	}
	if len(got.Lines[0].Text) != maxLineBytes {
		t.Fatalf("a line of %d bytes", len(got.Lines[0].Text))
	}
}
