package detect

import (
	"sort"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const minHotRun = 2

// OrderedSamples returns a copy of s sorted by time, then sequence number.
func OrderedSamples(s []model.Sample) []model.Sample {
	c := append([]model.Sample(nil), s...)
	sort.SliceStable(c, func(i, j int) bool {
		if c[i].T.Equal(c[j].T) {
			return c[i].Seq < c[j].Seq
		}
		return c[i].T.Before(c[j].T)
	})
	return c
}

// SamplesIn returns the samples of an ordered slice inside [from, to); a zero bound is open.
func SamplesIn(all []model.Sample, from, to time.Time) []model.Sample {
	var out []model.Sample
	for _, s := range all {
		if !from.IsZero() && s.T.Before(from) {
			continue
		}
		if !to.IsZero() && !s.T.Before(to) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// StepWindow is the time span of a step, ending at now while it runs; ok is false before it starts.
func StepWindow(st model.Step, now time.Time) (from, to time.Time, ok bool) {
	if st.StartedAt == nil {
		return time.Time{}, time.Time{}, false
	}
	to = now
	if st.CompletedAt != nil {
		to = *st.CompletedAt
	}
	return *st.StartedAt, to, true
}

func memRatio(s model.Sample) float64 {
	if s.MemTotal == 0 {
		return -1
	}
	return float64(s.MemUsed) / float64(s.MemTotal)
}

func cpuHot(s model.Sample) bool { return s.CPUPct >= 90 || s.PSICPU >= 20 }

func memHot(s model.Sample) bool { return memRatio(s) >= 0.9 || s.PSIMemory >= 10 }

func ioHot(s model.Sample) bool { return s.CPUIOWait >= 20 || s.PSIIO >= 20 }

func longestRun(win []model.Sample, hot func(model.Sample) bool) int {
	n, _ := longestStretch(win, hot)
	return n
}

func longestStretch(win []model.Sample, hot func(model.Sample) bool) (samples int, seconds float64) {
	first := 0
	for i, s := range win {
		if !hot(s) {
			first = i + 1
			continue
		}
		if n := i - first + 1; n > samples {
			samples, seconds = n, s.T.Sub(win[first].T).Seconds()*float64(n)/float64(max(n-1, 1))
		}
	}
	return samples, seconds
}

func oomDelta(all []model.Sample, from, to time.Time) int {
	prior, peak := 0, 0
	for _, s := range all {
		switch {
		case !from.IsZero() && s.T.Before(from):
			prior = s.OOMKills
		case !to.IsZero() && !s.T.Before(to):
		default:
			if s.OOMKills > peak {
				peak = s.OOMKills
			}
		}
	}
	if peak > prior {
		return peak - prior
	}
	return 0
}

// Saturation labels a window of ordered samples: memory (OOM kill, or memory >= 90% or psi_memory >= 10 in 2 consecutive samples),
// else cpu (cpu >= 90% or psi_cpu >= 20), else io (iowait >= 20% or psi_io >= 20), else empty.
func Saturation(all []model.Sample, from, to time.Time) string {
	win := SamplesIn(all, from, to)
	switch {
	case oomDelta(all, from, to) > 0 || longestRun(win, memHot) >= minHotRun:
		return "memory"
	case longestRun(win, cpuHot) >= minHotRun:
		return "cpu"
	case longestRun(win, ioHot) >= minHotRun:
		return "io"
	}
	return ""
}

// WindowFootprint summarizes the ordered samples inside [from, to); nil when there are none.
func WindowFootprint(all []model.Sample, from, to time.Time) *model.Footprint {
	win := SamplesIn(all, from, to)
	if len(win) == 0 {
		return nil
	}
	fp := &model.Footprint{Samples: len(win)}
	var cpus []float64
	var iow []float64
	for i, s := range win {
		if s.CPUPct >= 0 {
			cpus = append(cpus, s.CPUPct)
		}
		if s.CPUIOWait >= 0 {
			iow = append(iow, s.CPUIOWait)
		}
		if s.MemUsed > fp.MemPeak {
			fp.MemPeak = s.MemUsed
		}
		if r := memRatio(s) * 100; r > fp.MemPeakPct {
			fp.MemPeakPct = r
		}
		fp.PSICPUMax = maxF(fp.PSICPUMax, s.PSICPU)
		fp.PSIMemMax = maxF(fp.PSIMemMax, s.PSIMemory)
		fp.PSIIOMax = maxF(fp.PSIIOMax, s.PSIIO)
		if i > 0 {
			dt := s.T.Sub(win[i-1].T).Seconds()
			if s.DiskReadBps > 0 {
				fp.ReadBytes += s.DiskReadBps * dt
			}
			if s.DiskWriteBps > 0 {
				fp.WriteBytes += s.DiskWriteBps * dt
			}
		}
	}
	fp.CPUAvg = mean(cpus)
	fp.IOWaitAvg = mean(iow)
	sort.Float64s(cpus)
	fp.CPUP95 = Percentile(cpus, 95)
	fp.Saturation = Saturation(all, from, to)
	return fp
}

func maxF(a, b float64) float64 {
	if b > a {
		return b
	}
	return a
}

func hasSamples(m map[int64][]model.Sample) bool {
	for _, s := range m {
		if len(s) > 0 {
			return true
		}
	}
	return false
}
