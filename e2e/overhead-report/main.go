// Command overhead-report compares two overhead-workload results and the sampler self overhead and prints a Markdown table.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
)

type measurement struct {
	Mode     string  `json:"mode"`
	Cores    int     `json:"cores"`
	CPUModel string  `json:"cpu_model"`
	WallMS   []int64 `json:"wall_ms"`
}

type selfCost struct {
	CPUS    float64
	RSSPeak uint64
	Samples int
}

type stats struct {
	N      int
	Mean   float64
	Median float64
	Stddev float64
}

func summarize(ms []int64) stats {
	s := stats{N: len(ms)}
	if len(ms) == 0 {
		return s
	}
	v := make([]float64, len(ms))
	for i, x := range ms {
		v[i] = float64(x)
		s.Mean += v[i]
	}
	s.Mean /= float64(len(v))
	slices.Sort(v)
	if len(v)%2 == 1 {
		s.Median = v[len(v)/2]
	} else {
		s.Median = (v[len(v)/2-1] + v[len(v)/2]) / 2
	}
	for _, x := range v {
		s.Stddev += (x - s.Mean) * (x - s.Mean)
	}
	if len(v) > 1 {
		s.Stddev = math.Sqrt(s.Stddev / float64(len(v)-1))
	}
	return s
}

func readMeasurement(path string) (measurement, error) {
	var m measurement
	b, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}
	if len(m.WallMS) == 0 {
		return m, fmt.Errorf("%s: no runs", path)
	}
	return m, nil
}

func readSelfCost(r io.Reader) (selfCost, error) {
	var c selfCost
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	for sc.Scan() {
		var s struct {
			Overhead *struct {
				CPUS    float64 `json:"cpu_s"`
				RSSPeak uint64  `json:"rss_peak"`
			} `json:"overhead"`
		}
		if json.Unmarshal(sc.Bytes(), &s) != nil {
			continue
		}
		c.Samples++
		if s.Overhead != nil {
			c.CPUS, c.RSSPeak = s.Overhead.CPUS, s.Overhead.RSSPeak
		}
	}
	return c, sc.Err()
}

type outcome struct {
	bare, sampled       stats
	deltaMS, deltaPct   float64
	selfCPUPctOfSampled float64
	sameCPU             bool
}

func compare(bare, sampled measurement, self selfCost) outcome {
	o := outcome{bare: summarize(bare.WallMS), sampled: summarize(sampled.WallMS), sameCPU: bare.CPUModel == sampled.CPUModel}
	o.deltaMS = o.sampled.Median - o.bare.Median
	if o.bare.Median > 0 {
		o.deltaPct = 100 * o.deltaMS / o.bare.Median
	}
	var wall float64
	for _, ms := range sampled.WallMS {
		wall += float64(ms)
	}
	if wall > 0 {
		o.selfCPUPctOfSampled = 100 * self.CPUS / (wall / 1000)
	}
	return o
}

func write(w io.Writer, bare, sampled measurement, o outcome, self selfCost) {
	fmt.Fprintln(w, "## Sampler overhead")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Mode | Runs | Median duration | Mean duration | Stddev | CPU |")
	fmt.Fprintln(w, "| --- | --- | --- | --- | --- | --- |")
	fmt.Fprintf(w, "| bare | %d | %.0f ms | %.0f ms | %.0f ms | %s |\n", o.bare.N, o.bare.Median, o.bare.Mean, o.bare.Stddev, bare.CPUModel)
	fmt.Fprintf(w, "| sampled | %d | %.0f ms | %.0f ms | %.0f ms | %s |\n", o.sampled.N, o.sampled.Median, o.sampled.Mean, o.sampled.Stddev, sampled.CPUModel)
	fmt.Fprintln(w)
	fmt.Fprintf(w, "- Difference in duration (median, sampled minus bare): %+.0f ms (%+.2f%%)\n", o.deltaMS, o.deltaPct)
	fmt.Fprintf(w, "- Sampler self CPU: %.2f s over %d samples (%.2f%% of the sampled duration)\n", self.CPUS, self.Samples, o.selfCPUPctOfSampled)
	fmt.Fprintf(w, "- Sampler peak RSS: %.1f MiB\n", float64(self.RSSPeak)/(1<<20))
	if !o.sameCPU {
		fmt.Fprintln(w, "- Warning: the two jobs ran on different CPU models, so the difference carries hardware noise; rerun until they match.")
	}
}

func main() {
	barePath := flag.String("bare", "", "overhead-workload result of the job without the sampler")
	sampledPath := flag.String("sampled", "", "overhead-workload result of the job with the sampler")
	samplesPath := flag.String("samples", "", "NDJSON samples file the sampler wrote in the sampled job")
	budget := flag.Float64("budget-pct", 0, "fail when the median duration grows by more than this percent (0 only reports)")
	flag.Parse()
	if *barePath == "" || *sampledPath == "" || *samplesPath == "" {
		fmt.Fprintln(os.Stderr, "overhead-report: -bare, -sampled and -samples are required")
		os.Exit(2)
	}
	bare, err := readMeasurement(*barePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "overhead-report:", err)
		os.Exit(1)
	}
	sampled, err := readMeasurement(*sampledPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "overhead-report:", err)
		os.Exit(1)
	}
	f, err := os.Open(*samplesPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "overhead-report:", err)
		os.Exit(1)
	}
	defer f.Close()
	self, err := readSelfCost(f)
	if err != nil || self.Samples == 0 {
		fmt.Fprintln(os.Stderr, "overhead-report: no samples in", *samplesPath)
		os.Exit(1)
	}
	o := compare(bare, sampled, self)
	write(os.Stdout, bare, sampled, o, self)
	if *budget > 0 && o.deltaPct > *budget {
		fmt.Fprintf(os.Stdout, "\nOver budget: %+.2f%% against %.2f%%\n", o.deltaPct, *budget)
		os.Exit(1)
	}
}
