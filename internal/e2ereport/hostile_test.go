package e2ereport

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const eighth = 8

const blobHead = `{"method":"onBlobReportMetadata","params":{"version":2}}` + "\n"

type hostile struct{ name, head, unit, tail string }

func inBlob(method, head, unit, tail string) hostile {
	return hostile{"report.jsonl", blobHead + `{"method":"` + method + `","params":{` + head, unit, tail + `}}` + "\n"}
}

func inPlaywright(head, unit, tail string) hostile {
	return hostile{"a.json", `{"config":{"version":"1"},"stats":{},"suites":[` + head, unit, tail + `]}`}
}

func inVTC(head, unit, tail string) hostile {
	return hostile{"a.json", `{"schema":1,"runner":"cypress","specs":[` + head, unit, tail + `]}`}
}

func inSnippet(head, unit, tail string) hostile {
	return hostile{"a.json", `{"schema":"mitoshi.cypress/1","spec":"a.cy.js",` + head, unit, tail + `}`}
}

func hostileReports() map[string]hostile {
	const (
		pwTest   = `{"file":"a","specs":[{"title":"a","tests":[`
		pwEnd    = `]}]}`
		pwResult = pwTest + `{"results":[{"status":"failed",`
		pwClose  = `}]}` + pwEnd
		entry    = `"project":{"name":"p","suites":[{"title":"a","entries":[`
		began    = `{"method":"onProject","params":{"project":{"suites":[{"title":"a","entries":[{"testId":"t","title":"t"}]}]}}}` + "\n" +
			`{"method":"onTestBegin","params":{"testId":"t","result":{"id":"r"}}}` + "\n"
	)
	step := func(unit string) hostile {
		return hostile{"report.jsonl", blobHead + began, unit + "\n", `{"method":"onTestEnd","params":{"test":{"testId":"t"},"result":{"id":"r"}}}` + "\n"}
	}
	return map[string]hostile{
		"playwright suites":        inPlaywright(``, `{},`, `{}`),
		"playwright nested suites": inPlaywright(`{"suites":[`, `{},`, `{}]}`),
		"playwright deep suites":   inPlaywright(``, `{"suites":[`, ``),
		"playwright specs":         inPlaywright(`{"specs":[`, `{},`, `{}]}`),
		"playwright tests":         inPlaywright(pwTest, `{},`, `{}`+pwEnd),
		"playwright results":       inPlaywright(pwTest+`{"results":[`, `{},`, `{}]}`+pwEnd),
		"playwright errors":        inPlaywright(pwResult+`"errors":[`, `{},`, `{}]`+pwClose),
		"playwright steps":         inPlaywright(pwResult+`"steps":[`, `{},`, `{}]`+pwClose),
		"playwright deep steps":    inPlaywright(pwResult, `"steps":[{`, ``),
		"playwright attachments":   inPlaywright(pwResult+`"attachments":[`, `{},`, `{}]`+pwClose),
		"playwright tags":          inPlaywright(`{"specs":[{"tags":[`, `"",`, `""],"tests":[{}]}]}`),
		"playwright top errors":    {"a.json", `{"config":{},"stats":{},"errors":[`, `{},`, `{}]}`},
		"playwright reporters":     {"a.json", `{"config":{"reporter":[`, `["json",{}],`, `[]]},"stats":{}}`},
		"playwright unknown":       {"a.json", `{"config":{},"stats":{},"other":[`, `[],`, `[]]}`},

		"blob suites":        inBlob("onProject", `"project":{"suites":[`, `{},`, `{}]}`),
		"blob entries":       inBlob("onProject", entry, `{},`, `{}]}]}`),
		"blob deep entries":  inBlob("onProject", entry, `{"entries":[`, ``),
		"blob tags":          inBlob("onProject", entry+`{"testId":"t","tags":[`, `"",`, `""]}]}]}`),
		"blob projects":      {"report.jsonl", blobHead, `{"method":"onProject","params":{}}` + "\n", ""},
		"blob errors":        inBlob("onTestEnd", `"result":{"errors":[`, `{},`, `{}]}`),
		"blob attachments":   inBlob("onTestEnd", `"result":{"attachments":[`, `{},`, `{}]}`),
		"blob attached":      inBlob("onAttach", `"attachments":[`, `{},`, `{}]`),
		"blob steps":         step(`{"method":"onStepBegin","params":{"testId":"t","resultId":"r","step":{"id":"s"}}}`),
		"blob attempts":      step(`{"method":"onTestBegin","params":{"testId":"t","result":{}}}`),
		"blob global errors": step(`{"method":"onError"}`),

		"vtc specs":        inVTC(``, `{},`, `{}`),
		"vtc named specs":  inVTC(``, `{"path":"a"},`, `{}`),
		"vtc broken specs": inVTC(``, `{"path":"a","error":"b"},`, `{}`),
		"vtc tests":        inVTC(`{"path":"a","tests":[`, `{},`, `{}]}`),
		"vtc attempts":     inVTC(`{"path":"a","tests":[{"attempts":[`, `"",`, `""]}]}`),
		"vtc title":        inVTC(`{"path":"a","tests":[{"title":[`, `"",`, `""]}]}`),
		"vtc hook tests":   inVTC(`{"path":"a","screenshots":[{"path":"b -- before all hook.png"}],"tests":[`, `{"title":["a","b"]},`, `{}]}`),
		"vtc screenshots":  inVTC(`{"path":"a","screenshots":[`, `{"path":"a"},`, `{}]}`),
		"vtc problems":     {"a.json", `{"schema":1,"runner":"cypress","problems":[`, `{},`, `{}]}`},

		"snippet tests":       inSnippet(`"tests":[`, `{},`, `{}]`),
		"snippet title":       inSnippet(`"tests":[{"title":[`, `"",`, `""]}]`),
		"snippet attempts":    inSnippet(`"tests":[{"attempts":[`, `{},`, `{}]}]`),
		"snippet screenshots": inSnippet(`"screenshots":[`, `{},`, `{}]`),

		"whitespace":  {"a.json", `{"config":{` + "", "  \n", `},"stats":{}}`},
		"long number": {"a.json", `{"config":{"shard":{"total":`, "1", `}},"stats":{}}`},
		"long key":    {"a.json", `{"config":{"`, "aaaa", `":1},"stats":{}}`},

		"junit cases":      {"a.xml", `<testsuites><testsuite file="a.cy.js">`, `<testcase/>`, `</testsuite></testsuites>`},
		"junit failures":   {"a.xml", `<testsuites><testsuite file="a.cy.js"><testcase>`, `<failure/>`, `</testcase></testsuite></testsuites>`},
		"junit output":     {"a.xml", `<testsuites><testsuite file="a.cy.js"><testcase>`, `<system-out/>`, `</testcase></testsuite></testsuites>`},
		"junit text":       {"a.xml", `<testsuites><testsuite file="a.cy.js"><testcase><failure>`, `text`, `</failure></testcase></testsuite></testsuites>`},
		"junit deep":       {"a.xml", `<testsuites><testsuite file="a.cy.js">`, `<a>`, ``},
		"junit attributes": {"a.xml", `<testsuites><testsuite `, `a="" `, `></testsuite></testsuites>`},

		"unit cases":      inUnits(``, `<testcase name="a"/>`, ``),
		"unit failures":   inUnits(`<testcase name="a">`, `<failure/>`, `</testcase>`),
		"unit failed":     inUnits(``, `<testcase name="a"><failure message="b"/></testcase>`, ``),
		"unit reruns":     inUnits(`<testcase name="a">`, `<rerunFailure message="b"/>`, `</testcase>`),
		"unit text":       inUnits(`<testcase name="a"><failure>`, `text `, `</failure></testcase>`),
		"unit properties": inUnits(`<properties>`, `<property name="java.a" value="b"/>`, `</properties><testcase name="a"/>`),
		"unit suites":     inUnits(``, `<testsuite name="b" timestamp="2026-12-20T10:00:00Z" time="1"><testcase name="a"/></testsuite>`, ``),
		"trx results":     {"a.trx", `<TestRun><Results>`, `<UnitTestResult testId="a" testName="b" outcome="Passed"/>`, `</Results></TestRun>`},
		"trx failures":    {"a.trx", `<TestRun><Results>`, `<UnitTestResult testId="a" testName="b" outcome="Failed"><Output><ErrorInfo><Message>c</Message></ErrorInfo></Output></UnitTestResult>`, `</Results></TestRun>`},
		"trx inner":       {"a.trx", `<TestRun><Results>`, `<UnitTestResult testId="a"><InnerResults>`, ``},
		"trx definitions": {"a.trx", `<TestRun><TestDefinitions>`, `<UnitTest id="a"><TestCategory><TestCategoryItem TestCategory="c"/></TestCategory></UnitTest>`, `</TestDefinitions></TestRun>`},
		"trx text":        {"a.trx", `<TestRun><Results><UnitTestResult outcome="Failed"><Output><ErrorInfo><Message>`, `text `, `</Message></ErrorInfo></Output></UnitTestResult></Results></TestRun>`},

		"jest files":      inJest(``, `{"name":"/w/a.test.js"},`, `{}`),
		"jest broken":     inJest(``, `{"name":"/w/a.test.js","status":"failed","message":"b"},`, `{}`),
		"jest assertions": inJest(`{"name":"/w/a.test.js","assertionResults":[`, `{"title":"a","status":"passed"},`, `{}]}`),
		"jest failures":   inJest(`{"name":"/w/a.test.js","assertionResults":[`, `{"title":"a","status":"failed","failureMessages":["b"]},`, `{}]}`),
		"jest messages":   inJest(`{"name":"/w/a.test.js","assertionResults":[{"title":"a","status":"failed","failureMessages":[`, `"b",`, `""]}]}`),
		"jest titles":     inJest(`{"name":"/w/a.test.js","assertionResults":[{"title":"a","status":"passed","ancestorTitles":[`, `"b",`, `""]}]}`),

		"go output":   inGo(`{"Action":"run","Package":"a","Test":"T"}`+"\n", `{"Action":"output","Package":"a","Test":"T","Output":"text\n"}`),
		"go failures": inGo(``, `{"Action":"fail","Package":"a","Test":"T"}`),
		"go said":     inGo(``, `{"Action":"output","Package":"a","Test":"T","Output":"    cart_test.go:3: text\n"}`+"\n"+`{"Action":"fail","Package":"a","Test":"T"}`),
		"go packages": inGo(``, `{"Action":"fail","Package":"a"}`),
		"go builds":   inGo(``, `{"Action":"build-output","ImportPath":"a","Output":"text\n"}`),
		"go subtests": inGo(``, `{"Action":"run","Package":"a","Test":"T/`+strings.Repeat("s/", 200)+`"}`),
		"go long":     {"a.jsonl", `{"Action":"output","Package":"a","Test":"T","Output":"`, `text`, `"}` + "\n"},

		"tap points":     inTAP(``, "ok 1 - a\n"),
		"tap timed":      inTAP(``, "ok 1 - adds to the cart # time=12ms\n"),
		"tap failures":   inTAP(``, "not ok 1 - a\n"),
		"tap placed":     inTAP(``, "not ok 1 - adds to the cart\n  ---\n  location: 'cart.test.js:3:1'\n  ...\n"),
		"tap yaml":       inTAP("not ok 1 - a\n  ---\n", "  a: b\n"),
		"tap comments":   inTAP("not ok 1 - a\n", "# text\n"),
		"tap groups":     inTAP(``, "ok 1 - a {\n"),
		"tap subtests":   inTAP(``, "# Subtest: a\n"),
		"libtest events": {"a.jsonl", `{"type":"suite","event":"started","test_count":1}` + "\n", `{"type":"test","event":"failed","name":"a","stdout":"b"}` + "\n", ""},

		"split record": {"record.json", `{"schema":1,"shard":0,"of":1,"packages":[`, `{},`, `{}]}`},
	}
}

