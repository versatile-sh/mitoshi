package e2ereport

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func golden(t testing.TB, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestARealPlaywrightRunKeepsItsComparisons(t *testing.T) {
	t.Parallel()
	one := collect(t, 1, "blob-report-1", archive(t, map[string]string{"report-1.zip": golden(t, "playwright/report-1.zip")}))
	two := collect(t, 2, "blob-report-2", archive(t, map[string]string{"report-2.zip": golden(t, "playwright/report-2.zip")}))
	got, notes := run(t, one, two)
	totals := got.Run.Totals
	if totals.Tests != 16 || totals.Passed != 8 || totals.Failed != 4 || *totals.Flaky != 2 || totals.Skipped != 2 || *totals.NotRun != 0 {
		t.Errorf("totals = %+v", totals)
	}
	if s := got.Run.Shards; s == nil || s.Total != 3 || !slices.Equal(s.Reported, []int{1, 2}) || !slices.Equal(s.Missing, []int{3}) || !hasNote(notes, model.SkipMissingShard, 3) {
		t.Errorf("shards = %+v, notes = %+v", s, notes)
	}
	for _, project := range []string{"desktop", "phone"} {
		look := find(t, got, project, "keeps the look of the page @visual")
		if look.Test.Spec != "look.spec.ts" || look.Test.Outcome != model.E2EFailed || len(look.Attempts) != 3 {
			t.Fatalf("%s: %+v with %d attempts", project, look.Test, len(look.Attempts))
		}
		for _, a := range look.Attempts {
			var roles []string
			for _, m := range a.Media {
				if m.Role != "" && m.Available && m.Loc.Inner != "" {
					roles = append(roles, m.Role)
				}
			}
			slices.Sort(roles)
			if !slices.Equal(roles, []string{model.E2ERoleActual, model.E2ERoleDiff, model.E2ERoleExpected}) {
				t.Errorf("%s, retry %d: comparison = %v of %+v", project, a.Retry, roles, a.Media)
			}
		}
		wrong := find(t, got, project, "knows that the discount is wrong")
		if wrong.Test.Outcome != model.E2EPassed || wrong.Test.Expected != model.E2EAttemptFailed || wrong.Attempts[0].Status != model.E2EAttemptFailed {
			t.Errorf("%s: an expected failure is %+v", project, wrong.Test)
		}
	}
}
