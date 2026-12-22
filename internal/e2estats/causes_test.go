package e2estats

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func brokeWith(id, cause string, o model.E2EOutcome, state string, errors ...model.E2EError) model.E2ETestRecord {
	t := made(id, o)
	t.Failure = state
	r := model.E2ETestRecord{Test: t}
	for _, e := range errors {
		r.Attempts = append(r.Attempts, model.E2EAttempt{Status: model.E2EAttemptFailed, Fingerprint: cause, Errors: []model.E2EError{e}})
	}
	return r
}

func causesOf(groups []model.E2EFailureGroup, tests ...model.E2ETestRecord) model.E2ECauses {
	run := model.E2ERunRecord{Run: model.E2ERun{Framework: "pytest", FailureGroups: groups}, Tests: tests}
	for _, t := range tests {
		run.Run.Tests = append(run.Run.Tests, t.Test)
	}
	rec := model.E2ERecord{Runs: []model.E2ERunRecord{run}}
	return Causes(rec.Report(), rec.Details())
}

func said(c model.E2ECauses) (out []string) {
	for _, one := range c.Causes {
		text := one.ID + ":"
		for _, t := range one.Tests {
			text += " " + t.ID
		}
		out = append(out, text)
	}
	return out
}

func TestTheCauseThatBreaksMostComesFirstWithTheTextOfOneFailure(t *testing.T) {
	t.Parallel()
	boom, slow := model.E2EError{Message: "expected 3, got 4", Stack: "cart.py:9", File: "tests/cart.py", Line: 12}, model.E2EError{Message: "timed out"}
	aside := brokeWith("aside", "slow", model.E2EFailed, model.E2EFailureNew, slow)
	aside.Test.Quarantine = &model.QuarantineEntry{Name: "aside"}
	got := causesOf(
		[]model.E2EFailureGroup{
			{ID: "slow", Message: "timed out", Tests: []string{"aside", "sometimes"}},
			{ID: "one", Message: "alone", Tests: []string{"known"}},
			{ID: "boom", Message: "expected N, got N", Tests: []string{"old", "a", "passes", "b"}},
		},
		aside, brokeWith("old", "boom", model.E2EFailed, model.E2EFailureKnown, boom), brokeWith("a", "boom", model.E2EFailed, model.E2EFailureNew, boom),
		brokeWith("b", "boom", model.E2EFailed, model.E2EFailureUnknown, boom), brokeWith("sometimes", "slow", model.E2EFlaky, "", slow),
		brokeWith("known", "one", model.E2EFailed, model.E2EFailureKnown), brokeWith("silent", "", model.E2EFailed, model.E2EFailureNew), brokeWith("passes", "boom", model.E2EPassed, "", boom),
	)
	if want := []string{"boom: a b old", ": silent", "one: known", "slow: sometimes aside"}; !slices.Equal(said(got), want) || got.Total != 4 {
		t.Fatalf("causes = %q of %d, want %q", said(got), got.Total, want)
	}
	if e := got.Causes[0].Error; e != boom {
		t.Errorf("the text of a failure = %+v", e)
	}
	if e := got.Causes[2].Error; e.Message != "alone" {
		t.Errorf("without the attempts the text of the group stays: %+v", e)
	}
	if last := got.Causes[3].Tests[1]; !last.Quarantined || got.Causes[1].Error != (model.E2EError{}) || got.Causes[0].Framework != "pytest" {
		t.Errorf("causes = %+v", got.Causes)
	}
}

func TestTheCausesOfARunAreCut(t *testing.T) {
	t.Parallel()
	var groups []model.E2EFailureGroup
	var tests []model.E2ETestRecord
	for i := range maxCauses + 5 {
		id := fmt.Sprintf("c%d", i)
		g := model.E2EFailureGroup{ID: id}
		for j := range maxCauseTests + 3 {
			name := fmt.Sprintf("%s-%d", id, j)
			g.Tests = append(g.Tests, name)
			tests = append(tests, brokeWith(name, id, model.E2EFailed, model.E2EFailureNew, model.E2EError{Message: strings.Repeat("é", maxCauseText)}))
		}
		groups = append(groups, g)
	}
	got := causesOf(groups, tests...)
	if len(got.Causes) != maxCauses || got.Total != maxCauses+5 || len(got.Causes[0].Tests) != maxCauseTests || got.Causes[0].Total != maxCauseTests+3 {
		t.Fatalf("%d of %d causes, %d of %d tests", len(got.Causes), got.Total, len(got.Causes[0].Tests), got.Causes[0].Total)
	}
	if text := got.Causes[0].Error.Message; text != strings.Repeat("é", maxCauseText/2) {
		t.Errorf("%d bytes: %.80q", len(text), text)
	}
}

func TestARunWithoutFailuresHasNoCause(t *testing.T) {
	t.Parallel()
	if got := causesOf(nil, brokeWith("a", "", model.E2EPassed, "")); got.Causes == nil || len(got.Causes) != 0 || got.Total != 0 {
		t.Errorf("causes = %+v", got)
	}
}
