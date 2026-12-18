// Command overhead-workload runs one fixed CPU-bound workload several times and writes the wall time of every run as JSON.
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

const blockSize = 64 << 10

type measurement struct {
	Mode     string  `json:"mode"`
	Cores    int     `json:"cores"`
	CPUModel string  `json:"cpu_model"`
	Iters    int     `json:"iters"`
	WallMS   []int64 `json:"wall_ms"`
}

func work(workers, iters int) [sha256.Size]byte {
	var wg sync.WaitGroup
	sums := make([][sha256.Size]byte, workers)
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, blockSize)
			for i := range buf {
				buf[i] = byte(i + w)
			}
			var sum [sha256.Size]byte
			for range iters {
				sum = sha256.Sum256(buf)
				copy(buf, sum[:])
			}
			sums[w] = sum
		}()
	}
	wg.Wait()
	var all [sha256.Size]byte
	for _, s := range sums {
		for i := range all {
			all[i] ^= s[i]
		}
	}
	return all
}

func cpuModel(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), ":"); ok && strings.TrimSpace(k) == "model name" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func measure(mode string, runs, iters int, now func() time.Time, run func()) measurement {
	m := measurement{Mode: mode, Cores: runtime.NumCPU(), CPUModel: cpuModel("/proc/cpuinfo"), Iters: iters}
	for range runs {
		start := now()
		run()
		m.WallMS = append(m.WallMS, now().Sub(start).Milliseconds())
	}
	return m
}

func main() {
	mode := flag.String("mode", "", "label of the measurement: bare or sampled")
	runs := flag.Int("runs", 5, "number of timed runs")
	iters := flag.Int("iters", 120000, "hash iterations per worker in every run")
	out := flag.String("out", "", "file the JSON result is written to")
	flag.Parse()
	if *mode == "" || *out == "" || *runs <= 0 || *iters <= 0 {
		fmt.Fprintln(os.Stderr, "overhead-workload: -mode, -out, a positive -runs and a positive -iters are required")
		os.Exit(2)
	}
	workers := runtime.NumCPU()
	m := measure(*mode, *runs, *iters, time.Now, func() { work(workers, *iters) })
	b, err := json.Marshal(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "overhead-workload:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, append(b, '\n'), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "overhead-workload:", err)
		os.Exit(1)
	}
	for i, ms := range m.WallMS {
		fmt.Printf("run %d: %d ms\n", i+1, ms)
	}
}
