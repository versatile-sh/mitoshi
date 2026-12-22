package progress

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type suiteFile struct {
	t    *testing.T
	path string
	now  *fakeClock
	tl   *Tailer
}

func newSuiteFile(t *testing.T, o Options) *suiteFile {
	t.Helper()
	s := &suiteFile{t: t, path: filepath.Join(t.TempDir(), "progress.ndjson"), now: newClock()}
	o.Path, o.Now = s.path, s.now.now
	s.tl = NewTailer(o)
	return s
}

func (s *suiteFile) stamp() string { return s.now.now().Format(time.RFC3339Nano) }

func (s *suiteFile) raw(text string) {
	s.t.Helper()
	f, err := os.OpenFile(s.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		s.t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		s.t.Fatal(err)
	}
}

func (s *suiteFile) startLine(runner string, specs int, extra string) string {
	return fmt.Sprintf(`{"schema":"mitoshi.spec.progress/1","type":"start","at":%q,"runner":%q,"specs":%d%s}`+"\n", s.stamp(), runner, specs, extra)
}

func (s *suiteFile) start(specs int) { s.t.Helper(); s.raw(s.startLine("cypress", specs, "")) }

func (s *suiteFile) line(spec, status, extra string) {
	s.t.Helper()
	s.raw(fmt.Sprintf(`{"type":"spec","at":%q,"spec":%q,"status":%q%s}`+"\n", s.stamp(), spec, status, extra))
}

func (s *suiteFile) running(spec string) { s.t.Helper(); s.line(spec, "running", "") }

func (s *suiteFile) done(spec, status string, tests ...string) {
	s.t.Helper()
	s.line(spec, status, `,"duration_ms":1500,"tests":[`+strings.Join(tests, ",")+`]`)
}

func (s *suiteFile) end(status string) {
	s.t.Helper()
	s.raw(fmt.Sprintf(`{"type":"end","at":%q,"status":%q}`+"\n", s.stamp(), status))
}

func (s *suiteFile) poll() *model.TestBatch {
	s.t.Helper()
	s.tl.Poll()
	return s.tl.Tests()
}

func oneTest(title, status string) string {
	return fmt.Sprintf(`{"title":["Suite",%q],"status":%q,"duration_ms":40,"retries":1}`, title, status)
}

func wantCounts(t *testing.T, b *model.TestBatch, done, total, failed int) {
	t.Helper()
	if b == nil {
		t.Fatal("no batch")
	}
	if b.Done != done || b.Total != total || b.Failed != failed {
		t.Fatalf("done %d total %d failed %d, want %d %d %d", b.Done, b.Total, b.Failed, done, total, failed)
	}
}

func titlesIn(list []model.SuiteTest) string {
	var out []string
	for _, x := range list {
		out = append(out, x.Spec+":"+strings.Join(x.Title, ">")+":"+string(x.Outcome))
	}
	return strings.Join(out, " ")
}

