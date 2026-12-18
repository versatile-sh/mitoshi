package sampler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

func TestSummarizeAndMarkdown(t *testing.T) {
	t.Parallel()
	in := []model.Sample{mk(0, -1, 1<<30), mk(1, 40, 2<<30), mk(2, 80, 3<<30)}
	in[1].NetRxBps = 1 << 20
	in[2].Progress = &model.TestProgress{Runner: "go test", Done: 3, Total: 10, Failed: 1}
	f := Summarize(in)
	if f.Samples != 3 || f.CPUAvg != 60 || f.CPUPeak != 80 || f.MemPeak != 3<<30 || f.Duration.Seconds() != 4 {
		t.Fatalf("got %+v", f)
	}
	if f.DiskReadAvg != na || f.NetRxPeak != 1<<20 {
		t.Fatalf("unavailable handling: %+v", f)
	}
	md := f.Markdown("build")
	for _, want := range []string{"### Runner footprint: build", "| CPU | 60% | 80% |", "3 GiB of 16 GiB", "| Disk read | n/a | n/a |", "3 done of 10, 1 failed"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
}

func TestSummarizeEmpty(t *testing.T) {
	t.Parallel()
	if md := Summarize(nil).Markdown("j"); !strings.Contains(md, "No samples") {
		t.Fatal(md)
	}
}

func TestWriteStepSummaryAppends(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	samples := filepath.Join(dir, "s.ndjson")
	text, err := os.Create(samples)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range ramp(3) {
		b, _ := jsonLine(s)
		text.Write(b)
	}
	text.Close()
	sum := filepath.Join(dir, "summary.md")
	if err := os.WriteFile(sum, []byte("existing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeStepSummary(samples, sum, "unit"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(sum)
	if !strings.HasPrefix(string(got), "existing\n") || !strings.Contains(string(got), "Runner footprint: unit") {
		t.Fatalf("got %q", got)
	}
	if err := writeStepSummary(samples, "", "unit"); err != nil {
		t.Fatal("no summary path must be a no-op")
	}
}

func TestHumanBytes(t *testing.T) {
	t.Parallel()
	for in, want := range map[uint64]string{512: "512 B", 2048: "2 KiB", 5 << 20: "5 MiB", 3 << 30: "3 GiB"} {
		if got := humanBytes(in); got != want {
			t.Errorf("humanBytes(%d) = %q", in, got)
		}
	}
}

func TestSummarizeCarriesSamplerOverhead(t *testing.T) {
	t.Parallel()
	in := []model.Sample{mk(0, 10, 1<<30), mk(1, 20, 1<<30)}
	in[0].Overhead = &model.Overhead{CPUS: 0.1, RSSPeak: 10 << 20}
	in[1].Overhead = &model.Overhead{CPUS: 0.4, RSSPeak: 18 << 20}
	f := Summarize(in)
	if f.Overhead == nil || f.Overhead.CPUS != 0.4 || f.Overhead.RSSPeak != 18<<20 {
		t.Fatalf("overhead = %+v", f.Overhead)
	}
	if md := f.Markdown("j"); !strings.Contains(md, "| Sampler overhead | 0.4 CPU s | peak 18 MiB |") {
		t.Fatalf("markdown:\n%s", md)
	}
	if md := Summarize(in[:0]).Markdown("j"); strings.Contains(md, "overhead") {
		t.Fatal(md)
	}
}
