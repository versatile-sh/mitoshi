package diag

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestMarkQuarantinedFlagsOnlyTheNamedTests(t *testing.T) {
	t.Parallel()
	in := []model.Failure{{ID: "a", Test: "TestSave/case"}, {ID: "b", Test: "TestOther"}, {ID: "c"}}
	got := MarkQuarantined(in, []model.QuarantineEntry{{Suite: "pkg", Name: "TestSave"}})
	if !got[0].Quarantined || got[1].Quarantined || got[2].Quarantined {
		t.Fatalf("marks = %+v", got)
	}
	if in[0].Quarantined {
		t.Error("the input slice must stay untouched")
	}
	if same := MarkQuarantined(in, nil); &same[0] != &in[0] {
		t.Error("without a quarantine the input is returned as is")
	}
}
