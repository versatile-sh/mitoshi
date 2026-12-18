package sampler

import (
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

var epoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func mk(i int, cpu float64, mem uint64) model.Sample {
	s := unavailable()
	s.JobID = 7
	s.Seq = int64(i)
	s.T = epoch.Add(time.Duration(i) * 2 * time.Second)
	s.Cores = 4
	s.CPUPct = cpu
	s.MemTotal = 16 << 30
	s.MemUsed = mem
	s.Top = []model.Proc{{Name: "go", CPUPct: cpu, RSS: mem / 4}}
	return s
}

func ramp(n int) []model.Sample {
	out := make([]model.Sample, n)
	for i := range out {
		out[i] = mk(i, float64(i%50), uint64(1<<30)+uint64(i)*1024)
	}
	return out
}

func TestDownsampleKeepsPeaks(t *testing.T) {
	t.Parallel()
	in := ramp(1000)
	in[333].CPUPct = 99.5
	in[777].MemUsed = 15 << 30
	out := Downsample(in, 100)
	if len(out) > 100 {
		t.Fatalf("len = %d", len(out))
	}
	var cpu float64
	var mem uint64
	for i, s := range out {
		cpu = max(cpu, s.CPUPct)
		mem = max(mem, s.MemUsed)
		if i > 0 && !out[i].T.After(out[i-1].T) {
			t.Fatalf("not in time order at %d", i)
		}
	}
	if cpu != 99.5 || mem != 15<<30 {
		t.Fatalf("peaks lost: cpu %v mem %d", cpu, mem)
	}
}

func TestDownsampleSmallInputUntouched(t *testing.T) {
	t.Parallel()
	in := ramp(10)
	out := Downsample(in, 100)
	if len(out) != 10 {
		t.Fatalf("len = %d", len(out))
	}
	out[0].CPUPct = 1234
	if in[0].CPUPct == 1234 {
		t.Fatal("result aliases the input")
	}
}

func TestSeriesStaysBoundedAndKeepsPeak(t *testing.T) {
	t.Parallel()
	s := NewSeries(64)
	for i := 0; i < 5000; i++ {
		c := float64(i % 30)
		if i == 1234 {
			c = 97
		}
		s.Add(mk(i, c, uint64(i)))
	}
	snap := s.Snapshot()
	if len(snap) > 64 {
		t.Fatalf("len = %d", len(snap))
	}
	var peak float64
	for _, x := range snap {
		peak = max(peak, x.CPUPct)
	}
	if peak != 97 {
		t.Fatalf("peak = %v", peak)
	}
}

func TestEncodeTextRoundTripAndSizeCap(t *testing.T) {
	t.Parallel()
	in := ramp(3000)
	in[1500].CPUPct = 98.25
	text, err := EncodeText(in, 20000)
	if err != nil {
		t.Fatal(err)
	}
	if len(text) > 20000 {
		t.Fatalf("len = %d", len(text))
	}
	if !strings.HasPrefix(text, "<!-- va:samples ") || !strings.HasSuffix(text, " -->") {
		t.Fatalf("framing: %.40s", text)
	}
	out, err := DecodeText("Some intro\n\n" + text + "\n")
	if err != nil {
		t.Fatal(err)
	}
	var peak float64
	for _, s := range out {
		peak = max(peak, s.CPUPct)
	}
	if peak != 98.25 || len(out) == 0 || out[0].JobID != 7 {
		t.Fatalf("round trip: %d samples, peak %v", len(out), peak)
	}
}

func TestEncodeTextExactRoundTripWhenSmall(t *testing.T) {
	t.Parallel()
	in := ramp(5)
	text, err := EncodeText(in, 0)
	if err != nil {
		t.Fatal(err)
	}
	out, err := DecodeText(text)
	if err != nil || len(out) != 5 {
		t.Fatalf("got %d %v", len(out), err)
	}
	for i := range in {
		if out[i].Seq != in[i].Seq || out[i].MemUsed != in[i].MemUsed || !out[i].T.Equal(in[i].T) || out[i].Top[0].Name != "go" {
			t.Fatalf("sample %d differs: %+v", i, out[i])
		}
	}
}

func TestDecodeTextWithoutBlockIsEmpty(t *testing.T) {
	t.Parallel()
	out, err := DecodeText("nothing here")
	if err != nil || out != nil {
		t.Fatalf("got %v %v", out, err)
	}
	if _, err := DecodeText("<!-- va:samples AAAA"); err == nil {
		t.Fatal("unterminated block accepted")
	}
	if _, err := DecodeText("<!-- va:samples !!!! -->"); err == nil {
		t.Fatal("bad base64 accepted")
	}
}
