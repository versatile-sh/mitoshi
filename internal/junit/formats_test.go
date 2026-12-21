package junit_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/junit"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func find(t *testing.T, cases []model.TestCase, suite, name string) model.TestCase {
	t.Helper()
	for _, c := range cases {
		if c.Suite == suite && c.Name == name {
			return c
		}
	}
	t.Fatalf("no case %q / %q in %+v", suite, name, cases)
	return model.TestCase{}
}

func TestDetectFromContent(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, file, want string
	}{
		{"trx", "sample.trx", junit.FormatTRX},
		{"jest", "jest.json", junit.FormatJest},
		{"vitest", "vitest.json", junit.FormatJest},
		{"tap", "tap14.tap", junit.FormatTAP},
		{"libtest", "libtest.jsonl", junit.FormatLibtest},
		{"nextest junit", "nextest.xml", junit.FormatJUnit},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := junit.Detect(fixture(t, tc.file)); got != tc.want {
				t.Fatalf("Detect = %q, want %q", got, tc.want)
			}
		})
	}
	for name, in := range map[string]string{
		"empty": "", "plain text": "hello world", "go json": `{"Action":"run","Package":"a","Test":"T"}`,
		"json without results": `{"a":1}`, "go plain ok": "ok  \tgithub.com/x/y\t0.1s", "binary": "\x00\x01\x02",
	} {
		if got := junit.Detect([]byte(in)); got != "" {
			t.Errorf("%s: Detect = %q, want none", name, got)
		}
	}
}

func TestParseReportMapsEveryFormat(t *testing.T) {
	t.Parallel()
	type want struct {
		suite, name string
		status      model.TestStatus
		dur         float64
	}
	tests := []struct {
		name, file string
		count      int
		want       []want
	}{
		{"trx", "sample.trx", 4, []want{
			{"Calc.Tests.CalcTests", "Adds_two_numbers", model.TestPassed, 0.0123456},
			{"Calc.Tests.CalcTests", "Rejects_negative", model.TestFailed, 1.5},
			{"Calc.Tests.CalcTests", "Skipped_for_now", model.TestSkipped, 0},
			{"Calc.Tests.SlowTests", "Times_out", model.TestError, 2.5},
		}},
		{"jest", "jest.json", 4, []want{
			{"sum.test.ts", "sum adds numbers", model.TestPassed, 0.003},
			{"sum.test.ts", "sum rejects bad input", model.TestFailed, 0.012},
			{"lib/format.test.ts", "later is pending", model.TestSkipped, 0},
			{"lib/format.test.ts", "format pads", model.TestPassed, 0.001},
		}},
		{"vitest", "vitest.json", 2, []want{
			{"price.test.ts", " price rounds half up", model.TestPassed, 0.0007},
			{"price.test.ts", " price handles zero", model.TestSkipped, 0},
		}},
		{"tap", "tap14.tap", 6, []want{
			{"math suite", "adds", model.TestPassed, 0.0004521},
			{"math suite", "divides by zero", model.TestFailed, 0.00125},
			{"math suite", "later", model.TestSkipped, 0.00005},
			{"", "standalone", model.TestPassed, 0.012},
			{"", "flaky thing", model.TestSkipped, 0},
			{"", "plain without yaml", model.TestPassed, 0},
		}},
		{"libtest", "libtest.jsonl", 4, []want{
			{"parser::tests", "reads_header", model.TestPassed, 0.000412},
			{"parser::tests", "rejects_empty", model.TestFailed, 0.002},
			{"", "slow_one", model.TestPassed, 2.5},
			{"", "ignored_one", model.TestSkipped, 0},
		}},
		{"nextest junit", "nextest.xml", 4, []want{
			{"mycrate", "parser::tests::rejects_empty", model.TestFailed, 0.002},
			{"mycrate", "ignored_one", model.TestSkipped, 0},
			{"mycrate::bin/cli", "main_runs", model.TestPassed, 2.5},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cases, err := junit.ParseReport(bytes.NewReader(fixture(t, tc.file)))
			if err != nil {
				t.Fatal(err)
			}
			if len(cases) != tc.count {
				t.Fatalf("got %d cases, want %d: %+v", len(cases), tc.count, cases)
			}
			for _, w := range tc.want {
				c := find(t, cases, w.suite, w.name)
				if c.Status != w.status || c.DurationS < w.dur-1e-9 || c.DurationS > w.dur+1e-9 {
					t.Errorf("%s / %s = %+v, want %v %v", w.suite, w.name, c, w.status, w.dur)
				}
			}
		})
	}
}

func TestResultsCarryFailureOutput(t *testing.T) {
	t.Parallel()
	tests := []struct{ format, file, contains string }{
		{junit.FormatTRX, "sample.trx", "Expected: 1"},
		{junit.FormatJest, "jest.json", "Received: 4"},
		{junit.FormatTAP, "tap14.tap", "ERR_ASSERTION"},
		{junit.FormatLibtest, "libtest.jsonl", "panicked at src/parser.rs"},
	}
	for _, tc := range tests {
		t.Run(tc.format, func(t *testing.T) {
			t.Parallel()
			res, err := junit.ParseResults(tc.format, bytes.NewReader(fixture(t, tc.file)))
			if err != nil {
				t.Fatal(err)
			}
			var got string
			for _, r := range res {
				if r.Case.Failing() {
					got += strings.Join(r.Output, "\n")
				}
				if len(r.Output) > model.MaxResultOutput || (!r.Case.Failing() && len(r.Output) > 0) {
					t.Fatalf("bad output on %+v", r)
				}
			}
			if !strings.Contains(got, tc.contains) || strings.Contains(got, "\x1b") {
				t.Fatalf("output %q lacks %q", got, tc.contains)
			}
		})
	}
}