func TestSpecsFollowASuiteAsItRuns(t *testing.T) {
	t.Parallel()
	for name, format := range map[string]string{"detected": FormatAuto, "named": FormatSpecs} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSuiteFile(t, Options{Format: format})
			if s.poll() != nil || s.tl.Suite() != nil {
				t.Fatal("state before the file exists")
			}
			s.raw(s.startLine("cypress", 3, `,"shard":2,"shards":4`))
			s.running("./cypress\\e2e\\login.cy.ts")
			s.now.add(5)
			b := s.poll()
			wantCounts(t, b, 0, 3, 0)
			if b.Runner != "cypress" || b.Suite.Shard != 2 || b.Suite.Shards != 4 || b.Suite.Together || b.Suite.Ended {
				t.Fatalf("%+v %+v", b, b.Suite)
			}
			if len(b.Running) != 1 || b.Running[0].Name != "cypress/e2e/login.cy.ts" || b.Running[0].ElapsedS != 5 {
				t.Fatalf("running %+v", b.Running)
			}
			s.done("cypress/e2e/login.cy.ts", "failed", oneTest("rejects", "failed"), oneTest("enters", "passed"), oneTest("slow", "flaky"), oneTest("later", "skipped"), oneTest("never", "not_run"))
			s.running("cypress/e2e/cart.cy.ts")
			b = s.poll()
			wantCounts(t, b, 1, 3, 1)
			got := b.Suite.Tests
			if got.Tests != 5 || got.Passed != 1 || got.Failed != 1 || *got.Flaky != 1 || got.Skipped != 1 || *got.NotRun != 1 || b.Suite.Specs != 1 {
				t.Fatalf("tests %+v specs %d", got, b.Suite.Specs)
			}
			if titles := titlesIn(b.Suite.Trouble); titles != "cypress/e2e/login.cy.ts:Suite>rejects:failed cypress/e2e/login.cy.ts:Suite>slow:flaky" {
				t.Fatalf("trouble %s", titles)
			}
			first := b.Suite.Trouble[0]
			if *first.DurationMS != 40 || *first.Retries != 1 || !first.At.Equal(s.now.now()) {
				t.Fatalf("%+v", first)
			}
			if len(b.Finished) != 6 || b.Finished[0].Name != "Suite › rejects" || b.Finished[0].Pkg != "cypress/e2e/login.cy.ts" {
				t.Fatalf("finished %+v", b.Finished)
			}
			if spec := b.Finished[5]; spec.Name != "" || spec.Outcome != model.OutcomeFail || spec.DurationS != 1.5 {
				t.Fatalf("spec row %+v", spec)
			}
			s.done("cypress/e2e/cart.cy.ts", "passed", oneTest("adds", "passed"))
			s.line("cypress/e2e/pay.cy.ts", "not_run", "")
			s.end("failed")
			b = s.poll()
			wantCounts(t, b, 3, 3, 1)
			if !b.Suite.Ended || b.Suite.Status != "failed" || b.Suite.NotRun != 1 || len(b.Running) != 0 || b.Suite.Specs != 2 || b.Suite.SpecsOnly != 0 {
				t.Fatalf("%+v", b.Suite)
			}
		})
	}
}

func TestSpecsNewestTroubleComesFirstAndIsCapped(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	s.start(3)
	s.done("a.cy.ts", "failed", oneTest("one", "failed"))
	var many []string
	for i := range 130 {
		many = append(many, oneTest(fmt.Sprintf("t%d", i), "failed"))
	}
	s.done("b.cy.ts", "failed", many...)
	s.done("c.cy.ts", "failed", oneTest("newest", "failed"))
	b := s.poll()
	if n := len(b.Suite.Trouble); n != model.MaxSuiteTrouble || b.Suite.TroubleMore != 32 {
		t.Fatalf("%d rows, %d more", n, b.Suite.TroubleMore)
	}
	if b.Suite.Trouble[0].Title[1] != "newest" || b.Suite.Trouble[1].Title[1] != "t0" {
		t.Fatalf("%s", titlesIn(b.Suite.Trouble[:2]))
	}
	if b.Suite.Tests.Failed != 132 {
		t.Fatalf("failed %d", b.Suite.Tests.Failed)
	}
}

func TestSpecsThatLeaveNoTest(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	s.start(3)
	s.line("crash.cy.ts", "failed", `,"duration_ms":900`)
	s.line("quiet.cy.ts", "passed", "")
	s.done("hook.cy.ts", "failed", oneTest("fine", "passed"))
	b := s.poll()
	wantCounts(t, b, 3, 3, 2)
	if got := titlesIn(b.Suite.Trouble); got != "hook.cy.ts::failed crash.cy.ts::failed" {
		t.Fatalf("trouble %s", got)
	}
	if b.Suite.Specs != 1 || b.Suite.SpecsOnly != 2 || b.Suite.Tests.Tests != 1 || b.Suite.Tests.Failed != 0 {
		t.Fatalf("%+v", b.Suite)
	}
}

