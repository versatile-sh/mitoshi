package server

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"html"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const demoLast = 16

type demoTest struct {
	file   string
	titles []string
	ms     float64
	slower float64
	err    string
	from   int
	at     []int
	retry  int
	skip   bool
}

func only(at ...int) []int { return at }

func (t demoTest) fails(nth int) bool {
	if t.from > 0 && nth >= t.from {
		return true
	}
	for _, n := range t.at {
		if n == nth {
			return true
		}
	}
	return false
}

func (t demoTest) flaky(nth int) bool { return t.retry > 0 && nth%t.retry == 1 }

func (t demoTest) seconds(nth int) float64 {
	h := fnv.New32a()
	fmt.Fprint(h, t.file, t.titles, nth)
	near := 0.88 + float64(h.Sum32()%240)/1000
	return math.Round(t.ms*near*(1+t.slower*float64(nth))) / 1000
}

const demoModule = "github.com/versatile-sh/vtc/"

var demoGo = []demoTest{
	{file: "internal/sched", titles: []string{"TestSchedulerFanout"}, ms: 1840, retry: 5, err: "sched_test.go:88: 3 of 4 workers got a shard within 2s"},
	{file: "internal/sched", titles: []string{"TestQueueOrder"}, ms: 12},
	{file: "internal/sched", titles: []string{"TestWorkerPanicIsReported"}, ms: 35},
	{file: "internal/cache", titles: []string{"TestEvictUnderLoad"}, ms: 2310, retry: 14, err: "evict_test.go:61: the cache holds 67108904 bytes, the limit is 67108864"},
	{file: "internal/cache", titles: []string{"TestKeyIsStable"}, ms: 8},
	{file: "internal/cache", titles: []string{"TestRestoreAfterCrash"}, ms: 240, at: only(demoLast), err: "restore_test.go:47: open index: unexpected EOF"},
	{file: "internal/cache", titles: []string{"TestRestoreFromAnOldVersion"}, ms: 190, at: only(demoLast), err: "restore_test.go:47: open index: unexpected EOF"},
	{file: "internal/net", titles: []string{"TestRetryBackoff"}, ms: 640, from: 11, at: only(4), err: "backoff_test.go:32: waited 1.02s before the second try, want at most 1s"},
	{file: "internal/net", titles: []string{"TestDialTimeout"}, ms: 410},
	{file: "internal/plan", titles: []string{"TestPlanSplitsByTime"}, ms: 21},
	{file: "internal/plan", titles: []string{"TestPlanKeepsOrder"}, ms: 6},
	{file: "internal/plan", titles: []string{"ExamplePlan"}, ms: 1},
	{file: "cmd/vtc", titles: []string{"TestExitCodes"}, ms: 930, slower: 0.05},
	{file: "cmd/vtc", titles: []string{"TestHelpNamesEveryFlag"}, ms: 0, skip: true},
}

var demoVitest = []demoTest{
	{file: "web/src/report/totals.test.ts", titles: []string{"totals", "counts a retried test once"}, ms: 9, at: only(demoLast), err: "AssertionError: expected 3 to be 2 // Object.is equality"},
	{file: "web/src/report/totals.test.ts", titles: []string{"totals", "leaves out skipped tests"}, ms: 4},
	{file: "web/src/report/share.test.ts", titles: []string{"share", "rounds to whole percent"}, ms: 3},
	{file: "web/src/graph/layout.test.ts", titles: []string{"layout", "places a chain in one column"}, ms: 18},
	{file: "web/src/graph/layout.test.ts", titles: []string{"layout", "with 500 nodes", "ends within a frame"}, ms: 410, slower: 0.03, at: only(6, 13), err: "Error: Test timed out in 500ms."},
	{file: "web/src/graph/layout.test.ts", titles: []string{"layout", "keeps labels apart"}, ms: 33},
	{file: "web/src/lib/format.test.ts", titles: []string{"format", "writes minutes"}, ms: 2},
	{file: "web/src/lib/format.test.ts", titles: []string{"format", "writes bytes"}, ms: 2},
	{file: "web/src/lib/format.test.ts", titles: []string{"format", "writes a date in another zone"}, ms: 0, skip: true},
}