func TestTAPSubtestContainersAreNotCases(t *testing.T) {
	t.Parallel()
	cases, err := junit.ParseReport(bytes.NewReader(fixture(t, "tap14.tap")))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if c.Name == "math suite" {
			t.Fatalf("container reported as a case: %+v", c)
		}
	}
}

func TestTAPFailedContainerWithoutFailedChildIsACase(t *testing.T) {
	t.Parallel()
	in := "TAP version 14\n# Subtest: suite\n    ok 1 - child\n    1..1\nnot ok 1 - suite\n  ---\n  error: 'hook failed'\n  ...\n1..1\n"
	cases, err := junit.ParseReport(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 2 || find(t, cases, "", "suite").Status != model.TestFailed {
		t.Fatalf("%+v", cases)
	}
}

func TestTAPWithoutHeaderPlainPoints(t *testing.T) {
	t.Parallel()
	in := "1..3\nok 1 first\nnot ok 2 - second\nok 3 - third # skip no db\n"
	cases, err := junit.ParseReport(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 3 || find(t, cases, "", "first").Status != model.TestPassed || find(t, cases, "", "second").Status != model.TestFailed || find(t, cases, "", "third").Status != model.TestSkipped {
		t.Fatalf("%+v", cases)
	}
}

func TestParseReportRejectsGarbageWithoutPanic(t *testing.T) {
	t.Parallel()
	inputs := map[string]struct {
		in      string
		wantErr bool
	}{
		"unknown":        {"just some log output\nnothing here\n", true},
		"truncated trx":  {`<TestRun xmlns="http://microsoft.com/schemas/VisualStudio/TeamTest/2010"><Results><UnitTestResult testId=`, true},
		"truncated jest": {`{"testResults":[{"name":"a","assertionResults":[{"fullName"`, true},
		"jest wrong":     {`{"testResults":"nope"}`, true},
		"bad libtest":    {"{ \"type\": \"test\", \"event\": \"ok\", \"name\": \n{{{{\n", false},
		"tap noise":      {"TAP version 13\n\x00\x01 ok ok ok\n---\n...\n    # Subtest:\n   not ok\n", false},
		"empty":          {"", true},
	}
	for name, tc := range inputs {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := junit.ParseReport(strings.NewReader(tc.in))
			if tc.wantErr && err == nil {
				t.Fatal("want an error")
			}
		})
	}
}

func TestLineParsersHandleSplitInput(t *testing.T) {
	t.Parallel()
	p := junit.NewLineParser(junit.FormatLibtest)
	if evs := p.Feed([]byte(`{ "type": "test", "event": "ok", "na`)); len(evs) != 0 {
		t.Fatalf("a partial line must yield nothing: %+v", evs)
	}
	evs := p.Feed([]byte(`{ "type": "test", "event": "started", "name": "a::b" }`))
	if len(evs) != 1 || !evs[0].Started || evs[0].Case.Suite != "a" || evs[0].Case.Name != "b" {
		t.Fatalf("%+v", evs)
	}
	tp := junit.NewLineParser(junit.FormatTAP)
	if evs := tp.Feed([]byte("ok 1 - waits for yaml")); len(evs) != 0 {
		t.Fatalf("a point waits for its diagnostics: %+v", evs)
	}
	tp.Feed([]byte("  ---"))
	tp.Feed([]byte("  duration_ms: 5"))
	evs = tp.Feed([]byte("  ..."))
	if len(evs) != 1 || evs[0].Case.DurationS != 0.005 {
		t.Fatalf("%+v", evs)
	}
	tp.Feed([]byte("ok 2 - idle"))
	if evs := tp.Flush(); len(evs) != 1 || evs[0].Case.Name != "idle" {
		t.Fatalf("%+v", evs)
	}
	if junit.NewLineParser(junit.FormatTRX) != nil {
		t.Fatal("trx is not a line format")
	}
}

func TestParseReportRefusesTooManyCases(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("TAP version 13\n")
	for i := 0; i <= junit.MaxCases; i++ {
		b.WriteString("ok 1 - t" + strconv.Itoa(i) + "\n")
	}
	if _, err := junit.ParseReport(strings.NewReader(b.String())); !errors.Is(err, junit.ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseZipReadsEveryFormatAndSkipsOthers(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range map[string][]byte{
		"a/results.trx":          fixture(t, "sample.trx"),
		"a/jest.json":            fixture(t, "jest.json"),
		"a/vitest-report.json":   fixture(t, "vitest.json"),
		"a/out.tap":              fixture(t, "tap14.tap"),
		"a/libtest.jsonl":        fixture(t, "libtest.jsonl"),
		"a/nextest.xml":          fixture(t, "nextest.xml"),
		"a/mitoshi-samples.json": []byte(`{"job_id":1}`),
		"a/package.json":         []byte(`{"name":"x"}`),
		"a/random.tap":           []byte("not tap at all"),
		"a/notes.txt":            fixture(t, "tap14.tap"),
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	cases, _, err := junit.ParseZip(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if want := 4 + 4 + 2 + 6 + 4 + 4; len(cases) != want {
		t.Fatalf("got %d cases, want %d", len(cases), want)
	}
}
