package diag

import (
	"slices"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestTheNameOfATaskIsNotPartOfWhatItsToolSays(t *testing.T) {
	t.Parallel()
	seg := segOf(t, "mise-tasks.txt")
	got := diagnoseSegment(seg)
	check(t, got, []want{
		{model.FailLint, "oxlint", "", "site/src/components/Bench.tsx", 57, "typescript-eslint(no-floating-promises)"},
		{model.FailBuild, "tsc", "", "site/src/lib/grid.ts", 41, "TS2322"},
	})
	for i, line := range []int{5, 15} {
		if got[i].LogLine != line {
			t.Errorf("%s is at line %d of the log, want %d", got[i].Title, got[i].LogLine, line)
		}
	}
	if want := []string{"site/src/lib/grid.ts(41,17): error TS2322: Type 'string | undefined' is not assignable to type 'string'.", "  Type 'undefined' is not assignable to type 'string'."}; !slices.Equal(got[1].Excerpt, want) {
		t.Errorf("excerpt = %q", got[1].Excerpt)
	}
	if seg.Lines[1] != "[lint:go] 0 issues." {
		t.Errorf("the log itself was changed: %q", seg.Lines[1])
	}
}

func TestOnlyATaskThatWasStartedLosesItsName(t *testing.T) {
	t.Parallel()
	lines := []string{"[lint] $ eslint .", "[lint] ok", "[warn] src/a.ts", "[error] src/b.ts: SyntaxError", "", "no name", "[lint]"}
	want := []string{"$ eslint .", "ok", "[warn] src/a.ts", "[error] src/b.ts: SyntaxError", "", "no name", ""}
	if got := withoutTasks(Segment{Lines: lines}).Lines; !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	if got := withoutTasks(Segment{Lines: lines[1:]}).Lines; !slices.Equal(got, lines[1:]) {
		t.Errorf("no command was seen, got %q", got)
	}
}
