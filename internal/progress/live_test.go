package progress

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var base = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func ev(at float64, action, pkg, test string, extra string) string {
	ts := base.Add(time.Duration(at * float64(time.Second))).Format(time.RFC3339Nano)
	s := fmt.Sprintf(`{"Time":%q,"Action":%q,"Package":%q`, ts, action, pkg)
	if test != "" {
		s += fmt.Sprintf(`,"Test":%q`, test)
	}
	return s + extra + "}"
}

func out(at float64, pkg, test, text string) string {
	return ev(at, "output", pkg, test, fmt.Sprintf(`,"Output":%q`, text+"\n"))
}

func fed(now float64, lines ...string) *tracker {
	t := newTracker(func() time.Time { return base.Add(time.Duration(now * float64(time.Second))) })
	for _, l := range lines {
		t.feed([]byte(l))
	}
	return t
}

func TestTrackerParallelTestsAllAppear(t *testing.T) {
	t.Parallel()
	tr := fed(5,
		ev(0, "run", "p", "TestA", ""), ev(0, "pause", "p", "TestA", ""),
		ev(0, "run", "p", "TestB", ""), ev(0, "pause", "p", "TestB", ""),
		ev(0, "run", "p", "TestC", ""), ev(0, "pause", "p", "TestC", ""),
		ev(1, "cont", "p", "TestA", ""), ev(1, "cont", "p", "TestB", ""),
	)
	b := tr.batch("go test", 0, 0, 0)
	if len(b.Running) != 3 {
		t.Fatalf("running %+v", b.Running)
	}
	by := map[string]model.LiveTest{}
	for _, r := range b.Running {
		by[r.Name] = r
	}
	if r := by["TestA"]; r.Paused || r.ElapsedS != 4 {
		t.Fatalf("A %+v", r)
	}
	if r := by["TestC"]; !r.Paused || r.ElapsedS != 0 {
		t.Fatalf("C %+v", r)
	}
}

func TestTrackerPausedTimeDoesNotTick(t *testing.T) {
	t.Parallel()
	tr := fed(10,
		ev(0, "run", "p", "TestA", ""), ev(2, "pause", "p", "TestA", ""), ev(6, "cont", "p", "TestA", ""),
	)
	b := tr.batch("go test", 0, 0, 0)
	if got := b.Running[0].ElapsedS; got != 6 {
		t.Fatalf("elapsed %v want 6 (2 before pause + 4 after cont)", got)
	}
	tr = fed(10, ev(0, "run", "p", "TestA", ""), ev(2, "pause", "p", "TestA", ""))
	b = tr.batch("go test", 0, 0, 0)
	if r := b.Running[0]; !r.Paused || r.ElapsedS != 2 {
		t.Fatalf("paused %+v", r)
	}
}

func TestTrackerSubtestsAndFinish(t *testing.T) {
	t.Parallel()
	tr := fed(9,
		ev(0, "run", "p", "TestX", ""), ev(0, "run", "p", "TestX/case", ""),
		ev(1, "pass", "p", "TestX/case", `,"Elapsed":1.5`), ev(1, "pass", "p", "TestX", `,"Elapsed":2.5`),
		ev(1, "skip", "p", "TestY", `,"Elapsed":0`),
	)
	b := tr.batch("go test", 1, 3, 0)
	if len(b.Running) != 0 || len(b.Finished) != 3 {
		t.Fatalf("%+v", b)
	}
	if f := b.Finished[0]; f.Name != "TestX/case" || f.DurationS != 1.5 || f.Outcome != "pass" || f.Seq != 1 {
		t.Fatalf("%+v", f)
	}
	if b.Finished[2].Outcome != "skip" {
		t.Fatalf("%+v", b.Finished[2])
	}
}

func TestTrackerFailureKeepsLastOutputLinesRedacted(t *testing.T) {
	t.Parallel()
	lines := []string{ev(0, "run", "p", "TestF", "")}
	for i := 0; i < 100; i++ {
		lines = append(lines, out(0, "p", "TestF", fmt.Sprintf("line %d", i)))
	}
	lines = append(lines, out(0, "p", "TestF", "password=hunter2secret"), ev(1, "fail", "p", "TestF", `,"Elapsed":1`))
	b := fed(2, lines...).batch("go test", 1, 1, 1)
	got := b.Finished[0].Output
	if len(got) != model.MaxResultOutput {
		t.Fatalf("len %d", len(got))
	}
	if !strings.Contains(got[len(got)-1], "[redacted]") || strings.Contains(strings.Join(got, ""), "hunter2") {
		t.Fatalf("not redacted: %v", got[len(got)-1])
	}
	if got[0] != "line 61" {
		t.Fatalf("first kept %q", got[0])
	}
}

