package sampler

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/progress"
)

type fakeCollector struct {
	n         int
	closed    bool
	onCollect func(n int)
}

func (f *fakeCollector) Collect(now time.Time) model.Sample {
	f.n++
	if f.onCollect != nil {
		f.onCollect(f.n)
	}
	s := mk(f.n, float64(f.n*10), uint64(f.n)<<30)
	s.T = now
	s.JobID = 0
	s.Seq = 0
	return s
}

func (f *fakeCollector) Close() error { f.closed = true; return nil }

type recordRelay struct {
	pushed []model.Sample
	closed bool
}

func (r *recordRelay) Push(s model.Sample)   { r.pushed = append(r.pushed, s) }
func (r *recordRelay) Close(context.Context) { r.closed = true }

func newTestLoop(t *testing.T, dir string, col Collector, relay Relay) *loop {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, "out.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	w := bufio.NewWriter(f)
	l := &loop{col: col, file: f, w: w, relay: relay, jobID: 77, now: newClock().now, warn: &bytes.Buffer{}}
	l.enc = json.NewEncoder(w)
	return l
}

func TestLoopWritesOneLinePerTickAndStopsOnStopFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	stop := filepath.Join(dir, "stop")
	col, relay := &fakeCollector{onCollect: func(n int) {
		if n == 3 {
			os.WriteFile(stop, nil, 0o600)
		}
	}}, &recordRelay{}
	l := newTestLoop(t, dir, col, relay)
	l.stopFile = stop
	ticks := make(chan time.Time, 8)
	for i := 0; i < 5; i++ {
		ticks <- time.Time{}
	}
	l.run(context.Background(), ticks)
	l.finish(context.Background())
	f, err := os.Open(filepath.Join(dir, "out.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := ReadNDJSON(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("lines = %d", len(got))
	}
	for i, s := range got {
		if s.JobID != 77 || s.Seq != int64(i) {
			t.Fatalf("sample %d: job %d seq %d", i, s.JobID, s.Seq)
		}
	}
	if len(relay.pushed) != 4 || !relay.closed || !col.closed {
		t.Fatalf("relay pushed %d closed %v collector closed %v", len(relay.pushed), relay.closed, col.closed)
	}
}

func TestLoopStopsOnContextCancel(t *testing.T) {
	t.Parallel()
	l := newTestLoop(t, t.TempDir(), &fakeCollector{}, &recordRelay{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	l.run(ctx, make(chan time.Time))
	if l.seq != 1 {
		t.Fatalf("the first sample is always taken: seq = %d", l.seq)
	}
}

func TestLoopAttachesTestProgress(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.json")
	if err := os.WriteFile(path, []byte(`{"Action":"pass","Package":"p","Test":"TestA"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	relay := &recordRelay{}
	l := newTestLoop(t, dir, &fakeCollector{}, relay)
	l.tail = progress.NewTailer(progress.Options{Path: path, Total: 3})
	l.tick()
	p := relay.pushed[0].Progress
	if p == nil || p.Done != 1 || p.Total != 3 {
		t.Fatalf("progress = %+v", p)
	}
}

func TestLoopAttachesOverhead(t *testing.T) {
	t.Parallel()
	relay := &recordRelay{}
	l := newTestLoop(t, t.TempDir(), &fakeCollector{}, relay)
	l.self = func() *model.Overhead { return &model.Overhead{CPUS: 0.2, RSSPeak: 1 << 20} }
	l.tick()
	if o := relay.pushed[0].Overhead; o == nil || o.CPUS != 0.2 {
		t.Fatalf("overhead = %+v", o)
	}
}

func TestLoopStampsTheMarkedStepOnEverySample(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	mark := filepath.Join(dir, "step")
	rec := &recordRelay{}
	col := &fakeCollector{}
	l := newTestLoop(t, dir, col, rec)
	l.markFile = mark
	col.onCollect = func(n int) {
		if n == 2 {
			if err := writeMark(mark, "  Build\n"); err != nil {
				t.Fatal(err)
			}
		}
	}
	l.tick()
	l.tick()
	l.tick()
	if got := []string{rec.pushed[0].Step, rec.pushed[1].Step, rec.pushed[2].Step}; got[0] != "" || got[1] != "Build" || got[2] != "Build" {
		t.Fatalf("steps = %q", got)
	}
}

func TestMarkFlagWritesTheMarkerFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg, err := parseFlags([]string{"--mark", "Run tests"}, func(k string) string {
		if k == "RUNNER_TEMP" {
			return dir
		}
		return ""
	}, &bytes.Buffer{})
	if err != nil || cfg.mark != "Run tests" {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
	path := cfg.markFile(func(string) string { return dir })
	if err := writeMark(path, cfg.mark); err != nil {
		t.Fatal(err)
	}
	if got := readMark(path); got != "Run tests" {
		t.Fatalf("mark = %q", got)
	}
}