func TestSpecsWithoutAStartOfEachGiveTheirResultsTogether(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	s.start(2)
	b := s.poll()
	wantCounts(t, b, 0, 2, 0)
	if !b.Suite.Together || len(b.Running) != 0 {
		t.Fatalf("%+v", b.Suite)
	}
	s.now.add(11)
	if b = s.poll(); b == nil || !b.Suite.Together {
		t.Fatal("a quiet suite must keep telling that it is there")
	}
	s.done("a.cy.ts", "passed", oneTest("a", "passed"))
	s.done("b.cy.ts", "failed", oneTest("b", "failed"))
	wantCounts(t, s.poll(), 2, 2, 1)
	s.end("failed")
	if b = s.poll(); b.Suite.Together || !b.Suite.Ended {
		t.Fatalf("%+v", b.Suite)
	}
}

func TestSpecsCarriedOverFromAnEarlierAttempt(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	s.start(3)
	for _, spec := range []string{"a.cy.ts", "b.cy.ts"} {
		s.line(spec, "passed", `,"duration_ms":60000,"from_attempt":1,"tests":[`+oneTest("x", "passed")+`,`+oneTest("y", "flaky")+`]`)
	}
	s.running("c.cy.ts")
	p := s.tl.Poll()
	if p.Done != 2 || p.Total != 3 || p.Carried != 2 || p.Current != "c.cy.ts" || len(p.Tasks) != 0 {
		t.Fatalf("%+v", p)
	}
	b := s.tl.Tests()
	if b.Suite.Carried != 2 || b.Suite.Tests.Passed != 2 || *b.Suite.Tests.Flaky != 2 || b.Suite.Trouble[0].FromAttempt != 1 {
		t.Fatalf("%+v", b.Suite)
	}
	if len(b.Finished) != 2 || b.Finished[0].Name != "" || b.Finished[0].DurationS != 0 || b.Finished[0].FromAttempt != 1 {
		t.Fatalf("the time and the tests of an earlier attempt are not of this job: %+v", b.Finished)
	}
}

func TestSpecsSuiteAfterSuite(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	s.start(2)
	s.done("a.cy.ts", "passed", oneTest("a", "passed"))
	s.done("b.cy.ts", "failed", oneTest("b", "failed"))
	s.end("failed")
	wantCounts(t, s.poll(), 2, 2, 1)

	s.start(3)
	wantCounts(t, s.poll(), 2, 2, 1)
	s.running("other.cy.ts")
	b := s.poll()
	wantCounts(t, b, 2, 5, 1)
	if b.Suite.Ended || b.Suite.Status != "" {
		t.Fatalf("the second suite runs: %+v", b.Suite)
	}
	s.done("other.cy.ts", "passed", oneTest("o", "passed"))
	b = s.poll()
	wantCounts(t, b, 3, 5, 1)
	if b.Suite.Tests.Tests != 3 {
		t.Fatalf("tests of both suites: %+v", b.Suite.Tests)
	}
}

func TestSpecsRunAgainInOneJob(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	s.start(2)
	s.done("a.cy.ts", "failed", oneTest("a", "failed"))
	s.done("b.cy.ts", "passed", oneTest("b", "passed"))
	s.end("failed")
	s.start(1)
	s.running("a.cy.ts")
	b := s.poll()
	wantCounts(t, b, 0, 1, 0)
	if b.Suite.Tests.Failed != 1 || b.Suite.Tests.Tests != 2 {
		t.Fatalf("an older result stands until the new one: %+v", b.Suite.Tests)
	}
	s.done("a.cy.ts", "passed", oneTest("a", "flaky"))
	s.end("passed")
	b = s.poll()
	wantCounts(t, b, 1, 1, 0)
	if b.Suite.Tests.Tests != 2 || b.Suite.Tests.Failed != 0 || *b.Suite.Tests.Flaky != 1 || titlesIn(b.Suite.Trouble) != "a.cy.ts:Suite>a:flaky" {
		t.Fatalf("a test counts once, by its latest result: %+v %s", b.Suite.Tests, titlesIn(b.Suite.Trouble))
	}
}

