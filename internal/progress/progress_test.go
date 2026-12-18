package progress

import (
	"os"
	"path/filepath"
	"testing"
)

const goStream = `{"Time":"2026-01-01T00:00:00Z","Action":"start","Package":"a"}
{"Action":"run","Package":"a","Test":"TestOne"}
{"Action":"output","Package":"a","Test":"TestOne","Output":"=== RUN TestOne\n"}
{"Action":"run","Package":"a","Test":"TestOne/sub"}
{"Action":"pass","Package":"a","Test":"TestOne/sub"}
{"Action":"pass","Package":"a","Test":"TestOne"}
{"Action":"run","Package":"a","Test":"TestTwo"}
{"Action":"fail","Package":"a","Test":"TestTwo"}
{"Action":"run","Package":"a","Test":"TestThree"}
`

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func appendTo(t *testing.T, path, s string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}

func TestGoJSONCountsTopLevelOnly(t *testing.T) {
	t.Parallel()
	g := newGoJSON(10)
	for _, l := range splitLines(goStream) {
		g.feed([]byte(l))
	}
	p := g.snapshot()
	if p.Done != 2 || p.Failed != 1 || p.Total != 10 || p.Current != "TestThree" || p.Runner != "go test" {
		t.Fatalf("got %+v", p)
	}
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return out
}

func TestTailerIncrementalAndPartialLines(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "out.json")
	tl := NewTailer(Options{Path: path, Total: 5})
	if tl.Poll() != nil {
		t.Fatal("progress before the file exists")
	}
	write(t, path, `{"Action":"pass","Package":"a","Test":"TestA"}`+"\n"+`{"Action":"pa`)
	p := tl.Poll()
	if p == nil || p.Done != 1 {
		t.Fatalf("after partial line: %+v", p)
	}
	appendTo(t, path, `ss","Package":"a","Test":"TestB"}`+"\n")
	p = tl.Poll()
	if p == nil || p.Done != 2 || p.Total != 5 {
		t.Fatalf("after completing line: %+v", p)
	}
}

func TestTailerTruncationResets(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "out.json")
	write(t, path, goStream)
	tl := NewTailer(Options{Path: path})
	if p := tl.Poll(); p == nil || p.Done != 2 {
		t.Fatalf("first: %+v", p)
	}
	write(t, path, `{"Action":"pass","Package":"b","Test":"TestZ"}`+"\n")
	if p := tl.Poll(); p == nil || p.Done != 1 {
		t.Fatalf("after truncation: %+v", p)
	}
}

const junitDoc = `<?xml version="1.0"?>
<testsuites><testsuite name="s" tests="3">
<testcase name="a"/>
<testcase name="b"><failure message="x"/></testcase>
<testcase name="c"><skipped/></testcase>
</testsuite></testsuites>`

func TestJUnitAutoDetected(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "r.xml")
	write(t, path, junitDoc)
	p := NewTailer(Options{Path: path}).Poll()
	if p == nil || p.Runner != "junit" || p.Done != 3 || p.Failed != 1 || p.Total != 3 {
		t.Fatalf("got %+v", p)
	}
}

func TestJUnitTruncatedDocumentKeepsCounts(t *testing.T) {
	t.Parallel()
	p := parseJUnit([]byte(`<testsuite><testcase name="a"/><testcase name="b"><fail`), 0)
	if p.Done != 2 {
		t.Fatalf("got %+v", p)
	}
}

func TestVTCUsesPlanUnits(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plan := filepath.Join(dir, "plan.json")
	write(t, plan, `{"shards":[{"index":0,"units":["m/a","m/b TestX","m/b TestY"]},{"index":1,"units":["m/c"]}]}`)
	out := filepath.Join(dir, "test.json")
	write(t, out, `{"Action":"pass","Package":"m/a"}`+"\n"+
		`{"Action":"run","Package":"m/b","Test":"TestX"}`+"\n"+
		`{"Action":"fail","Package":"m/b","Test":"TestX"}`+"\n"+
		`{"Action":"run","Package":"m/b","Test":"TestY"}`+"\n")
	p := NewTailer(Options{Path: out, Format: FormatVTC, PlanPath: plan, Shard: 0}).Poll()
	if p == nil || p.Runner != "vtc" || p.Done != 2 || p.Total != 3 || p.Failed != 1 || p.Current != "m/b TestY" {
		t.Fatalf("got %+v", p)
	}
}

func TestVTCWithoutPlanFallsBackToGoJSON(t *testing.T) {
	t.Parallel()
	out := filepath.Join(t.TempDir(), "test.json")
	write(t, out, `{"Action":"pass","Package":"m","Test":"TestX"}`+"\n")
	p := NewTailer(Options{Path: out, Format: FormatVTC, Total: 4}).Poll()
	if p == nil || p.Done != 1 || p.Total != 4 {
		t.Fatalf("got %+v", p)
	}
}
