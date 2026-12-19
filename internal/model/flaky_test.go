package model

import "testing"

func TestQuarantineEntryMatchesTheNamesCIPrints(t *testing.T) {
	t.Parallel()
	q := QuarantineEntry{Suite: "pkg/store", Name: "TestSave"}
	for test, want := range map[string]bool{
		"TestSave":               true,
		"TestSave/case_one":      true,
		"pkg/store.TestSave":     true,
		"pkg/store::TestSave":    true,
		"TestSaveOther":          false,
		"pkg/other.TestSave":     false,
		"":                       false,
		"pkg/store TestSaveMore": false,
	} {
		if got := q.Matches(test); got != want {
			t.Errorf("Matches(%q) = %v, want %v", test, got, want)
		}
	}
	if (QuarantineEntry{}).Matches("x") {
		t.Error("an empty entry matches nothing")
	}
}
