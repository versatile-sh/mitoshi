//go:build darwin

package sampler

import (
	"bytes"
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

type darwinCollector struct {
	workspace string
	cores     int
	memTotal  uint64
	cpuModel  string
	prevAt    time.Time
	prevRx    uint64
	prevTx    uint64
	have      bool
	first     bool
}

func run(name string, args ...string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return nil
	}
	return out
}

func newCollector(workspace string) Collector {
	c := &darwinCollector{workspace: workspace, first: true}
	f := strings.Fields(string(run("sysctl", "-n", "hw.ncpu", "hw.memsize")))
	if len(f) == 2 {
		c.cores, _ = strconv.Atoi(f[0])
		c.memTotal, _ = strconv.ParseUint(f[1], 10, 64)
	}
	c.cpuModel = strings.TrimSpace(string(run("sysctl", "-n", "machdep.cpu.brand_string")))
	return c
}

func (c *darwinCollector) Close() error { return nil }

func (c *darwinCollector) Collect(now time.Time) model.Sample {
	s := unavailable()
	s.T = now
	s.Cores = c.cores
	s.MemTotal = c.memTotal
	if b := run("sysctl", "-n", "vm.loadavg"); b != nil {
		s.Load1 = parseSysctlLoad(bytes.NewReader(b))
	}
	if b := run("vm_stat"); b != nil {
		v := parseVMStat(bytes.NewReader(b))
		s.MemAvailable = v.availableBytes()
		if c.memTotal > s.MemAvailable {
			s.MemUsed = c.memTotal - s.MemAvailable
		}
	}
	if b := run("ps", "-A", "-o", "%cpu=,rss=,comm="); b != nil {
		procs := parsePS(bytes.NewReader(b))
		sum := 0.0
		for _, p := range procs {
			sum += p.CPUPct
		}
		if c.cores > 0 {
			s.CPUPct = pct(sum, float64(c.cores)*100)
		}
		s.Top = topProcs(procs, 5)
	}
	if b := run("netstat", "-ib"); b != nil {
		rx, tx := parseNetstat(bytes.NewReader(b))
		if c.have {
			dt := now.Sub(c.prevAt).Seconds()
			s.NetRxBps, s.NetTxBps = rate(rx, c.prevRx, dt), rate(tx, c.prevTx, dt)
		}
		c.prevRx, c.prevTx = rx, tx
	}
	s.DiskFree = freeBytes(c.workspace)
	if c.first {
		s.CPUModel = c.cpuModel
		c.first = false
	}
	c.prevAt, c.have = now, true
	return s
}
