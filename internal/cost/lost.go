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

// Again names by id the jobs of r that had already run in an attempt before the one that ran them.
// While an earlier attempt is not known, each job of a later one is taken for such a job.
func Again(r model.Run) map[int64]bool {
	again := map[int64]bool{}
	if r.Attempt < 2 {
		return again
	}
	ran, known := map[string]bool{}, 0
	for _, a := range r.Attempts() {
		for _, j := range a.Jobs {
			if a.Attempt > 1 && (ran[j.Name] || known < a.Attempt-1) {
				again[j.ID] = true
			}
		}
		for _, j := range a.Jobs {
			ran[j.Name] = ran[j.Name] || j.StartedAt != nil && j.Conclusion != model.ConclusionSkipped
		}
		known += min(a.Attempt, 1)
	}
	return again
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
	var redone, stopped, unused lostSum
	total := 0.0
	for _, r := range runs {
		w, again := weight.of(r), Again(r)
		hit := map[*lostSum]bool{}
		add := func(l *lostSum, micros int64) {
			l.jobs += w
			l.micros += w * float64(micros)
			hit[l] = true
		}
		for _, a := range r.Attempts() {
			for _, j := range a.Jobs {
				if j.Status != model.StatusCompleted {
					continue
				}
				c := p.Charge(j, time.Time{})
				total += w * float64(c.CostMicros)
				switch {
				case c.CostMicros == 0:
				case again[j.ID]:
					add(&redone, c.CostMicros)
				case a.Conclusion == model.ConclusionCancelled:
					add(&stopped, c.CostMicros)
				case !c.SelfHosted:
					used := model.Span(j.StartedAt, j.CompletedAt, time.Time{})
					if left := c.CostMicros - int64(used*1000)*p.RateOf(c.Class).RateMicros/60_000; left > 0 {
						add(&unused, left)
					}
				}
			}
		}
		for l := range hit {
			l.runs += w
		}
	}
	out := Lost{Reruns: redone.part(total), Cancelled: stopped.part(total), Rounding: unused.part(total)}
	out.Micros = out.Reruns.Micros + out.Cancelled.Micros + out.Rounding.Micros
	out.ShareBps = int(10000 * float64(out.Micros) / math.Max(1, total))
	return out
}
