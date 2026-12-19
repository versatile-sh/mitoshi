package detect

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestVTCHintsBecomeOneFindingPerKindAndSubject(t *testing.T) {
	t.Parallel()
	in := model.Input{Run: model.Run{Status: model.StatusCompleted}, VTC: []model.VTCRun{
		{Hints: []model.VTCHint{{Kind: "slow-package", Subject: "ex/a", ImpactMS: 1000}, {Kind: "", Subject: "x"}}},
		{Hints: []model.VTCHint{{Kind: "slow-package", Subject: "ex/a", ImpactMS: 5000}, {Kind: "serial", Subject: "ex/b", ImpactMS: 2000}}},
	}}
	got := vtcHints{}.Detect(in)
	if len(got) != 2 || got[0].Target != "slow-package/ex/a" || *got[0].Savings.Seconds != 5 || got[0].Detector != "VTC001" || got[0].Severity != model.SeverityInfo {
		t.Fatalf("findings = %+v", got)
	}
	if len((vtcHints{}).Detect(model.Input{})) != 0 {
		t.Fatal("no records must raise nothing")
	}
}
