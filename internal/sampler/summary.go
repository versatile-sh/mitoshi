package sampler

import (
	"fmt"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Footprint is the runner usage of one job reduced to the numbers the step summary shows; unavailable values are -1.
type Footprint struct {
	Samples                     int
	Duration                    time.Duration
	Cores                       int
	CPUAvg, CPUPeak             float64
	IOWaitPeak, StealPeak       float64
	LoadPeak                    float64
	MemTotal, MemPeak           uint64
	SwapPeak                    uint64
	DiskReadAvg, DiskReadPeak   float64
	DiskWriteAvg, DiskWritePeak float64
	NetRxAvg, NetRxPeak         float64
	NetTxAvg, NetTxPeak         float64
	PSIPeak                     float64
	OOMKills                    int
	DiskFreeMin                 uint64
	Test                        *model.TestProgress
	Overhead                    *model.Overhead
}

type acc struct {
	sum, peak float64
	n         int
}

func (a *acc) add(v float64) {
	if v < 0 {
		return
	}
	a.sum += v
	a.n++
	a.peak = max(a.peak, v)
}

func (a *acc) avg() float64 {
	if a.n == 0 {
		return na
	}
	return a.sum / float64(a.n)
}

func (a *acc) top() float64 {
	if a.n == 0 {
		return na
	}
	return a.peak
}

// Summarize reduces samples to a Footprint.
func Summarize(samples []model.Sample) Footprint {
	f := Footprint{Samples: len(samples)}
	if len(samples) == 0 {
		return f
	}
	f.Duration = samples[len(samples)-1].T.Sub(samples[0].T)
	var cpu, iow, steal, load, dr, dw, rx, tx, psi acc
	f.DiskFreeMin = ^uint64(0)
	for _, s := range samples {
		f.Cores = max(f.Cores, s.Cores)
		f.MemTotal = max(f.MemTotal, s.MemTotal)
		f.MemPeak = max(f.MemPeak, s.MemUsed)
		f.SwapPeak = max(f.SwapPeak, s.SwapUsed)
		f.OOMKills = max(f.OOMKills, s.OOMKills)
		if s.DiskFree > 0 {
			f.DiskFreeMin = min(f.DiskFreeMin, s.DiskFree)
		}
		cpu.add(s.CPUPct)
		iow.add(s.CPUIOWait)
		steal.add(s.CPUSteal)
		load.add(s.Load1)
		dr.add(s.DiskReadBps)
		dw.add(s.DiskWriteBps)
		rx.add(s.NetRxBps)
		tx.add(s.NetTxBps)
		psi.add(max(s.PSICPU, s.PSIMemory, s.PSIIO))
		if s.Progress != nil {
			f.Test = s.Progress
		}
		if s.Overhead != nil {
			f.Overhead = s.Overhead
		}
	}
	if f.DiskFreeMin == ^uint64(0) {
		f.DiskFreeMin = 0
	}
	f.CPUAvg, f.CPUPeak = cpu.avg(), cpu.top()
	f.IOWaitPeak, f.StealPeak, f.LoadPeak, f.PSIPeak = iow.top(), steal.top(), load.top(), psi.top()
	f.DiskReadAvg, f.DiskReadPeak, f.DiskWriteAvg, f.DiskWritePeak = dr.avg(), dr.top(), dw.avg(), dw.top()
	f.NetRxAvg, f.NetRxPeak, f.NetTxAvg, f.NetTxPeak = rx.avg(), rx.top(), tx.avg(), tx.top()
	return f
}

func humanBytes(b uint64) string {
	const unit = 1024.0
	v := float64(b)
	for _, s := range []string{"B", "KiB", "MiB", "GiB"} {
		if v < unit {
			return fmt.Sprintf("%.0f %s", v, s)
		}
		v /= unit
	}
	return fmt.Sprintf("%.1f TiB", v)
}

func pctCell(v float64) string {
	if v < 0 {
		return "n/a"
	}
	return fmt.Sprintf("%.0f%%", v)
}

func rateCell(v float64) string {
	if v < 0 {
		return "n/a"
	}
	return humanBytes(uint64(v)) + "/s"
}

// Markdown renders f as the table appended to the step summary.
func (f Footprint) Markdown(job string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### Runner footprint: %s\n\n", job)
	if f.Samples == 0 {
		b.WriteString("No samples were collected.\n")
		return b.String()
	}
	fmt.Fprintf(&b, "%d samples over %s on %d cores.\n\n", f.Samples, f.Duration.Round(time.Second), f.Cores)
	b.WriteString("| Metric | Average | Peak |\n| --- | --- | --- |\n")
	fmt.Fprintf(&b, "| CPU | %s | %s |\n", pctCell(f.CPUAvg), pctCell(f.CPUPeak))
	fmt.Fprintf(&b, "| CPU iowait | | %s |\n", pctCell(f.IOWaitPeak))
	fmt.Fprintf(&b, "| CPU steal | | %s |\n", pctCell(f.StealPeak))
	fmt.Fprintf(&b, "| Memory | | %s of %s |\n", humanBytes(f.MemPeak), humanBytes(f.MemTotal))
	fmt.Fprintf(&b, "| Disk read | %s | %s |\n", rateCell(f.DiskReadAvg), rateCell(f.DiskReadPeak))
	fmt.Fprintf(&b, "| Disk write | %s | %s |\n", rateCell(f.DiskWriteAvg), rateCell(f.DiskWritePeak))
	fmt.Fprintf(&b, "| Network in | %s | %s |\n", rateCell(f.NetRxAvg), rateCell(f.NetRxPeak))
	fmt.Fprintf(&b, "| Network out | %s | %s |\n", rateCell(f.NetTxAvg), rateCell(f.NetTxPeak))
	fmt.Fprintf(&b, "| Pressure (some avg10) | | %s |\n", pctCell(f.PSIPeak))
	if f.DiskFreeMin > 0 {
		fmt.Fprintf(&b, "| Disk free (lowest) | | %s |\n", humanBytes(f.DiskFreeMin))
	}
	if o := f.Overhead; o != nil {
		fmt.Fprintf(&b, "| Sampler overhead | %.1f CPU s | peak %s |\n", o.CPUS, humanBytes(o.RSSPeak))
	}
	if f.OOMKills > 0 {
		fmt.Fprintf(&b, "| OOM kills | | %d |\n", f.OOMKills)
	}
	if f.Test != nil {
		what := "Tests"
		if model.CountsSpecs(f.Test.Runner) {
			what = "Specs"
		}
		fmt.Fprintf(&b, "\n%s (%s): %d done of %d, %d failed.\n", what, f.Test.Runner, f.Test.Done, f.Test.Total, f.Test.Failed)
	}
	return b.String()
}
