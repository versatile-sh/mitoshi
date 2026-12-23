package queue

import (
	"math"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Timing is the split of one job's time: Wait is started minus created, Exec is completed minus started, in seconds.
type Timing struct {
	Wait, Exec float64
	Started    bool
	Finished   bool
	Invalid    bool
}

// Split separates waiting time from execution; a job that started with no creation time, or before it was created, is Invalid, and an unstarted one has neither.
func Split(j model.Job) Timing {
	started := j.StartedAt != nil && !j.StartedAt.IsZero()
	if !started {
		return Timing{}
	}
	if j.CreatedAt.IsZero() || j.StartedAt.Before(j.CreatedAt) {
		return Timing{Invalid: true}
	}
	t := Timing{Wait: j.StartedAt.Sub(j.CreatedAt).Seconds(), Started: true}
	if j.CompletedAt != nil && !j.CompletedAt.Before(*j.StartedAt) {
		t.Exec, t.Finished = j.CompletedAt.Sub(*j.StartedAt).Seconds(), true
	}
	return t
}

// Percentile is the nearest-rank percentile p of v, rounded to one decimal; 0 for no values.
func Percentile(v []float64, p float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := slices.Clone(v)
	slices.Sort(s)
	rank := max(1, int(math.Ceil(p/100*float64(len(s)))))
	return round1(s[min(len(s), rank)-1])
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func maxOf(v []float64) float64 {
	m := 0.0
	for _, x := range v {
		m = max(m, x)
	}
	return round1(m)
}
