package sampler

import "github.com/versatile-sh/versatile-actions/internal/model"

const seriesCap = 4096

// Downsample shrinks samples to at most limit points, keeping in each time bucket the sample of peak CPU and the sample of peak memory.
func Downsample(samples []model.Sample, limit int) []model.Sample {
	if limit < 2 || len(samples) <= limit {
		return append([]model.Sample(nil), samples...)
	}
	buckets := limit / 2
	size := (len(samples) + buckets - 1) / buckets
	out := make([]model.Sample, 0, limit)
	for start := 0; start < len(samples); start += size {
		end := min(start+size, len(samples))
		hiCPU, hiMem := start, start
		for i := start + 1; i < end; i++ {
			if samples[i].CPUPct > samples[hiCPU].CPUPct {
				hiCPU = i
			}
			if samples[i].MemUsed > samples[hiMem].MemUsed {
				hiMem = i
			}
		}
		if hiCPU == hiMem {
			out = append(out, samples[hiCPU])
			continue
		}
		if hiCPU > hiMem {
			hiCPU, hiMem = hiMem, hiCPU
		}
		out = append(out, samples[hiCPU], samples[hiMem])
	}
	return out
}

// Series is a bounded in-memory sample history that compacts itself by peak-preserving downsampling.
type Series struct {
	items []model.Sample
	limit int
}

// NewSeries returns a Series holding at most limit samples before it compacts; limit below 8 means the default.
func NewSeries(limit int) *Series {
	if limit < 8 {
		limit = seriesCap
	}
	return &Series{limit: limit}
}

// Add appends s, compacting the history to half the capacity when it is full.
func (s *Series) Add(x model.Sample) {
	if len(s.items) >= s.limit {
		s.items = Downsample(s.items, s.limit/2)
	}
	s.items = append(s.items, x)
}

// Snapshot returns a copy of the history in time order.
func (s *Series) Snapshot() []model.Sample {
	return append([]model.Sample(nil), s.items...)
}
