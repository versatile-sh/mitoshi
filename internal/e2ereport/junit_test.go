package e2ereport

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func unsharded(t testing.TB) string {
	t.Helper()
	blob := strings.Replace(sampleBlob(t), `"shard":{"current":1,"total":3}`, `"shard":null`, 1)
	return strings.Replace(blob, `"startTime":1790000000000,"status":"failed"`, `"startTime":1790000000000,"status":"passed"`, 1)
}

func besideBlob(names ...string) string {
	b := strings.Builder{}
	b.WriteString(`<testsuites id="" name=""><testsuite name="e2e/a.spec.ts" hostname="chromium">`)
	for _, name := range names {
		failure := ""
		if name, failure, _ = strings.Cut(name, "!"); failure != "" {
			failure = `<failure message="` + failure + `">` + failure + `</failure>`
		}
		fmt.Fprintf(&b, `<testcase name="%s" classname="e2e/a.spec.ts" time="3">%s</testcase>`, name, failure)
	}
	b.WriteString(`</testsuite></testsuites>`)
	return b.String()
}

func TestAJUnitFileThatWasCutIsTold(t *testing.T) {
	t.Parallel()
	cut := func(s, at string) string { return s[:strings.Index(s, at)] }
	other := `<testsuites><testsuite name="pkg" hostname="runner-7"><testcase name="TestA" classname="pkg"/><testcase name="TestB"`
	for name, tc := range map[string]struct {
		in    string
		notes []model.CoverageNote
	}{
		"after a browser test":        {cut(playwrightJUnit, `<testsuite name="b.spec.ts"`), []model.CoverageNote{{Reason: model.SkipFailed, Count: 1}}},
		"before its first test":       {cut(playwrightJUnit, `<testcase`), nil},
		"a file of unit tests":        {other, []model.CoverageNote{{Reason: model.SkipFailed, Count: 1}}},
		"a page that is not a report": {"<html><body><p>open", nil},
		"a whole browser report":      {playwrightJUnit, nil},
	} {
		if got := collect(t, 1, "junit", archive(t, map[string]string{"junit.xml": tc.in})); !reflect.DeepEqual(got.Notes, tc.notes) {
			t.Errorf("%s: notes = %+v, want %+v", name, got.Notes, tc.notes)
		}
	}
}

func TestAJUnitFileBesideARicherReportChangesNothing(t *testing.T) {
	t.Parallel()
	vtc := func(id int, files ...string) *Artifact {
		held := map[string]string{}
		for _, name := range files {
			held[name] = golden(t, fmt.Sprintf("vtc/record-%d/%s", id, name))
		}
		return collect(t, int64(id+1), fmt.Sprintf("cypress-%d", id), archive(t, held))
	}
	blob := func(files map[string]string) *Artifact {
		files[BlobEntry] = unsharded(t)
		return collect(t, 1, "blob-report", archive(t, files))
	}
	junit := func(name, in string) *Artifact {
		return collect(t, 9, name, archive(t, map[string]string{"junit.xml": in}))
	}
	snippet := func() *Artifact {
		return collect(t, 1, "cypress-1", archive(t, map[string]string{"results/1.json": `{"schema":"mitoshi.cypress/1","spec":"e2e/a.cy.js",
"started_at":"2026-12-21T12:00:00Z","ended_at":"2026-12-21T12:00:09Z","tests":[{"title":["cart › basket ","adds"],"state":"passed"}]}`}))
	}
	spaced := `<testsuites><testsuite name="Root Suite" file="e2e/a.cy.js"/><testsuite name="cart"><testcase name="cart › basket  adds" classname="adds"/></testsuite></testsuites>`
	covered := besideBlob("cart › adds", "[chromium] cart › removes!boom", "[chromium] cart › is known broken", "later")
	for name, c := range map[string]struct{ with, without []*Artifact }{
		"the document of a shard and its own": {
			[]*Artifact{vtc(0, "results.json", "junit.xml"), vtc(1, "results.json", "junit.xml")}, []*Artifact{vtc(0, "results.json"), vtc(1, "results.json")},
		},
		"the documents of the shards and the merged one": {
			[]*Artifact{vtc(0, "results.json"), vtc(1, "results.json"), junit("cypress-junit", golden(t, "vtc/junit.xml"))}, []*Artifact{vtc(0, "results.json"), vtc(1, "results.json")},
		},
		"a blob report and the one of the same run": {[]*Artifact{blob(map[string]string{}), junit("junit", covered)}, []*Artifact{blob(map[string]string{})}},
		"a full title in one text":                  {[]*Artifact{snippet(), junit("junit", spaced)}, []*Artifact{snippet()}},
	} {
		with, notes := run(t, c.with...)
		without, _ := run(t, c.without...)
		if with.Run.Limited || with.Run.DurationMS == nil || hasNote(notes, model.SkipJUnitOnly, 0) || hasNote(notes, model.SkipDuplicateTest, 0) {
			t.Errorf("%s: run = %+v, notes = %+v", name, with.Run, notes)
		}
		if !reflect.DeepEqual(with, without) {
			t.Errorf("%s: the run differs\nwith    %+v\nwithout %+v", name, with.Run, without.Run)
		}
	}
}

func TestATestOnlyAJUnitFileHasIsKeptAndCounted(t *testing.T) {
	t.Parallel()
	blob := collect(t, 1, "blob-report", archive(t, map[string]string{BlobEntry: unsharded(t)}))
	rich, _ := run(t, blob)
	for name, c := range map[string]struct {
		extra, status string
		outcome       model.E2EOutcome
	}{
		"it passed": {"from another job", "passed", model.E2EPassed},
		"it failed": {"from another job!boom", "failed", model.E2EFailed},
	} {
		junit := collect(t, 2, "junit", archive(t, map[string]string{"junit.xml": besideBlob("cart › adds", c.extra)}))
		got, notes := run(t, blob, junit)
		extra := find(t, got, "chromium", "from another job").Test
		if extra.Outcome != c.outcome || extra.Retries != nil || got.Run.Totals.Tests != rich.Run.Totals.Tests+1 {
			t.Errorf("%s: test = %+v, totals = %+v", name, extra, got.Run.Totals)
		}
		if got.Run.Limited || *got.Run.Totals.Flaky != *rich.Run.Totals.Flaky || *got.Run.DurationMS != *rich.Run.DurationMS || !slices.Equal(got.Run.Unavailable, rich.Run.Unavailable) {
			t.Errorf("%s: run = %+v", name, got.Run)
		}
		if got.Run.Status != c.status {
			t.Errorf("%s: status = %q", name, got.Run.Status)
		}
		if !slices.ContainsFunc(notes, func(n model.CoverageNote) bool { return n.Reason == model.SkipJUnitOnly && n.Count == 1 }) {
			t.Errorf("%s: notes = %+v", name, notes)
		}
	}
}

func TestTheJUnitFileOfASpecRunnerAloneIsLimited(t *testing.T) {
	t.Parallel()
	got, notes := run(t, collect(t, 1, "junit", archive(t, map[string]string{"junit.xml": golden(t, "vtc/junit.xml")})))
	if totals := got.Run.Totals; totals.Tests != 5 || totals.Failed != 3 || totals.Flaky != nil || totals.NotRun != nil || !got.Run.Limited || len(notes) != 0 {
		t.Errorf("run = %+v, notes = %+v", got.Run, notes)
	}
	want := TestID(model.E2ECypress, "", "broken/hook.cy.js", []string{"a broken hook", "never starts"})
	if hook := find(t, got, "", "never starts"); hook.Test.ID != want {
		t.Errorf("test = %+v", hook.Test)
	}
}
