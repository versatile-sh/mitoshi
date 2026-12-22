package tuning

import (
	"math"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/detect"
)

// MaxErrorPct is the most a model may miss the measured wall time by, in percent, before it is refused.
const MaxErrorPct = 10.0

// Check says how well a model explains the runs it was fitted on. ReplayPct is the median and WorstPct the largest miss when each run
// is replayed through the graph, TypicalPct how far the planned run is from the median one, and SpreadPct how much the runs differ among themselves.
type Check struct {
	Considered int     `json:"considered"`
	Runs       int     `json:"runs"`
	WallS      float64 `json:"wall_s"`
	ReplayPct  float64 `json:"replay_pct"`
	WorstPct   float64 `json:"worst_pct"`
	TypicalPct float64 `json:"typical_pct"`
	SpreadPct  float64 `json:"spread_pct"`
	ErrorPct   float64 `json:"error_pct"`
}

func (m Model) lagS(runs []seenRun) float64 {
	var lags []float64
	for _, r := range runs {
		for _, j := range m.Jobs {
			if len(j.Needs) == 0 {
				continue
			}
			ready := readyAt(m, j, r)
			for _, l := range j.Legs {
				lags = append(lags, math.Max(0, r.legs[l.Name].created-ready))
			}
		}
	}
	return detect.Median(lags)
}

func (m Model) replayed(r seenRun, lag float64) float64 {
	ends := map[string]float64{}
	wall := 0.0
	for _, j := range m.Jobs {
		ready := 0.0
		for _, n := range j.Needs {
			ready = math.Max(ready, ends[n]+lag)
		}
		for _, l := range j.Legs {
			seen := r.legs[l.Name]
			ends[j.ID] = math.Max(ends[j.ID], ready+seen.end-seen.created)
		}
		wall = math.Max(wall, ends[j.ID])
	}
	return r.hold + wall
}

func missPct(got, want float64) float64 {
	if want <= 0 {
		return 0
	}
	return 100 * math.Abs(got-want) / want
}

func replay(m Model, runs []seenRun) Check {
	lag := m.lagS(runs)
	misses, walls := make([]float64, len(runs)), make([]float64, len(runs))
	for i, r := range runs {
		misses[i] = missPct(m.replayed(r, lag), r.wall)
		walls[i] = r.wall
	}
	typical := detect.Median(walls)
	spread := make([]float64, len(runs))
	for i, w := range walls {
		spread[i] = missPct(w, typical)
	}
	c := Check{Runs: len(runs), WallS: typical, ReplayPct: detect.Median(misses), WorstPct: percentile(misses, 100), SpreadPct: detect.Median(spread)}
	c.TypicalPct = missPct(m.Plan(cost.Prices{}).WallS, typical)
	c.ErrorPct = math.Max(c.ReplayPct, c.TypicalPct)
	return c
}
