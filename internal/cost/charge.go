package cost

import (
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Charge is what one job bills: whole minutes, the minutes weighed by the class multiplier, and the cost in micro-USD; a self-hosted job keeps its minutes and cost apart from the hosted ones.
type Charge struct {
	Class      string
	Minutes    int
	Billable   int
	CostMicros int64
	SelfHosted bool
}

// Charge prices j at now: its duration rounded up to a whole minute, at least one, times the multiplier of its class for billable minutes and times its rate for cost; zero when skipped or never started.
func (p Prices) Charge(j model.Job, now time.Time) Charge {
	minutes := Minutes(j, now)
	class := Class(j)
	if minutes == 0 {
		return Charge{Class: class}
	}
	if selfHosted(j) {
		return Charge{Class: class, Minutes: minutes, CostMicros: int64(minutes) * p.SelfHostedRateMicros, SelfHosted: true}
	}
	r := p.RateOf(class)
	return Charge{Class: class, Minutes: minutes, Billable: minutes * r.Multiplier, CostMicros: int64(minutes) * r.RateMicros}
}
