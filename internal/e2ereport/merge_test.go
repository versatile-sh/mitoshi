package e2ereport

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const playwrightJSON = `{
 "config":{"rootDir":"/home/runner/work/app/e2e","version":"1.66.1","shard":null,"reporter":[["json",null]]},
 "suites":[{"title":"a.spec.ts","file":"a.spec.ts","specs":[],"suites":[{"title":"cart","file":"a.spec.ts","specs":[
  {"title":"adds","tags":["smoke"],"line":7,"tests":[
   {"expectedStatus":"passed","projectName":"chromium","status":"flaky","results":[
    {"workerIndex":0,"parallelIndex":0,"status":"failed","duration":1200,"retry":0,"startTime":"2026-12-20T10:00:00.000Z",
     "error":{"message":"Error: boom 12345","stack":"Error: boom\n at x"},
     "errors":[{"message":"Error: boom 12345","location":{"file":"/home/runner/work/app/e2e/a.spec.ts","line":9}}],
     "steps":[{"title":"open","duration":10,"steps":[{"title":"inner","duration":5,"error":{"message":"bad"}}]}],
     "attachments":[
      {"name":"screenshot","contentType":"image/png","path":"/home/runner/work/app/test-results/a-cart-adds-chromium/test-failed-1.png"},
      {"name":"home-expected.png","contentType":"image/png","path":"/home/runner/work/app/test-results/a-cart-adds-chromium/home-expected.png"},
      {"name":"trace","contentType":"application/zip","path":"/home/runner/work/app/test-results/gone/trace.zip"}]},
    {"workerIndex":1,"parallelIndex":0,"status":"passed","duration":900,"retry":1,"startTime":"2026-12-20T10:00:05.000Z","errors":[],"attachments":[]}]},
   {"expectedStatus":"passed","projectName":"firefox","status":"expected","results":[
    {"workerIndex":2,"parallelIndex":1,"status":"passed","duration":800,"retry":0,"startTime":"2026-12-20T10:00:00.000Z","errors":[],"attachments":[]}]}]},
  {"title":"never","line":20,"tests":[{"expectedStatus":"passed","projectName":"firefox","status":"skipped","results":[]}]}
 ]}]}],
 "errors":[],"stats":{"startTime":"2026-12-20T09:59:59.000Z","duration":9000,"expected":1,"unexpected":0,"flaky":1,"skipped":1}}`

const playwrightJUnit = `<testsuites id="" name="" tests="2">
<testsuite name="a.spec.ts" hostname="chromium" tests="1"><testcase name="[chromium] cart › adds" classname="a.spec.ts" time="2.1"></testcase></testsuite>
<testsuite name="b.spec.ts" hostname="chromium" tests="1"><testcase name="only here" classname="b.spec.ts" time="1"><failure message="b.spec.ts:3:1 only here" type="FAILURE">boom
    at b.spec.ts:3:1</failure><system-out>[[ATTACHMENT|../test-results/b/test-failed-1.png]]</system-out></testcase></testsuite>
</testsuites>`

const cypressResult = `{"schema":"mitoshi.cypress/1","cypress":"16.3.0","browser":"electron","spec":"cypress/e2e/login.cy.js",
"started_at":"2026-12-20T10:00:00.000Z","ended_at":"2026-12-20T10:00:20.000Z",
"tests":[
 {"title":["login","shows an error: bad / password"],"state":"failed","duration_ms":4000,"error":"AssertionError: Timed out retrying after 4000ms","attempts":[{"state":"failed"},{"state":"failed"}]},
 {"title":["login","todo"],"state":"pending","error":null,"attempts":[]}],
"screenshots":[
 {"path":"cypress/screenshots/login.cy.js/login -- shows an error bad  password (failed).png"},
 {"path":"cypress/screenshots/login.cy.js/login -- shows an error bad  password (failed) (attempt 2).png"},
 {"path":"cypress/screenshots/login.cy.js/custom.png"}],
"video":"cypress/videos/login.cy.js.mp4"}`

