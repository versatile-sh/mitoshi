package extension

import (
	"fmt"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func readerOf(t *testing.T, lines string) *mapping {
	t.Helper()
	src := "schema: mitoshi.extension/1\nname: x\nversion: 1\ndescription: x\nreaders:\n  - id: r\n    files: [\"*\"]\n"
	for line := range strings.SplitSeq(strings.TrimSpace(lines), "\n") {
		src += "    " + line + "\n"
	}
	m, err := config.ParseManifest(config.ManifestName, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	out, err := newMapping(m.Readers[0])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func listed(cases []model.TestCase) string {
	var out []string
	for _, c := range cases {
		s := fmt.Sprintf("%s|%s|%s|%s|%g|%s", c.Suite, c.Name, c.File, c.Status, c.DurationS, c.Message)
		if c.Flaky {
			s += "|flaky"
		}
		if c.Project != "" {
			s += "|" + c.Project
		}
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

func TestAMappingReadsReportsOfManyShapes(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ reader, report, want string }{
		"nested JSON": {
			"format: json\ntests: suites.cases\nfields: {name: title, suite: ^.name, file: ^.path, duration_ms: took, message: errors.text}\nstatus: {from: result, passed: ok, failed: [bad, broken], skipped: skip}",
			`{"suites": [{"cases": [{"title": "adds", "result": "OK", "took": 1500}, {"title": "pays", "result": "bad", "took": "2s", "errors": [{"text": "no"}, {"text": "never"}]}], "name": "cart", "path": "cart.x"},
			  {"name": "login", "cases": [{"title": "waits", "result": "skip"}]}]}`,
			"cart|adds|cart.x|passed|1.5|\ncart|pays|cart.x|failed|2|no\nnever\nlogin|waits||skipped|0|",
		},
		"names as keys, a status that is not there": {
			"format: json\ntests: checks.*\nfields: {name: \"#key\", message: why}\nstatus: {from: why, passed: \"\", failed: [slow, wrong]}",
			`{"checks": {"home": {}, "cart": {"why": "slow"}, "pay": {"why": null}}}`,
			"|home||passed|0|\n|cart||failed|0|slow\n|pay||passed|0|",
		},
		"lists under their outcome": {
			"format: json\ntests: results.*\nfields: {name: .}\nstatus: {from: \"#key\", passed: passed, failed: failed}",
			`{"results": {"passed": ["a", "b"], "failed": ["c"]}}`,
			"|a||passed|0|\n|b||passed|0|\n|c||failed|0|",
		},
		"suites in suites": {
			"format: json\ntests: \"**.tests\"\nfields: {name: name, suite: ^^.title}\nstatus: {from: ok, passed: true, failed: false}",
			`{"title": "all", "suites": [{"title": "one", "tests": [{"name": "x", "ok": true}], "suites": [{"title": "two", "tests": [{"name": "y", "ok": false}]}]}]}`,
			"all › one|x||passed|0|\nall › one › two|y||failed|0|",
		},
		"a list at the top, a flaky word, a name in parts": {
			"format: json\nfields: {name: path, project: browser, duration_ns: ns}\nstatus: {from: state, passed: done, failed: error, flaky: unstable}",
			`[{"path": ["a", "b"], "state": "unstable", "browser": "firefox", "ns": 2500000000}]`,
			"|a › b||passed|2.5||flaky|firefox",
		},
		"a line for each test among other lines": {
			"format: ndjson\nwhere: {event: test_end}\nfields: {name: test.name, duration_s: test.s}\nstatus: {from: test.status, passed: pass, failed: fail}",
			"starting\n{\"event\": \"start\"}\n{\"event\": \"test_end\", \"test\": {\"name\": \"a\", \"status\": \"fail\", \"s\": 1}}\n\n{\"event\": \"test_end\", \"test\": {\"name\": \"a\", \"status\": \"pass\", \"s\": 0.5}}",
			"|a||passed|1.5||flaky",
		},
		"XML with attributes": {
			"format: xml\ntests: report.group.check\nfields: {name: \"@name\", suite: ^.@title, message: problem.text, duration_s: \"@time\"}\nstatus: {from: \"*.#key\", passed: \"\", failed: problem, skipped: ignored}",
			`<?xml version="1.0"?><report><group title="api"><check name="a &amp; b" time="0.25"/><check name="c"><log>x</log><problem><text> it broke </text></problem></check><check name="d"><ignored/></check></group></report>`,
			"api|a & b||passed|0.25|\napi|c||failed|0|it broke\napi|d||skipped|0|",
		},
		"XML with the words that a tool uses": {
			"format: xml\ntests: \"**.check\"\nwhere: {\"@kind\": [test, probe]}\nfields: {name: title}\nstatus: {from: \"@result\", passed: success, failed: failure, error: crash}",
			`<r><s><check kind="test" result="success"><title>a</title></check><check kind="setup" result="failure"><title>b</title></check></s><check kind="probe" result="crash"><title>c</title></check></r>`,
			"|a||passed|0|\n|c||error|0|",
		},
	} {
		got, notes, err := readerOf(t, tc.reader).read([]byte(tc.report))
		if err != nil || listed(got) != tc.want {
			t.Errorf("%s (%+v, %v):\n%s\nwant\n%s", name, notes, err, listed(got), tc.want)
		}
	}
}

func TestAMappingLeavesOutWhatItDoesNotKnow(t *testing.T) {
	t.Parallel()
	m := readerOf(t, "format: json\nfields: {name: n}\nstatus: {from: s, passed: ok, failed: bad}")
	got, notes, err := m.read([]byte(`[{"n": "a", "s": "ok"}, {"n": "b", "s": "odd"}, {"s": "ok"}, {"n": "c"}, 7]`))
	if err != nil || len(got) != 1 || notes.Unknown != 2 || strings.Join(notes.Words, ",") != "odd," || notes.Nameless != 2 {
		t.Errorf("got %d, %+v, %v", len(got), notes, err)
	}
	for report, want := range map[string]string{
		`{"n": `:     "not valid JSON at byte",
		`<a><b></a>`: "not valid JSON at byte",
		``:           "",
	} {
		if _, _, err := m.read([]byte(report)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", report, err, want)
		}
	}
	x := readerOf(t, "format: xml\ntests: a.b\nfields: {name: n}\nstatus: {from: s, passed: ok, failed: bad}")
	if _, _, err := x.read([]byte(`<a><b></a>`)); err == nil || !strings.Contains(err.Error(), "not valid XML") {
		t.Errorf("broken XML: %v", err)
	}
	lines := readerOf(t, "format: ndjson\nfields: {name: n}\nstatus: {from: s, passed: ok, failed: bad}")
	if _, _, err := lines.read([]byte("one\ntwo\n")); err == nil || !strings.Contains(err.Error(), "no line") {
		t.Errorf("a log: %v", err)
	}
}

func TestAMappingHasLimits(t *testing.T) {
	t.Parallel()
	m := readerOf(t, "format: json\nfields: {name: n}\nstatus: {from: s, passed: ok, failed: bad}")
	many := "[" + strings.Repeat(`{"n":"a","s":"ok"},`, maxResults+1) + "0]"
	if _, _, err := m.read([]byte(many)); err != errReportSize {
		t.Errorf("more results than are kept: %v", err)
	}
	if _, _, err := m.read([]byte("[" + strings.Repeat("0,", maxNodes) + "0]")); err != errReportSize {
		t.Errorf("more values than are held: %v", err)
	}
	if _, _, err := m.read([]byte(strings.Repeat("[", 20_000))); err == nil {
		t.Error("a document of any depth was read")
	}
	slow := readerOf(t, "format: json\ntests: t\nfields: {name: ^.**.missing}\nstatus: {from: s, passed: ok, failed: bad}")
	if _, _, err := slow.read([]byte(`{"t": [` + strings.Repeat("{},", 19_000) + `{}]}`)); err != errReportSize {
		t.Errorf("a path that visits everything for each test: %v", err)
	}
	got, _, err := m.read([]byte(`[{"n": "` + strings.Repeat("é", 100_000) + `", "s": "ok"}]`))
	if err != nil || len(got) != 1 || len(got[0].Name) > maxResultText {
		t.Errorf("a name of any length: %d, %v", len(got), err)
	}
}

func TestAPathThatCannotBeRead(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"a..b", ".a", "a.", "**", "**.a.**.b", "#key.a", "a.\"b", strings.Repeat("a", 300)} {
		if got, err := parseRoute(s); err == nil {
			t.Errorf("%q was read as %v", s, got)
		}
	}
	r, err := parseRoute(`"a.b".*.@id`)
	if err != nil || len(r) != 3 || r[0].name != "a.b" || r[2].name != "@id" {
		t.Errorf("route = %+v, %v", r, err)
	}
	for src, want := range map[string]string{
		"format: json\nfields: {name: a..b}\nstatus: {passed: ok, failed: bad}":    "fields.name",
		"format: json\nfields: {name: a}\nstatus: {passed: ok, failed: [bad, OK]}": "listed twice",
	} {
		m, err := config.ParseManifest(config.ManifestName, []byte("schema: mitoshi.extension/1\nname: x\nversion: 1\ndescription: x\nreaders:\n  - id: r\n    files: a\n    "+strings.ReplaceAll(src, "\n", "\n    ")+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := newMapping(m.Readers[0]); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", src, err, want)
		}
	}
}

func TestTheLinesOfAReaderProgram(t *testing.T) {
	t.Parallel()
	got, err := resultLines([]byte("{\"name\":\"a\",\"suite\":\"s\",\"status\":\"passed\",\"duration_s\":1.5}\n\n{\"name\":\"b\",\"status\":\"failed\",\"message\":\"no\"}\n"))
	if err != nil || listed(got) != "s|a||passed|1.5|\n|b||failed|0|no" {
		t.Errorf("results = %s, %v", listed(got), err)
	}
	for out, want := range map[string]string{
		"{\"name\":\"a\",\"status\":\"passed\"}\nhello":      "line 2 of what it printed is not a result",
		"{\"status\":\"passed\"}":                            "line 1 of what it printed has no name",
		"{\"name\":\"a\",\"status\":\"green\"}":              "the status \"green\"",
		"{\"name\":\"a\",\"status\":\"passed\",\"x\":1}":     "not a result",
		"{\"name\":\"" + strings.Repeat("a", 70<<10) + "\"}": "longer than 64 KiB",
	} {
		if _, err := resultLines([]byte(out)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.60q: %v, want %q", out, err, want)
		}
	}
}
