package main

import (
	"bytes"
	"math"
	"strings"
	"testing"
)

func TestSummarizeOddAndEven(t *testing.T) {
	t.Parallel()
	odd := summarize([]int64{100, 300, 200})
	if odd.Median != 200 || odd.Mean != 200 || odd.N != 3 {
		t.Fatalf("odd = %+v", odd)
	}
	even := summarize([]int64{100, 200, 300, 400})
	if even.Median != 250 {
		t.Fatalf("even median = %v", even.Median)
	}
	if math.Abs(odd.Stddev-100) > 1e-9 {
		t.Fatalf("stddev = %v", odd.Stddev)
	}
	if got := summarize(nil); got.N != 0 || got.Median != 0 {
		t.Fatalf("empty = %+v", got)
	}
}

func TestReadSelfCostTakesTheLastOverhead(t *testing.T) {
	t.Parallel()
	in := `{"seq":1,"overhead":{"cpu_s":0.1,"rss_peak":1000}}
{"seq":2}
not json
{"seq":3,"overhead":{"cpu_s":0.4,"rss_peak":2048}}
`
	c, err := readSelfCost(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if c.CPUS != 0.4 || c.RSSPeak != 2048 || c.Samples != 3 {
		t.Fatalf("cost = %+v", c)
	}
}

func TestCompareAndWrite(t *testing.T) {
	t.Parallel()
	bare := measurement{Mode: "bare", CPUModel: "X", WallMS: []int64{1000, 1000, 1000, 1000, 1000}}
	sampled := measurement{Mode: "sampled", CPUModel: "X", WallMS: []int64{1020, 1020, 1020, 1020, 1020}}
	self := selfCost{CPUS: 1.02, RSSPeak: 8 << 20, Samples: 50}
	o := compare(bare, sampled, self)
	if o.deltaMS != 20 || math.Abs(o.deltaPct-2) > 1e-9 || !o.sameCPU || math.Abs(o.selfCPUPctOfSampled-20) > 1e-9 {
		t.Fatalf("outcome = %+v", o)
	}
	var buf bytes.Buffer
	write(&buf, bare, sampled, o, self)
	for _, want := range []string{"+20 ms (+2.00%)", "8.0 MiB", "1.02 s over 50 samples"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, buf.String())
		}
	}
	sampled.CPUModel = "Y"
	buf.Reset()
	write(&buf, bare, sampled, compare(bare, sampled, self), self)
	if !strings.Contains(buf.String(), "different CPU models") {
		t.Error("a CPU model mismatch must warn")
	}
}