func TestSpecsSuiteThatDiedAndStartedAgain(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	s.start(4)
	s.start(4)
	s.running("a.cy.ts")
	wantCounts(t, s.poll(), 0, 4, 0)
	s.start(4)
	s.running("a.cy.ts")
	b := s.poll()
	wantCounts(t, b, 0, 4, 0)
	if len(b.Running) != 1 {
		t.Fatalf("%+v", b.Running)
	}
}

func TestSpecsLineCutInTheMiddle(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	line := s.startLine("playwright", 2, "")
	s.raw(line[:40])
	if s.poll() != nil {
		t.Fatal("half a line is no suite yet")
	}
	s.raw(line[40:])
	s.raw(`{"type":"spec","at":"` + s.stamp() + `","spec":"a.spec.ts","status":"pas`)
	b := s.poll()
	wantCounts(t, b, 0, 2, 0)
	if b.Runner != "playwright" {
		t.Fatalf("runner %q", b.Runner)
	}
	s.raw(`sed"}` + "\n")
	wantCounts(t, s.poll(), 1, 2, 0)
	s.raw(`{"type":"spec","spec":"b.spec.ts","sta`)
	s.start(2)
	s.running("a.spec.ts")
	wantCounts(t, s.poll(), 0, 2, 0)
}

func TestSpecsFileStartedAgain(t *testing.T) {
	t.Parallel()
	for name, clear := range map[string]func(*suiteFile){
		"shorter": func(s *suiteFile) { write(s.t, s.path, "") },
		"new file": func(s *suiteFile) {
			if err := os.Remove(s.path); err != nil {
				s.t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSuiteFile(t, Options{})
			s.start(2)
			s.done("a.cy.ts", "failed", oneTest("a", "failed"))
			first := s.poll()
			wantCounts(t, first, 1, 2, 1)
			s.now.add(30)
			clear(s)
			s.start(2)
			s.done("a.cy.ts", "passed", oneTest("a", "passed"))
			s.done("b.cy.ts", "passed", oneTest("b", "passed"), oneTest("c", "passed"), oneTest("d", "passed"))
			b := s.poll()
			wantCounts(t, b, 2, 2, 0)
			if b.Suite.Tests.Tests != 4 || b.Suite.Tests.Failed != 0 {
				t.Fatalf("%+v", b.Suite.Tests)
			}
			if b.Seq <= first.Seq || b.Finished[0].Seq <= first.Finished[len(first.Finished)-1].Seq {
				t.Fatalf("the numbering went back: %+v", b)
			}
		})
	}
}

func TestSpecsOfAnEarlierJobAreLeftOut(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{Since: base.Add(time.Hour)})
	s.start(2)
	s.done("a.cy.ts", "failed", oneTest("a", "failed"))
	s.running("b.cy.ts")
	s.end("failed")
	s.now.add(3600)
	if s.poll() != nil || s.tl.Poll() != nil || s.tl.Suite() != nil {
		t.Fatal("the suite of an earlier job shows up")
	}
	s.now.add(20)
	s.start(1)
	s.running("a.cy.ts")
	b := s.poll()
	wantCounts(t, b, 0, 1, 0)
	if b.Suite.Tests.Tests != 0 || len(b.Suite.Trouble) != 0 || len(b.Finished) != 0 || b.Dropped != 0 {
		t.Fatalf("results of an earlier job: %+v %+v", b.Suite, b.Finished)
	}
}

func TestSpecsOfASuiteOlderThanTheSamplerCountOnceItGoesOn(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{Since: base.Add(time.Minute)})
	s.start(3)
	s.done("a.cy.ts", "passed", oneTest("a", "passed"))
	s.now.add(120)
	if s.poll() != nil {
		t.Fatal("nothing yet tells that the suite goes on")
	}
	s.running("b.cy.ts")
	b := s.poll()
	wantCounts(t, b, 1, 3, 0)
	if len(b.Finished) != 2 || len(b.Running) != 1 || b.Suite.Tests.Passed != 1 {
		t.Fatalf("%+v", b)
	}
}