func inUnits(head, unit, tail string) hostile {
	return hostile{"a.xml", `<testsuites><testsuite name="c">` + head, unit, tail + `</testsuite></testsuites>`}
}

func inJest(head, unit, tail string) hostile {
	return hostile{"a.json", `{"numTotalTests":1,"testResults":[` + head, unit, tail + `]}`}
}

func inGo(head, unit string) hostile { return hostile{"a.jsonl", head, unit + "\n", ""} }

func inTAP(head, unit string) hostile { return hostile{"a.tap", "TAP version 13\n" + head, unit, ""} }

func (h hostile) write(w io.Writer, size int) error {
	chunk := strings.Repeat(h.unit, 1+(64<<10)/len(h.unit))
	_, err := io.WriteString(w, h.head)
	for n := 0; n < size && err == nil; n += len(chunk) {
		_, err = io.WriteString(w, chunk)
	}
	if err == nil {
		_, err = io.WriteString(w, h.tail)
	}
	return err
}

func (h hostile) archive(t testing.TB, size int) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, err := zw.Create(h.name)
	if err == nil {
		err = h.write(w, size)
	}
	if err == nil {
		err = zw.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func allocated(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// TestARepeatedArrayNeverGrowsPastTheBudget gives one document room for what its patterns take a second time: under the race detector a
// sync.Pool loses a part of what it gets back.
func TestARepeatedArrayNeverGrowsPastTheBudget(t *testing.T) {
	const size, budget = 1 << 20 / eighth, 64 << 20 / eighth
	pooled := map[string]uint64{"tap placed": budget}
	for name, h := range hostileReports() {
		raw := h.archive(t, size)
		for _, part := range []int{eighth, eighth * eighth} {
			a := &Artifact{ID: 1, Name: "a"}
			c := newCollector(a)
			c.room = roomOf(part)
			var err error
			used := allocated(func() { err = c.read(zipfetch.Bytes(raw)) })
			if err != nil || (used > budget+pooled[name] && !strings.HasSuffix(h.name, ".xml") && !strings.HasSuffix(h.name, ".trx")) {
				t.Errorf("%s: %d KB allocated for a document of %d KB in an archive of %d KB, err = %v", name, used>>10, size>>10, len(raw)>>10, err)
			}
			if n := weigh(a); n > maxUnitsKept*5/4/part || n > maxKept*5/4/part && !slices.ContainsFunc(a.Reports, unitReport) {
				t.Errorf("%s: %d KB kept with a limit of %d KB", name, n>>10, c.room.limit>>10)
			}
			if c.room.kept > int64(maxUnitsKept/part) {
				t.Errorf("%s: %d KB counted with a limit of %d KB", name, c.room.kept>>10, c.room.limit>>10)
			}
		}
	}
}

type meter struct {
	io.Reader
	unread int
	live   uint64
}

func heap() uint64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

func (m *meter) Read(p []byte) (int, error) {
	n, err := m.Reader.Read(p)
	if m.unread -= n; m.unread <= 0 {
		m.unread = 128 << 10 / eighth
		m.live = max(m.live, heap())
	}
	return n, err
}

func TestARepeatedElementIsNotHeldWhileItIsRead(t *testing.T) {
	const size, budget = 1 << 20 / eighth, 24 << 20 / eighth
	for name, h := range hostileReports() {
		if !strings.HasSuffix(h.name, ".xml") && !strings.HasSuffix(h.name, ".trx") {
			continue
		}
		var doc bytes.Buffer
		if err := h.write(&doc, size); err != nil {
			t.Fatal(err)
		}
		before := heap()
		m := &meter{Reader: bytes.NewReader(doc.Bytes())}
		if strings.HasSuffix(h.name, ".trx") {
			_, _ = decodeTRX(m, roomOf(eighth))
		} else {
			_, _ = decodeJUnit(m, roomOf(eighth))
		}
		if m.live > before+budget {
			t.Errorf("%s: %d KB held for a document of %d KB", name, (m.live-before)>>10, size>>10)
		}
	}
}

func weigh(a *Artifact) int {
	n := filesSize(a.Files)
	for _, r := range a.Reports {
		left := budget{1 << 40}
		r.fit(&left)
		for i := range r.Tests {
			for _, failed := range []bool{true, false} {
				fitDetails(&r.Tests[i], failed, &left)
			}
		}
		n += 1<<40 - left.left
	}
	return n
}

func collectPart(t testing.TB, part int, id int64, name string, raw []byte) *Artifact {
	t.Helper()
	a := &Artifact{ID: id, Name: name, Size: int64(len(raw))}
	c := newCollector(a)
	c.room = roomOf(part)
	if err := c.read(zipfetch.Bytes(raw)); err != nil {
		t.Fatal(err)
	}
	return a
}

func runPart(part int) *Run {
	return &Run{results: budget{maxRunResults / part}, details: budget{maxRunDetails / part}, light: budget{maxRunLight / part}}
}

func within(t testing.TB, limit int64, files map[string]string) *Artifact {
	t.Helper()
	a := &Artifact{ID: 1, Name: "a"}
	c := newCollector(a)
	c.room.limit = limit
	if err := c.read(zipfetch.Bytes(archive(t, files))); err != nil {
		t.Fatal(err)
	}
	if n := int64(weigh(a)); n > limit*5/4 {
		t.Errorf("%d KB kept of %d KB", n>>10, limit>>10)
	}
	return a
}

func bigReport(tests, steps int, message string) string {
	var b strings.Builder
	b.WriteString(`{"config":{"version":"1"},"suites":[{"file":"a.spec.ts","specs":[`)
	for i := range tests {
		status, errs := "passed", "[]"
		if i%2 == 1 {
			status, errs = "failed", `[{"message":"`+message+`"}]`
		}
		fmt.Fprintf(&b, `{"title":"test %d","tests":[{"expectedStatus":"passed","results":[{"status":%q,"errors":%s,"steps":[%s]}]}]},`, i, status, errs,
			strings.TrimSuffix(strings.Repeat(`{"title":"click the button","duration":5},`, steps), ","))
	}
	return strings.TrimSuffix(b.String(), ",") + `]}],"stats":{"duration":5}}`
}

func detailed(a *Artifact) (tests int, details map[string]int) {
	details = map[string]int{}
	for _, r := range a.Reports {
		tests += len(r.Tests)
		for _, x := range r.Tests {
			if at := x.Attempts[0]; len(at.Errors)+len(at.Steps) > 0 {
				details[at.Status]++
			}
		}
	}
	return tests, details
}

func TestDetailsOfPassedTestsGoBeforeThoseOfFailedOnes(t *testing.T) {
	const tests = 200
	a := within(t, 2<<20, map[string]string{"a.json": bigReport(tests, 200, strings.Repeat("why ", 256))})
	n, details := detailed(a)
	if n != tests || details["failed"] != tests/2 || details["passed"] == 0 || details["passed"] == tests/2 {
		t.Errorf("%d tests, details %v", n, details)
	}
	if len(a.Notes) != 1 || a.Notes[0].Reason != model.SkipTruncated || a.Notes[0].Count == 0 {
		t.Errorf("notes = %+v", a.Notes)
	}
	for _, x := range a.Reports[0].Tests {
		if at := x.Attempts[0]; len(at.Steps)+at.StepsCut != 200 {
			t.Fatalf("%s says %d steps and %d cut of 200", x.Test.TitlePath, len(at.Steps), at.StepsCut)
		}
	}
}

func TestARefusedReportLeavesTheOthers(t *testing.T) {
	fine := bigReport(4, 1, "why")
	for name, bad := range map[string]string{
		"nested":  `{"config":{},"suites":[` + strings.Repeat(`{"suites":[`, 200000),
		"cut":     fine[:len(fine)/2],
		"literal": `{"config":{"shard":{"total":` + strings.Repeat("1", 5000) + `}}}`,
	} {
		a := collect(t, 1, "a", archive(t, map[string]string{"1.json": fine, "2.xml": playwrightJUnit, "3.json": bad}))
		if n, _ := detailed(a); len(a.Reports) != 2 || n != 6 || len(a.Notes) != 1 {
			t.Errorf("%s: %d reports with %d tests, notes %+v", name, len(a.Reports), n, a.Notes)
		}
	}
}

func TestTheReportsOfAnArtifactShareOneCountOfValues(t *testing.T) {
	const values = 30_000_000
	fine := bigReport(4, 1, "why")
	a := &Artifact{ID: 1, Name: "a"}
	c := newCollector(a)
	c.room.values = values - 1000
	if err := c.read(zipfetch.Bytes(archive(t, map[string]string{"1.json": fine, "2.json": `{"config":{},"suites":[` + strings.Repeat(`{},`, 1000) + `{}]}`, "3.json": fine}))); err != nil {
		t.Fatal(err)
	}
	if n, _ := detailed(a); len(a.Reports) != 1 || n != 4 || len(a.Notes) != 1 || a.Notes[0].Reason != model.SkipTooLarge || a.Notes[0].Count != 2 {
		t.Errorf("%d reports with %d tests, notes %+v", len(a.Reports), n, a.Notes)
	}
}

func TestOneArtifactNeverPushesTheOthersOut(t *testing.T) {
	t.Parallel()
	const results, details, many, few = 2 << 20 / eighth, 3 << 20 / eighth, 3000 / eighth, 6
	fine := collect(t, 1, "a", archive(t, map[string]string{"a.json": bigReport(few, 20, "why")}))
	huge := collect(t, 1, "a", archive(t, map[string]string{"a.json": bigReport(many, 6, strings.Repeat("why ", 256))}))
	run := &Run{results: budget{results}, details: budget{details}}
	for range 4 {
		run.Add(throughCache(t, huge), true)
	}
	run.Add(fine, false)
	total := 0
	for i, a := range run.Artifacts {
		total += weigh(a)
		if n, _ := detailed(a); i < 4 && (n < 100/eighth || n == many || len(a.Notes) == 0) {
			t.Errorf("artifact %d keeps %d tests, notes %+v", i, n, a.Notes)
		}
	}
	if total > results+details || total < details {
		t.Errorf("the run keeps %d KB", total>>10)
	}
	alone := &Run{results: budget{results}, details: budget{details}}
	alone.Add(throughCache(t, huge), false)
	if n := weigh(alone.Artifacts[0]); n > results+details || n < (results+details)*9/10 {
		t.Errorf("a single artifact keeps %d KB", n>>10)
	}
	last := run.Artifacts[len(run.Artifacts)-1]
	if n, details := detailed(last); n != few || details["failed"] != few/2 || details["passed"] != few/2 || len(last.Notes) != 0 {
		t.Errorf("the last artifact lost something: %d tests, details %v, notes %+v", n, details, last.Notes)
	}
	runs, _ := Build("", run.Artifacts)
	if len(runs[0].Run.FailureGroups) == 0 {
		t.Error("no failure group")
	}
	for _, g := range runs[0].Run.FailureGroups {
		if g.Message == "" {
			t.Errorf("group %+v has no message", g)
		}
	}
}