func archive(t testing.TB, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(files[n])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func collect(t testing.TB, id int64, name string, raw []byte) *Artifact {
	t.Helper()
	f := zipfetch.NewRemote(context.Background(), int64(len(raw)), func(_ context.Context, a, b int64) ([]byte, error) { return raw[a : b+1], nil })
	a := &Artifact{ID: id, Name: name, Size: int64(len(raw))}
	if err := Collect(f, a); err != nil {
		t.Fatal(err)
	}
	return a
}

func run(t testing.TB, arts ...*Artifact) (model.E2ERunRecord, []model.CoverageNote) {
	t.Helper()
	runs, notes := Build("run", arts)
	if len(runs) != 1 {
		t.Fatalf("%d runs, notes %v", len(runs), notes)
	}
	return runs[0], notes
}

func find(t testing.TB, r model.E2ERunRecord, project, title string) model.E2ETestRecord {
	t.Helper()
	for _, x := range r.Tests {
		if x.Test.Project == project && x.Test.TitlePath[len(x.Test.TitlePath)-1] == title {
			return x
		}
	}
	t.Fatalf("no test %q in %q", title, project)
	return model.E2ETestRecord{}
}

func hasNote(notes []model.CoverageNote, reason string, shard int) bool {
	return slices.ContainsFunc(notes, func(n model.CoverageNote) bool { return n.Reason == reason && n.Shard == shard })
}

func TestPlaywrightJSONKeepsProjectsApartAndFindsItsMedia(t *testing.T) {
	t.Parallel()
	report := collect(t, 1, "report", archive(t, map[string]string{"results.json": playwrightJSON}))
	media := collect(t, 2, "test-results", archive(t, map[string]string{
		"a-cart-adds-chromium/test-failed-1.png": "png", "a-cart-adds-chromium/home-expected.png": "png",
	}))
	r, _ := run(t, report, media)
	if r.Run.Totals.Tests != 3 || *r.Run.Totals.Flaky != 1 || *r.Run.Totals.NotRun != 1 || r.Run.Totals.Passed != 1 || len(r.Run.Projects) != 2 {
		t.Errorf("totals = %+v", r.Run.Totals)
	}
	if r.Run.Shards != nil || r.Run.Status != "" || !slices.Contains(r.Run.Unavailable, model.E2ELacksRunStatus) {
		t.Errorf("shards %v status %q unavailable %v", r.Run.Shards, r.Run.Status, r.Run.Unavailable)
	}
	adds := find(t, r, "chromium", "adds")
	if adds.Test.Pictures != 2 || adds.Test.MediaCount != 3 {
		t.Errorf("pictures %d of %d media: a trace is no picture", adds.Test.Pictures, adds.Test.MediaCount)
	}
	a := adds.Attempts[0]
	if a.Errors[0].File != "a.spec.ts" || a.Errors[0].Stack == "" || len(a.Steps) != 2 || a.Steps[0].OffsetMS != nil {
		t.Errorf("attempt = %+v", a)
	}
	if m := a.Media[0]; !m.Available || m.Loc.ArtifactID != 2 || m.Loc.Entry != "a-cart-adds-chromium/test-failed-1.png" || m.ID == "" {
		t.Errorf("screenshot = %+v", m)
	}
	if m := a.Media[1]; m.Group != "home" || m.Role != model.E2ERoleExpected {
		t.Errorf("snapshot = %+v", m)
	}
	if m := a.Media[2]; m.Kind != model.E2EMediaTrace || m.Available || m.Reason != model.E2EMediaMissing {
		t.Errorf("trace = %+v", m)
	}
	if g := r.Run.FailureGroups; len(g) != 1 || g[0].Message != "Error: boom 12345" || g[0].Count != 1 || *g[0].DurationMS != 1200 {
		t.Errorf("groups = %+v", g)
	}
}

func TestMediaHeldByTwoArtifactsIsAmbiguous(t *testing.T) {
	t.Parallel()
	report := collect(t, 1, "report", archive(t, map[string]string{"results.json": playwrightJSON}))
	shot := map[string]string{"a-cart-adds-chromium/test-failed-1.png": "png"}
	r, _ := run(t, report, collect(t, 2, "linux", archive(t, shot)), collect(t, 3, "mac", archive(t, shot)))
	if m := find(t, r, "chromium", "adds").Attempts[0].Media[0]; m.Available || m.Reason != model.E2EMediaAmbiguous || m.Loc.Entry != "" {
		t.Errorf("media = %+v", m)
	}
}

func TestATestFoundInTwoFormatsCountsOnceFromTheRichest(t *testing.T) {
	t.Parallel()
	a := collect(t, 1, "report", archive(t, map[string]string{"results.json": playwrightJSON, "junit.xml": playwrightJUnit}))
	r, notes := run(t, a)
	if r.Run.Totals.Tests != 4 || r.Run.Source != model.E2ESourcePlaywrightJSON || hasNote(notes, model.SkipDuplicateTest, 0) {
		t.Errorf("tests %d source %s notes %v", r.Run.Totals.Tests, r.Run.Source, notes)
	}
	if *r.Run.Totals.Flaky != 1 || r.Run.Limited || !hasNote(notes, model.SkipJUnitOnly, 0) || find(t, r, "chromium", "only here").Test.Retries != nil {
		t.Errorf("one test that only the JUnit file has: run = %+v, notes = %+v", r.Run, notes)
	}
	if got := find(t, r, "chromium", "adds"); got.Test.Outcome != model.E2EFlaky || got.Test.Duplicate {
		t.Errorf("test = %+v", got.Test)
	}
}

func TestJUnitNeverClaimsRetriesItDoesNotHave(t *testing.T) {
	t.Parallel()
	r, _ := run(t, collect(t, 1, "junit", archive(t, map[string]string{"junit.xml": playwrightJUnit})))
	if r.Run.Totals.Flaky != nil || r.Run.Totals.NotRun != nil || !r.Run.Limited || r.Tests[0].Test.Retries != nil {
		t.Errorf("run = %+v", r.Run)
	}
	if got := find(t, r, "chromium", "only here"); got.Test.Outcome != model.E2EFailed || got.Attempts[0].Errors[0].Stack == "" || len(got.Attempts[0].Media) != 1 {
		t.Errorf("test = %+v", got)
	}
	if want := TestID(model.E2EPlaywright, "chromium", "a.spec.ts", []string{"cart", "adds"}); find(t, r, "chromium", "adds").Test.ID != want {
		t.Error("JUnit and JSON must agree on the identity of a test")
	}
	other := `<testsuites><testsuite name="pkg" hostname="runner-7"><testcase name="TestA" classname="pkg"/></testsuite></testsuites>`
	if r, err := decodeJUnit(strings.NewReader(other), newRoom()); err != nil || r.Framework != model.StackJUnit {
		t.Errorf("a unit test report is not a browser report: %+v, %v", r, err)
	}
}

func shardBlob(t testing.TB, n string) string {
	return strings.Replace(sampleBlob(t), `"current":1`, `"current":`+n, 1)
}

func TestShardsMergeAndAMissingOneIsReported(t *testing.T) {
	t.Parallel()
	png := func(id string) string { return "resources/" + id + ".png" }
	inner := archive(t, map[string]string{BlobEntry: shardBlob(t, "1"), png("flaky-r0"): "first"})
	first := collect(t, 1, "blob-report-1", archive(t, map[string]string{"report-1.zip": string(inner)}))
	raw := collect(t, 3, "report-3.zip", archive(t, map[string]string{BlobEntry: shardBlob(t, "3"), png("flaky-r0"): "third"}))
	r, notes := run(t, first, raw)
	if s := r.Run.Shards; s.Total != 3 || !slices.Equal(s.Reported, []int{1, 3}) || !slices.Equal(s.Missing, []int{2}) || !hasNote(notes, model.SkipMissingShard, 2) {
		t.Fatalf("shards = %+v notes %v", s, notes)
	}
	got := find(t, r, "chromium", "adds")
	if !got.Test.Duplicate || !slices.Equal(got.Test.Shards, []int{1, 3}) || len(got.Attempts) != 4 || r.Run.Totals.Tests != 6 {
		t.Errorf("test = %+v", got.Test)
	}
	if m := got.Attempts[0].Media[0]; m.Loc.Entry != "report-1.zip" || m.Loc.Inner != png("flaky-r0") || m.SizeBytes != 5 {
		t.Errorf("nested media = %+v", m)
	}
	if m := got.Attempts[2].Media[0]; m.Loc.Entry != png("flaky-r0") || m.Loc.Inner != "" || m.ID == got.Attempts[0].Media[0].ID {
		t.Errorf("direct media = %+v", m)
	}
}

func TestANoteNamesTheToolItIsAbout(t *testing.T) {
	t.Parallel()
	one := func(tool string) *Report {
		return &Report{Framework: tool, Source: model.E2ESourceJUnit, Shard: 1, Shards: 2}
	}
	left := []model.CoverageNote{{Reason: model.SkipTruncated, Count: 1}}
	_, notes := Build("k", []*Artifact{
		{Name: "both", Notes: left, Reports: []*Report{one(model.E2EPlaywright), one(model.E2ECypress)}},
		{Name: "cypress", Notes: left, Reports: []*Report{one(model.E2ECypress), one(model.E2ECypress)}},
		{Name: "unread", Notes: left},
	})
	got := map[string]string{}
	for _, n := range notes {
		got[n.Reason+" "+n.Artifact+n.Framework] = n.Framework
	}
	want := map[string]string{
		"truncated both": "", "truncated cypresscypress": model.E2ECypress, "truncated unread": "",
		"missing_shard playwright": model.E2EPlaywright, "missing_shard cypress": model.E2ECypress,
	}
	if !maps.Equal(got, want) {
		t.Errorf("notes = %v, want %v", got, want)
	}
}

func TestDisagreeingShardsAreNotFlaky(t *testing.T) {
	t.Parallel()
	pass := strings.ReplaceAll(strings.ReplaceAll(shardBlob(t, "2"), `"status":"failed"`, `"status":"passed"`), `"status":"timedOut"`, `"status":"passed"`)
	r, _ := run(t, collect(t, 1, "blob-1", archive(t, map[string]string{BlobEntry: shardBlob(t, "1")})), collect(t, 2, "blob-2", archive(t, map[string]string{BlobEntry: pass})))
	got := find(t, r, "chromium", "removes").Test
	if got.Outcome != model.E2EFailed || !got.Duplicate || len(got.FlakyReasons) != 0 {
		t.Errorf("test = %+v", got)
	}
}

func TestCypressFilesInAnotherArtifactAndFilesThatAreGone(t *testing.T) {
	t.Parallel()
	report := collect(t, 1, "cypress-results", archive(t, map[string]string{"a.json": cypressResult}))
	media := collect(t, 2, "cypress-media", archive(t, map[string]string{
		"screenshots/login.cy.js/login -- shows an error bad  password (failed) (attempt 2).png": "x", "videos/login.cy.js.mp4": "v",
	}))
	r, _ := run(t, report, media)
	if r.Run.Framework != model.E2ECypress || r.Run.Totals.Tests != 2 || r.Run.Totals.Failed != 1 || r.Run.Totals.Skipped != 1 {
		t.Errorf("totals = %+v", r.Run.Totals)
	}
	if todo := find(t, r, "electron", "todo"); len(todo.Attempts) != 1 || todo.Attempts[0].Status != model.E2EAttemptSkipped || todo.Test.DurationMS != nil {
		t.Errorf("a test without attempts, error and duration = %+v", todo)
	}
	failed := find(t, r, "electron", "shows an error: bad / password")
	if len(failed.Attempts) != 2 || len(failed.Attempts[0].Errors) != 0 || len(failed.Attempts[1].Errors) != 1 || failed.Attempts[0].DurationMS != nil {
		t.Errorf("attempts = %+v", failed.Attempts)
	}
	if m := failed.Attempts[1].Media; len(m) != 1 || !m[0].Available || m[0].Loc.ArtifactID != 2 {
		t.Errorf("screenshot of the second attempt = %+v", m)
	}
	if m := failed.Attempts[0].Media; len(m) != 1 || m[0].Available {
		t.Errorf("screenshot of the first attempt = %+v", m)
	}
	spec := r.SpecMedia[SpecKey("electron", "cypress/e2e/login.cy.js")]
	if len(spec) != 2 || spec[0].Kind != model.E2EMediaVideo || !spec[0].Available || spec[1].Available {
		t.Errorf("spec media = %+v", spec)
	}
	if s := r.Run.Specs[0]; s.StartedAt == nil || s.DurationMS != 20000 {
		t.Errorf("spec = %+v", s)
	}
}

func throughCache(t testing.TB, a *Artifact) *Artifact {
	t.Helper()
	a.Pack()
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Unpack(); err != nil {
		t.Fatal(err)
	}
	var b Artifact
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	if err := b.Unpack(); err != nil {
		t.Fatal(err)
	}
	return &b
}

func TestArtifactSurvivesTheCache(t *testing.T) {
	t.Parallel()
	a := collect(t, 1, "blob-1", archive(t, map[string]string{BlobEntry: sampleBlob(t), "resources/flaky-r0.png": "x"}))
	b := throughCache(t, a)
	one, _ := Build("k", []*Artifact{a})
	two, _ := Build("k", []*Artifact{b})
	if !reflect.DeepEqual(one, two) {
		t.Error("a cached artifact builds another run")
	}
	if one[0].Tests[0].Attempts[0].Media[0].Loc.Entry == "" {
		t.Error("the location of a file was lost")
	}
}

func TestCasesFeedTheTestRanking(t *testing.T) {
	t.Parallel()
	got := Cases(collect(t, 1, "report", archive(t, map[string]string{"results.json": playwrightJSON})), false)
	want := model.TestCase{Suite: "a.spec.ts", Project: "chromium", Name: "cart › adds", Status: model.TestPassed, Flaky: true, DurationS: 2.1}
	if len(got) != 3 || !slices.Contains(got, want) {
		t.Errorf("cases = %+v", got)
	}
}

func FuzzCollect(f *testing.F) {
	f.Add([]byte(playwrightJSON))
	f.Add([]byte(playwrightJUnit))
	f.Add([]byte(cypressResult))
	f.Add([]byte(golden(f, realResult)))
	f.Add(archive(f, map[string]string{BlobEntry: strings.ReplaceAll(sampleBlob(f), strings.Repeat("A", 300000), "AA")}))
	f.Fuzz(func(_ *testing.T, raw []byte) {
		r := zipfetch.NewRemote(context.Background(), int64(len(raw)), func(_ context.Context, a, b int64) ([]byte, error) { return raw[a : b+1], nil })
		a := &Artifact{ID: 1, Name: "x.json"}
		if Collect(r, a) == nil {
			Build("k", []*Artifact{a})
		}
	})
}