var demoPytest = []demoTest{
	{file: "tests/test_merge.py", titles: []string{"TestMerge", "test_keeps_the_worst_result"}, ms: 140},
	{file: "tests/test_merge.py", titles: []string{"TestMerge", "test_reads_a_cut_file"}, ms: 95, from: 9, err: "AssertionError: assert 11 == 12"},
	{file: "tests/test_merge.py", titles: []string{"test_shards[1-4]"}, ms: 60},
	{file: "tests/test_merge.py", titles: []string{"test_shards[2-4]"}, ms: 62},
	{file: "tests/test_upload.py", titles: []string{"test_retries_after_503"}, ms: 3100, at: only(5, 8), err: "requests.exceptions.ReadTimeout: HTTPConnectionPool(host='127.0.0.1', port=8123): Read timed out. (read timeout=3)"},
	{file: "tests/test_upload.py", titles: []string{"test_signs_the_request"}, ms: 44},
	{file: "tests/test_import.py", titles: []string{"test_imports_every_format"}, ms: 5200, slower: 0.06},
	{file: "tests/test_import.py", titles: []string{"test_windows_paths"}, ms: 0, skip: true},
}

var demoJava = []demoTest{
	{file: "gateway.auth.TokenServiceTest", titles: []string{"refreshesAnExpiredToken()"}, ms: 320},
	{file: "gateway.auth.TokenServiceTest", titles: []string{"refusesAnUnknownIssuer()"}, ms: 45},
	{file: "gateway.auth.TokenServiceTest", titles: []string{"keepsTheClockSkew()"}, ms: 12, at: only(2, 6), err: "org.opentest4j.AssertionFailedError: expected: <2026-12-10T09:00:00Z> but was: <2026-12-10T09:00:01Z>"},
	{file: "gateway.route.RouterTest", titles: []string{"sendsTheRequestToTheNearestRegion()"}, ms: 780, from: 5, err: "java.lang.IllegalStateException: no healthy upstream for eu-west"},
	{file: "gateway.route.RouterTest", titles: []string{"triesTheNextRegion()"}, ms: 910, from: 5, err: "java.lang.IllegalStateException: no healthy upstream for eu-west"},
	{file: "gateway.route.RouterTest", titles: []string{"limitsEachClient()"}, ms: 1420, slower: 0.04},
	{file: "gateway.log.AccessLogTest", titles: []string{"masksTheSecrets()"}, ms: 25},
}

func demoArtifact(t *testing.T, id int64, name, file string, body []byte) *e2ereport.Artifact {
	t.Helper()
	raw := zipOf(t, map[string]string{file: string(body)})
	a := &e2ereport.Artifact{ID: id, Name: name, Size: int64(len(raw))}
	if err := e2ereport.Collect(zipfetch.Bytes(raw), a); err != nil {
		t.Fatal(err)
	}
	return a
}

func demoGoReport(t *testing.T, at time.Time, nth int) *e2ereport.Artifact {
	var b strings.Builder
	say := func(at time.Time, action, pkg, test, output string, took float64) {
		line := map[string]any{"Time": at, "Action": action, "Package": demoModule + pkg}
		if test != "" {
			line["Test"] = test
		}
		if output != "" {
			line["Output"] = output
		}
		if action == "pass" || action == "fail" || action == "skip" {
			line["Elapsed"] = took
		}
		raw, _ := json.Marshal(line)
		b.Write(append(raw, '\n'))
	}
	pass := func(tests []demoTest, again bool) {
		for i := 0; i < len(tests); {
			pkg, clock, bad, sum := tests[i].file, at.Add(time.Duration(i*90)*time.Millisecond), false, 0.0
			if again {
				clock = at.Add(9 * time.Second)
			}
			say(clock, "start", pkg, "", "", 0)
			for ; i < len(tests) && tests[i].file == pkg; i++ {
				x, name := tests[i], tests[i].titles[0]
				took, action, word := x.seconds(nth), "pass", "PASS"
				say(clock, "run", pkg, name, "", 0)
				switch {
				case x.skip:
					took, action, word = 0, "skip", "SKIP"
				case x.fails(nth), x.flaky(nth) && !again:
					action, word, bad = "fail", "FAIL", true
					say(clock, "output", pkg, name, "    "+x.err+"\n", 0)
				}
				clock, sum = clock.Add(time.Duration(took*float64(time.Second))), sum+took
				say(clock, "output", pkg, name, fmt.Sprintf("--- %s: %s (%.2fs)\n", word, name, took), 0)
				say(clock, action, pkg, name, "", took)
			}
			say(clock, map[bool]string{false: "pass", true: "fail"}[bad], pkg, "", "", sum)
		}
	}
	pass(demoGo, false)
	var again []demoTest
	for _, x := range demoGo {
		if x.flaky(nth) {
			again = append(again, x)
		}
	}
	if len(again) > 0 {
		pass(again, true)
	}
	return demoArtifact(t, 1, "go-test-results", "test.jsonl", []byte(b.String()))
}