func TestSpecsHostileText(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	s.raw(`{"schema":"vtc.spec.progress/1","type":"start","at":"9999-01-01T00:00:00Z","runner":"<b>x</b>","shard":7,"shards":2,"specs":1e300}` + "\n")
	s.raw(`{"type":"spec","at":7,"spec":"a\u0000\u001b[31m\u202Eb.cy.ts","status":"failed","duration_ms":-4,"tests":[` +
		`{"title":["` + strings.Repeat("é", 4000) + `","\u0007"],"status":"failed","duration_ms":1e99,"retries":-3},` +
		`{"title":"no list","status":"failed"},{"title":["x"],"status":"exploded"},7,null]}` + "\n")
	s.raw("not json\n" + `{"type":"spec","spec":"","status":"passed"}` + "\n" + `{"type":"spec","spec":"z.cy.ts","status":"melted"}` + "\n" + `{"type":"gossip","spec":"y"}` + "\n[]\n\n")
	b := s.poll()
	wantCounts(t, b, 1, model.MaxSuiteCount, 1)
	if b.Runner != model.SuiteSpec || b.Suite.Shard != 7 || b.Suite.Shards != 0 {
		t.Fatalf("%s %+v", b.Runner, b.Suite)
	}
	if len(b.Suite.Trouble) != 2 || b.Suite.Tests.Tests != 2 {
		t.Fatalf("%+v", b.Suite)
	}
	x := b.Suite.Trouble[0]
	if x.Spec != "ab.cy.ts" || len(x.Title) != 1 || len(x.Title[0]) != 512 || x.DurationMS != nil || *x.Retries != 0 || !x.At.Equal(s.now.now()) {
		t.Fatalf("%q %d %+v", x.Spec, len(x.Title[0]), x)
	}
	if got := b.Suite.Trouble[1].Title; len(got) != 1 || got[0] != untitled {
		t.Fatalf("%q", got)
	}
	for _, r := range b.Finished {
		if len(r.Name) > model.MaxTestNameLen || r.DurationS != 0 {
			t.Fatalf("%+v", r)
		}
	}
}

func TestSpecsLineOverTheLimitIsLeftOut(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	s.start(3)
	s.done("huge.cy.ts", "failed", oneTest(strings.Repeat("x", maxLine), "failed"))
	s.done("a.cy.ts", "passed", oneTest("a", "passed"))
	wantCounts(t, s.poll(), 1, 3, 0)
	s.raw(`{"type":"spec","spec":"` + strings.Repeat("y", maxLine+10))
	s.poll()
	if len(s.tl.partial) != 0 {
		t.Fatalf("%d bytes kept of a line that is left out", len(s.tl.partial))
	}
	s.raw(strings.Repeat("y", 100) + `"}` + "\n")
	s.done("b.cy.ts", "passed", oneTest("b", "passed"))
	wantCounts(t, s.poll(), 2, 3, 0)
}

func TestSpecsTwoTestsWithOneName(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	s.start(1)
	in := func(project string) string {
		return fmt.Sprintf(`{"title":["same"],"project":%q,"status":"failed"}`, project)
	}
	s.done("a.spec.ts", "failed", in("firefox"), in("chromium"), in("firefox"))
	b := s.poll()
	var names []string
	for _, r := range b.Finished[:3] {
		names = append(names, r.Name)
	}
	if got := strings.Join(names, "|"); got != "[firefox] same|[chromium] same|[firefox] same #2" {
		t.Fatalf("%s", got)
	}
}

func TestSpecsUnknownNumberOfSpecs(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{Format: FormatSpecs})
	s.raw(`{"type":"start","runner":"cypress"}` + "\n")
	s.done("a.cy.ts", "passed")
	b := s.poll()
	wantCounts(t, b, 1, 0, 0)
	if b.Suite.Specs != 1 || b.Suite.SpecsOnly != 0 {
		t.Fatalf("an empty list of tests is a known one: %+v", b.Suite)
	}
}