func TestTrackerPassDropsOutput(t *testing.T) {
	t.Parallel()
	b := fed(2, ev(0, "run", "p", "T", ""), out(0, "p", "T", "chatty"), ev(1, "pass", "p", "T", `,"Elapsed":1`)).batch("go test", 1, 1, 0)
	if b.Finished[0].Output != nil {
		t.Fatalf("%v", b.Finished[0].Output)
	}
}

func TestTrackerLongLineTruncated(t *testing.T) {
	t.Parallel()
	b := fed(2, ev(0, "run", "p", "T", ""), out(0, "p", "T", strings.Repeat("x", 5000)), ev(1, "fail", "p", "T", "")).batch("go test", 1, 1, 1)
	if n := len(b.Finished[0].Output[0]); n != model.MaxOutputLine {
		t.Fatalf("len %d", n)
	}
}

func TestTrackerPackageOutputWithoutTestAttachesToPackageFail(t *testing.T) {
	t.Parallel()
	b := fed(2,
		out(0, "p", "", "panic: boom"), out(0, "p", "", "goroutine 1 [running]:"),
		ev(1, "fail", "p", "", `,"Elapsed":0.3`),
	).batch("go test", 0, 0, 0)
	f := b.Finished[0]
	if f.Name != "" || f.Pkg != "p" || f.Outcome != "fail" || len(f.Output) != 2 || f.DurationS != 0.3 {
		t.Fatalf("%+v", f)
	}
}

func TestTrackerBuildFailure(t *testing.T) {
	t.Parallel()
	b := fed(2,
		`{"ImportPath":"p [p.test]","Action":"build-output","Output":"p/x.go:3:1: undefined: y\n"}`,
		`{"ImportPath":"p [p.test]","Action":"build-fail"}`,
		`{"Action":"fail","Package":"p","Elapsed":0}`,
	).batch("go test", 0, 0, 0)
	if len(b.Finished) != 2 || b.Finished[0].Pkg != "p [p.test]" || b.Finished[0].Output[0] != "p/x.go:3:1: undefined: y" {
		t.Fatalf("%+v", b.Finished)
	}
}

func TestTrackerPackageFailMarksStillRunningTestsFailed(t *testing.T) {
	t.Parallel()
	b := fed(40,
		ev(0, "run", "p", "TestHang", ""), out(1, "p", "TestHang", "panic: test timed out after 30s"),
		ev(30, "fail", "p", "", `,"Elapsed":30`),
	).batch("go test", 0, 0, 0)
	if len(b.Running) != 0 || len(b.Finished) != 2 {
		t.Fatalf("%+v", b)
	}
	h := b.Finished[0]
	if h.Name != "TestHang" || h.Outcome != "fail" || h.DurationS != 30 || len(h.Output) != 1 {
		t.Fatalf("%+v", h)
	}
}

func TestTrackerPackagePassDropsLeftovers(t *testing.T) {
	t.Parallel()
	b := fed(5, ev(0, "run", "p", "T", ""), ev(1, "pass", "p", "", `,"Elapsed":1`)).batch("go test", 0, 0, 0)
	if len(b.Running) != 0 {
		t.Fatalf("%+v", b.Running)
	}
}

func TestTrackerNoEventsNoBatch(t *testing.T) {
	t.Parallel()
	if fed(1, "not json", `{"Action":"start","Package":"p"}`).batch("go test", 0, 0, 0) != nil {
		t.Fatal("want nil before any test event")
	}
}

func TestTrackerQuietBatchesSkippedUntilHeartbeat(t *testing.T) {
	t.Parallel()
	now := base
	tr := newTracker(func() time.Time { return now })
	tr.feed([]byte(ev(0, "run", "p", "T", "")))
	if tr.batch("go test", 0, 0, 0) == nil {
		t.Fatal("first batch")
	}
	now = now.Add(2 * time.Second)
	if tr.batch("go test", 0, 0, 0) != nil {
		t.Fatal("unchanged set must not resend")
	}
	now = now.Add(heartbeatEvery)
	if b := tr.batch("go test", 0, 0, 0); b == nil || b.Seq != 2 {
		t.Fatalf("heartbeat %+v", b)
	}
	tr.feed([]byte(ev(13, "run", "p", "U", "")))
	if tr.batch("go test", 0, 0, 0) == nil {
		t.Fatal("new running test must send")
	}
}

