package cost

import (
	"math"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// LostPart is the money of one kind of loss, in how many jobs of how many runs, and its share of the total in basis points.
type LostPart struct {
	Runs     int   `json:"runs"`
	Jobs     int   `json:"jobs"`
	Micros   int64 `json:"cost_micros"`
	ShareBps int   `json:"share_bps"`
}

// Lost is the money that bought nothing. A job counts once: as done again, else as part of a cancelled run, else for the part of its last minute it did not use.
type Lost struct {
	Reruns    LostPart `json:"reruns"`
	Cancelled LostPart `json:"cancelled"`
	Rounding  LostPart `json:"rounding"`
	Micros    int64    `json:"cost_micros"`
	ShareBps  int      `json:"share_bps"`
}

// Redone reports whether j ran because the run was started again: jobs kept from an earlier attempt did not.
func Redone(r model.Run, j model.Job) bool {
	return r.Attempt > 1 && r.StartedAt != nil && j.StartedAt != nil && !j.StartedAt.Before(*r.StartedAt)
}

// Weight says for how many runs each one that was read stands, by repository and workflow; nil counts each once.
type Weight func(repo, workflow string) float64

func (w Weight) of(r model.Run) float64 {
	if w == nil {
		return 1
	}
	return w(r.Repo, r.Workflow)
}

type lostSum struct{ runs, jobs, micros float64 }

func (l lostSum) part(total float64) LostPart {
	return LostPart{Runs: int(math.Round(l.runs)), Jobs: int(math.Round(l.jobs)), Micros: int64(math.Round(l.micros)), ShareBps: int(10000 * l.micros / math.Max(1, total))}
}

// LostIn finds what the finished jobs of runs cost for nothing at p; a self-hosted job has no rounding, since nobody bills its minute.
func (p Prices) LostIn(runs []model.Run, weight Weight) Lost {
	var again, stopped, unused lostSum
	total := 0.0
	for _, r := range runs {
		w := weight.of(r)
		hit := map[*lostSum]bool{}
		add := func(l *lostSum, micros int64) {
			l.jobs += w
			l.micros += w * float64(micros)
			hit[l] = true
		}
		for _, j := range r.Jobs {
			if j.Status != model.StatusCompleted {
				continue
			}
			c := p.Charge(j, time.Time{})
			total += w * float64(c.CostMicros)
			switch {
			case c.CostMicros == 0:
			case Redone(r, j):
				add(&again, c.CostMicros)
			case r.Conclusion == model.ConclusionCancelled:
				add(&stopped, c.CostMicros)
			case !c.SelfHosted:
				used := model.Span(j.StartedAt, j.CompletedAt, time.Time{})
				if left := c.CostMicros - int64(used*1000)*p.RateOf(c.Class).RateMicros/60_000; left > 0 {
					add(&unused, left)
				}
			}
		}
		for l := range hit {
			l.runs += w
		}
	}
	out := Lost{Reruns: again.part(total), Cancelled: stopped.part(total), Rounding: unused.part(total)}
	out.Micros = out.Reruns.Micros + out.Cancelled.Micros + out.Rounding.Micros
	out.ShareBps = int(10000 * float64(out.Micros) / math.Max(1, total))
	return out
}
