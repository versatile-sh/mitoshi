package progress

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func fixtureText(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "junit", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTailerAutoDetectsEveryFormat(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, file, runner string
		done, failed       int
		minTotal           int
	}{
		{"trx", "sample.trx", "dotnet test", 4, 2, 4},
		{"jest", "jest.json", "jest", 4, 1, 4},
		{"vitest", "vitest.json", "jest", 2, 0, 2},
		{"tap", "tap14.tap", "tap", 4, 1, 4},
		{"libtest", "libtest.jsonl", "cargo test", 4, 1, 4},
		{"nextest junit", "nextest.xml", "junit", 4, 1, 4},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "out")
			write(t, path, fixtureText(t, tc.file))
			tl := NewTailer(Options{Path: path})
			p := tl.Poll()
			if p == nil {
				t.Fatal("no progress")
			}
			tl.Poll()
			p = tl.Poll()
			if p == nil || p.Runner != tc.runner || p.Done != tc.done || p.Failed != tc.failed || p.Total < tc.minTotal {
				t.Fatalf("%+v", p)
			}
			b := tl.Tests()
			if b == nil || len(b.Finished) == 0 || b.Runner != tc.runner {
				t.Fatalf("%+v", b)
			}
			fails := 0
			for _, r := range b.Finished {
				if r.Outcome == model.OutcomeFail {
					fails++
				}
			}
			if fails == 0 && tc.failed > 0 {
				t.Fatalf("no failed result in %+v", b.Finished)
			}
		})
	}
}

func TestTailerExplicitFormatsMatchAuto(t *testing.T) {
	t.Parallel()
	for format, file := range map[string]string{FormatTRX: "sample.trx", FormatJest: "jest.json", FormatTAP: "tap14.tap", FormatLibtest: "libtest.jsonl"} {
		path := filepath.Join(t.TempDir(), "out")
		write(t, path, fixtureText(t, file))
		tl := NewTailer(Options{Path: path, Format: format})
		tl.Poll()
		tl.Poll()
		if p := tl.Poll(); p == nil || p.Done == 0 {
			t.Fatalf("%s: %+v", format, p)
		}
	}
}

func TestTailerLibtestLiveRunningAndPartialLine(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "out")
	lines := strings.Split(strings.TrimSpace(fixtureText(t, "libtest.jsonl")), "\n")
	write(t, path, lines[0]+"\n"+lines[1]+"\n"+lines[2]+"\n"+lines[5][:30])
	now := newClock()
	tl := NewTailer(Options{Path: path, Now: now.now})
	tl.Poll()
	now.add(3)
	tl.Poll()
	b := tl.Tests()
	if b == nil || len(b.Running) != 2 || len(b.Finished) != 0 || b.Total != 4 || b.Done != 0 {
		t.Fatalf("%+v", b)
	}
	appendTo(t, path, lines[5][30:]+"\n"+lines[6]+"\n")
	now.add(1)
	tl.Poll()
	b = tl.Tests()
	if b == nil || len(b.Running) != 0 || len(b.Finished) != 2 || b.Done != 2 || b.Failed != 1 {
		t.Fatalf("%+v", b)
	}
	if f := b.Finished[1]; f.Outcome != model.OutcomeFail || f.Name != "rejects_empty" || f.Pkg != "parser::tests" || len(f.Output) == 0 {
		t.Fatalf("%+v", f)
	}
}

func TestTailerTAPPartialLineAndIdleFlush(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "out")
	write(t, path, "TAP version 14\n1..2\nok 1 - fi")
	tl := NewTailer(Options{Path: path})
	if p := tl.Poll(); p == nil || p.Runner != "tap" || p.Done != 0 || p.Total != 2 {
		t.Fatalf("%+v", p)
	}
	appendTo(t, path, "rst\n  ---\n  duration_ms: 7\n  ...\nnot ok 2 - second\n")
	p := tl.Poll()
	if p == nil || p.Done != 1 || p.Failed != 0 {
		t.Fatalf("second test must wait for its diagnostics: %+v", p)
	}
	p = tl.Poll()
	if p == nil || p.Done != 2 || p.Failed != 1 {
		t.Fatalf("idle poll flushes the waiting test: %+v", p)
	}
	b := tl.Tests()
	if b == nil || len(b.Finished) != 2 || b.Finished[0].Name != "first" || b.Finished[0].DurationS != 0.007 {
		t.Fatalf("%+v", b)
	}
	if len(p.Tasks) != 1 || p.Tasks[0].Name != "second" {
		t.Fatalf("tasks %+v", p.Tasks)
	}
}

func TestTailerTruncatedFileStartsOver(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "out")
	write(t, path, "TAP version 14\n1..3\nok 1 - a\nok 2 - b\nok 3 - c\n")
	tl := NewTailer(Options{Path: path})
	tl.Poll()
	tl.Poll()
	write(t, path, "TAP version 14\n1..1\nok 1 - z\n")
	tl.Poll()
	if p := tl.Poll(); p == nil || p.Done != 1 || p.Total != 1 {
		t.Fatalf("%+v", p)
	}
}

func TestTailerGarbageAndUnknownFormatDoNotPanic(t *testing.T) {
	t.Parallel()
	inputs := []string{
		"", "\x00\x01\x02\n", "hello\nworld\n", "{", "{\"type\":", "{ \"type\": \"test\", \"event\": \"ok\" }\n",
		"<TestRun", "{\"testResults\":", "TAP version 13\nok\nnot ok\n---\n...\n", strings.Repeat("x", 70<<10),
	}
	for _, format := range []string{"", FormatAuto, "bogus", FormatTAP, FormatLibtest, FormatTRX, FormatJest, FormatJUnit, FormatGoJSON} {
		for i, in := range inputs {
			path := filepath.Join(t.TempDir(), "out")
			write(t, path, in)
			tl := NewTailer(Options{Path: path, Format: format})
			for range 3 {
				tl.Poll()
				tl.Tests()
			}
			_ = i
		}
	}
}

func TestDetectUndecidedJSONWaitsForMoreBytes(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "out")
	write(t, path, `{ "type": "suite", "ev`)
	tl := NewTailer(Options{Path: path})
	tl.Poll()
	appendTo(t, path, `ent": "started", "test_count": 3 }`+"\n")
	if p := tl.Poll(); p == nil || p.Runner != "cargo test" || p.Total != 3 {
		t.Fatalf("%+v", p)
	}
}

type fakeClock struct{ at time.Time }

func newClock() *fakeClock { return &fakeClock{at: base} }

func (c *fakeClock) now() time.Time { return c.at }

func (c *fakeClock) add(s int) { c.at = c.at.Add(time.Duration(s) * time.Second) }
