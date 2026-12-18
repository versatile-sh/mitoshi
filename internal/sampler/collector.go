package sampler

import (
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

// Collector reads the runner once per call, filling the metric fields of a Sample and leaving JobID, Seq and Progress to the caller.
type Collector interface {
	Collect(now time.Time) model.Sample
	Close() error
}

const na = -1.0

func unavailable() model.Sample {
	return model.Sample{
		CPUPct: na, CPUUser: na, CPUSystem: na, CPUIOWait: na, CPUSteal: na, Load1: na,
		DiskReadBps: na, DiskWriteBps: na, NetRxBps: na, NetTxBps: na,
		PSICPU: na, PSIMemory: na, PSIIO: na, OOMKills: -1,
	}
}

func rate(cur, prev uint64, dt float64) float64 {
	if dt <= 0 || cur < prev {
		return na
	}
	return float64(cur-prev) / dt
}

func pct(part, total float64) float64 {
	if total <= 0 {
		return na
	}
	v := 100 * part / total
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