func TestSpecsBatchHasEveryStateAndOnlyNewResults(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	s.start(2)
	s.done("a.cy.ts", "failed", oneTest("a", "failed"))
	first := s.poll()
	if s.poll() != nil {
		t.Fatal("a batch although nothing changed")
	}
	s.now.add(10)
	beat := s.poll()
	if beat == nil || len(beat.Finished) != 0 || len(beat.Suite.Trouble) != 1 || beat.Seq != first.Seq+1 {
		t.Fatalf("%+v", beat)
	}
	s.end("failed")
	if b := s.poll(); b == nil || !b.Suite.Ended {
		t.Fatal("the end alone is a change")
	}
}

func TestSpecsSuiteForARelayWithoutBatches(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	s.start(2)
	s.running("a.cy.ts")
	s.now.add(3)
	s.tl.Poll()
	got := s.tl.Suite()
	if got == nil || len(got.Running) != 1 || got.Running[0].Name != "a.cy.ts" || got.Running[0].ElapsedS != 3 || len(got.Finished) != 0 {
		t.Fatalf("%+v", got)
	}
	s.done("a.cy.ts", "failed", oneTest("a", "failed"))
	s.line("b.cy.ts", "passed", `,"duration_ms":7000,"from_attempt":2`)
	s.tl.Poll()
	got = s.tl.Suite()
	if len(got.Running) != 0 || len(got.Finished) != 2 {
		t.Fatalf("%+v", got)
	}
	a, b := got.Finished[0], got.Finished[1]
	if a.Pkg != "a.cy.ts" || a.Outcome != model.OutcomeFail || a.DurationS != 1.5 || b.Pkg != "b.cy.ts" || b.FromAttempt != 2 || b.DurationS != 0 || b.Seq <= a.Seq {
		t.Fatalf("%+v", got.Finished)
	}
	if out, _ := json.Marshal(s.tl.Tests().Suite); strings.Contains(string(out), "running") || strings.Contains(string(out), "finished") {
		t.Fatalf("a batch has these specs already: %s", out)
	}
}

func TestSpecsSuiteForARelayWithoutBatchesIsBounded(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	s.start(model.MaxSuiteEnded + 9)
	for i := range model.MaxSuiteEnded + 9 {
		s.line(fmt.Sprintf("s%d.cy.ts", i), "passed", "")
	}
	s.tl.Poll()
	if got := s.tl.Suite().Finished; len(got) != model.MaxSuiteEnded || got[0].Pkg != "s9.cy.ts" {
		t.Fatalf("%d, first %+v", len(got), got[0])
	}
}

func TestSpecsMemoryStaysBounded(t *testing.T) {
	t.Parallel()
	s := newSuiteFile(t, Options{})
	s.start(maxSpecs + 50)
	var b strings.Builder
	for i := range maxSpecs + 50 {
		fmt.Fprintf(&b, `{"type":"spec","spec":"s%d.cy.ts","status":"passed"}`+"\n", i)
	}
	s.raw(b.String())
	got := s.poll()
	if got.Done != maxSpecs || len(got.Finished) != model.MaxBatchResults || got.Dropped == 0 {
		t.Fatalf("done %d finished %d dropped %d", got.Done, len(got.Finished), got.Dropped)
	}
}

func TestTailerNoticesAFileReplacedByALongerOne(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "out")
	write(t, path, `{"Time":"2026-01-01T00:00:00Z","Action":"fail","Package":"a","Test":"TestOld"}`+"\n")
	tl := NewTailer(Options{Path: path})
	if p := tl.Poll(); p == nil || p.Failed != 1 {
		t.Fatalf("%+v", p)
	}
	write(t, path, strings.ReplaceAll(goStream, `"fail"`, `"pass"`))
	if p := tl.Poll(); p == nil || p.Failed != 0 || p.Done != 2 {
		t.Fatalf("%+v", p)
	}
}