func demoVitestReport(t *testing.T, at time.Time, nth int) *e2ereport.Artifact {
	var files []map[string]any
	for i := 0; i < len(demoVitest); {
		file, from, took, cases := demoVitest[i].file, at.UnixMilli()+int64(40*i), 0.0, []map[string]any{}
		for ; i < len(demoVitest) && demoVitest[i].file == file; i++ {
			x, last := demoVitest[i], len(demoVitest[i].titles)-1
			one := map[string]any{"ancestorTitles": x.titles[:last], "title": x.titles[last], "status": "passed", "duration": 1000 * x.seconds(nth), "failureMessages": []string{}, "meta": map[string]any{}, "tags": []string{}}
			switch {
			case x.skip:
				one["status"] = "skipped"
				delete(one, "duration")
			case x.fails(nth):
				one["status"], one["failureMessages"] = "failed", []string{fmt.Sprintf("%s\n    at /home/runner/work/vtc/vtc/%s:%d:21", x.err, file, 12+7*last)}
			}
			took, cases = took+1000*x.seconds(nth), append(cases, one)
		}
		files = append(files, map[string]any{"name": "/home/runner/work/vtc/vtc/" + file, "startTime": from, "endTime": from + int64(took), "status": "passed", "message": "", "assertionResults": cases})
	}
	raw, _ := json.Marshal(map[string]any{"numTotalTests": len(demoVitest), "startTime": at.UnixMilli(), "success": nth != demoLast, "testResults": files})
	return demoArtifact(t, 2, "vitest-results", "results.json", raw)
}

func demoCase(b *strings.Builder, class, name string, x demoTest, nth int, failure string) {
	fmt.Fprintf(b, `<testcase classname="%s" name="%s" time="%.3f">`, html.EscapeString(class), html.EscapeString(name), x.seconds(nth))
	switch {
	case x.skip:
		b.WriteString(`<skipped message="not on this system"/>`)
	case x.fails(nth):
		message, _, _ := strings.Cut(x.err, "\n")
		fmt.Fprintf(b, `<failure message="%s">%s</failure>`, html.EscapeString(message), html.EscapeString(failure))
	}
	b.WriteString("</testcase>")
}

func demoPytestReport(t *testing.T, at time.Time, nth int) *e2ereport.Artifact {
	var b strings.Builder
	fmt.Fprintf(&b, `<?xml version="1.0" encoding="utf-8"?><testsuites name="pytest tests"><testsuite name="pytest" timestamp="%s" hostname="runner">`, at.Format("2006-01-02T15:04:05.000000+00:00"))
	for i, x := range demoPytest {
		last := len(x.titles) - 1
		class := strings.Join(append([]string{strings.ReplaceAll(strings.TrimSuffix(x.file, ".py"), "/", ".")}, x.titles[:last]...), ".")
		demoCase(&b, class, x.titles[last], x, nth, fmt.Sprintf(">       assert result == expected\nE       %s\n\n%s:%d: AssertionError", x.err, x.file, 20+9*i))
	}
	b.WriteString("</testsuite></testsuites>")
	return demoArtifact(t, 3, "pytest-junit", "junit.xml", []byte(b.String()))
}

func demoJavaReport(t *testing.T, at time.Time, nth int) *e2ereport.Artifact {
	files := map[string]string{}
	for i := 0; i < len(demoJava); {
		var b strings.Builder
		class := demoJava[i].file
		fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?><testsuite name="%s" timestamp="%s" hostname="runner" time="1">`, class, at.Add(time.Duration(i)*time.Second).Format("2006-01-02T15:04:05.000Z"))
		for ; i < len(demoJava) && demoJava[i].file == class; i++ {
			x, short := demoJava[i], class[strings.LastIndex(class, ".")+1:]
			demoCase(&b, class, x.titles[0], x, nth, fmt.Sprintf("%s\n\tat %s.%s(%s.java:%d)", x.err, class, strings.TrimSuffix(x.titles[0], "()"), short, 30+11*i))
		}
		b.WriteString("</testsuite>")
		files["TEST-"+class+".xml"] = b.String()
	}
	raw := zipOf(t, files)
	a := &e2ereport.Artifact{ID: 4, Name: "junit-results", Size: int64(len(raw))}
	if err := e2ereport.Collect(zipfetch.Bytes(raw), a); err != nil {
		t.Fatal(err)
	}
	return a
}

func demoRecord(run model.Run, arts ...*e2ereport.Artifact) model.E2ERecord {
	rec := model.E2ERecord{Ref: run.RunRef, RunNumber: run.Number, Workflow: run.Workflow, Branch: run.Branch, SHA: run.SHA, RefClass: model.RefClassOf(run, "main"), At: run.CreatedAt, Actor: run.Actor, OS: []string{"linux"}, Coverage: []model.CoverageNote{}}
	runs, notes := e2ereport.Build(fmt.Sprint(run.Repo, "#", run.ID), arts)
	rec.Runs, rec.Coverage = runs, append(rec.Coverage, notes...)
	return rec
}
