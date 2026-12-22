package e2estats

import (
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type size struct{ tests, specs []int }

func (s size) medians() (tests, specs *int) { return median(s.tests), median(s.specs) }

func median(v []int) *int {
	if len(v) == 0 {
		return nil
	}
	slices.Sort(v)
	return ptr(v[(len(v)-1)/2])
}

func sizes(runs []model.E2ERunSummary) map[string]size {
	type attempt struct {
		repo string
		key  runKey
	}
	type whole struct {
		day          string
		tests, specs int
		partial      bool
	}
	index := map[attempt]*whole{}
	for _, r := range runs {
		k := attempt{r.Repo, runKey{r.RunID, r.RunAttempt}}
		w := index[k]
		if w == nil {
			w = &whole{day: r.At.UTC().Format(time.DateOnly)}
			index[k] = w
		}
		w.tests, w.specs, w.partial = w.tests+r.Totals.Tests+r.Carried, w.specs+r.Specs, w.partial || r.Partial
	}
	out := map[string]size{}
	for _, w := range index {
		if w.partial {
			continue
		}
		s := out[w.day]
		s.tests, s.specs = append(s.tests, w.tests), append(s.specs, w.specs)
		out[w.day] = s
	}
	return out
}