func TestTrackerBatchCapDropsOldestPassesFirstAndCountsThem(t *testing.T) {
	t.Parallel()
	var lines []string
	lines = append(lines, ev(0, "fail", "p", "TestBad", `,"Elapsed":1`))
	for i := 0; i < 700; i++ {
		lines = append(lines, ev(0, "pass", "p", fmt.Sprintf("T%d", i), `,"Elapsed":0.1`))
	}
	b := fed(1, lines...).batch("go test", 0, 0, 0)
	if len(b.Finished) != model.MaxBatchResults || b.Dropped != 201 {
		t.Fatalf("len %d dropped %d", len(b.Finished), b.Dropped)
	}
	if b.Finished[0].Name != "TestBad" {
		t.Fatalf("failure must survive: %+v", b.Finished[0])
	}
	if b.Finished[1].Name != "T201" {
		t.Fatalf("oldest passes dropped first: %+v", b.Finished[1])
	}
}

func TestTrackerOutputBudgetDropsOldestOutputFirst(t *testing.T) {
	t.Parallel()
	var lines []string
	for i := 0; i < 400; i++ {
		name := fmt.Sprintf("T%d", i)
		lines = append(lines, ev(0, "run", "p", name, ""), out(0, "p", name, strings.Repeat("y", 380)), ev(0, "fail", "p", name, `,"Elapsed":1`))
	}
	b := fed(1, lines...).batch("go test", 0, 0, 0)
	total, first := 0, -1
	for i, f := range b.Finished {
		for _, l := range f.Output {
			total += len(l)
		}
		if first < 0 && f.Output != nil {
			first = i
		}
	}
	if total > model.MaxBatchOutput || first <= 0 || b.Finished[len(b.Finished)-1].Output == nil {
		t.Fatalf("total %d firstWithOutput %d", total, first)
	}
}

func TestTrackerJobCapKeepsOnlyFailuresAndSlowTests(t *testing.T) {
	t.Parallel()
	tr := fed(1)
	tr.sent = model.MaxJobResultsSent
	for _, l := range []string{
		ev(0, "pass", "p", "Fast", `,"Elapsed":0.1`),
		ev(0, "pass", "p", "Slow", `,"Elapsed":2`),
		ev(0, "fail", "p", "Bad", `,"Elapsed":0.1`),
	} {
		tr.feed([]byte(l))
	}
	b := tr.batch("go test", 0, 0, 0)
	if len(b.Finished) != 2 || b.Dropped != 1 {
		t.Fatalf("%+v", b)
	}
}

func TestTrackerRunningCapCountsMore(t *testing.T) {
	t.Parallel()
	var lines []string
	for i := 0; i < 250; i++ {
		lines = append(lines, ev(float64(i)/10, "run", "p", fmt.Sprintf("T%03d", i), ""))
	}
	b := fed(30, lines...).batch("go test", 0, 0, 0)
	if len(b.Running) != model.MaxLiveRunning || b.RunningMore != 50 {
		t.Fatalf("%d more %d", len(b.Running), b.RunningMore)
	}
	if b.Running[0].Name != "T000" {
		t.Fatalf("longest first: %+v", b.Running[0])
	}
}

func TestTailerTestsFromGoJSONAndVTC(t *testing.T) {
	t.Parallel()
	for _, format := range []string{FormatGoJSON, FormatVTC} {
		path := t.TempDir() + "/out.json"
		write(t, path, ev(0, "run", "a", "TestOne", "")+"\n"+ev(1, "pass", "a", "TestOne", `,"Elapsed":1`)+"\n"+ev(1, "run", "a", "TestTwo", "")+"\n")
		tl := NewTailer(Options{Path: path, Format: format, Total: 4, Now: func() time.Time { return base.Add(3 * time.Second) }})
		tl.Poll()
		b := tl.Tests()
		if b == nil || b.Done != 1 || b.Total != 4 || len(b.Running) != 1 || b.Running[0].Name != "TestTwo" || b.Running[0].ElapsedS != 2 || len(b.Finished) != 1 {
			t.Fatalf("%s: %+v", format, b)
		}
	}
}

func TestTailerTestsFromJUnit(t *testing.T) {
	t.Parallel()
	path := t.TempDir() + "/r.xml"
	write(t, path, `<testsuite><testcase classname="pkg.A" name="does it" time="0.5"/><testcase classname="pkg.A" name="bad" time="1.5"><failure/></testcase></testsuite>`)
	tl := NewTailer(Options{Path: path, Format: FormatJUnit})
	tl.Poll()
	b := tl.Tests()
	if b == nil || len(b.Finished) != 2 || b.Finished[0].Pkg != "pkg.A" || b.Finished[0].Name != "does it" || b.Finished[1].Outcome != "fail" {
		t.Fatalf("%+v", b)
	}
}
