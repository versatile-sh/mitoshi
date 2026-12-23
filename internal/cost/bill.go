package cost

import (
	"math"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Billed is the minutes that jobs were billed for on runners of one kind, all that Rate has to know of them.
type Billed struct {
	OS      string   `json:"os,omitempty"`
	Labels  []string `json:"labels,omitempty"`
	Minutes int      `json:"minutes"`
}

// BillOf is what jobs are billed for at now, by runner: with it they can be priced again when they are gone.
// It is empty and not nil while none of them has started.
func BillOf(jobs []model.Job, now time.Time) []Billed {
	bill := []Billed{}
	for _, j := range jobs {
		minutes := Minutes(j, now)
		if minutes == 0 {
			continue
		}
		i := slices.IndexFunc(bill, func(b Billed) bool { return b.OS == j.OS && slices.Equal(b.Labels, j.Labels) })
		if i < 0 {
			i, bill = len(bill), append(bill, Billed{OS: j.OS, Labels: j.Labels})
		}
		bill[i].Minutes += minutes
	}
	return bill
}

// Fuller is the one of two bills with more minutes: the other was made before all of the jobs were known.
func Fuller(a, b []Billed) []Billed {
	minutes := func(bill []Billed) (sum int) {
		for _, b := range bill {
			sum += b.Minutes
		}
		return sum
	}
	if minutes(b) > minutes(a) {
		return b
	}
	return a
}

// Of is the USD cost of a bill, rounded to a tenth of a cent; nil when nothing was billed.
func (t Table) Of(bill []Billed) *float64 {
	if len(bill) == 0 {
		return nil
	}
	var sum float64
	for _, b := range bill {
		sum += float64(b.Minutes) * t.Rate(model.Job{OS: b.OS, Labels: b.Labels})
	}
	v := math.Round(sum*1000) / 1000
	return &v
}
