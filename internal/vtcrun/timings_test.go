package vtcrun

import (
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func timingRuns() []model.VTCRun {
	at := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	return []model.VTCRun{
		{Task: "unit", Start: at, Units: []model.VTCUnit{
			{Key: "ex/a", Package: true, MS: 400, Pass: true},
			{Key: "ex/a TestOne", MS: 100, Pass: true},
			{Key: "ex/a TestTwo", MS: 50, Pass: true, Cached: true},
		}},
		{Task: "unit", Start: at.Add(time.Hour), Units: []model.VTCUnit{
			{Key: "ex/a TestOne", MS: 300, Pass: true},
			{Key: "ex/a", Package: true, MS: 900, Pass: false},
		}},
		{Task: "e2e", Start: at, Units: []model.VTCUnit{{Key: "ex/e2e", Package: true, MS: 9, Pass: true}}},
	}
}

func TestTimingsRendersTheMedianPerUnitInVTCFormat(t *testing.T) {
	t.Parallel()
	got := string(Timings(timingRuns(), "unit"))
	want := `{
  "schema": 2,
  "keep": 5,
  "step": "unit",
  "units": {
    "ex/a": {"samples":[{"ms":400,"at":"2026-12-19T10:00:00Z","pass":true}]},
    "ex/a TestOne": {"samples":[{"ms":200,"at":"2026-12-19T11:00:00Z","pass":true}]}
  }
}
`
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if strings.Contains(got, "TestTwo") || strings.Contains(got, "e2e") {
		t.Fatalf("cached or other-task unit leaked:\n%s", got)
	}
}

func TestTimingsWithNoUnitsIsAnEmptyValidFile(t *testing.T) {
	t.Parallel()
	if got := string(Timings(nil, "")); got != "{\n  \"schema\": 2,\n  \"keep\": 5,\n  \"units\": {}\n}\n" {
		t.Fatalf("got %q", got)
	}
}
