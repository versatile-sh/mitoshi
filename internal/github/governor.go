package github

import (
	"fmt"
	"io"
	"sync"
	"time"
)

const (
	// DefaultBudgetPercent is the share of the token's hourly limit Mitoshi may spend.
	DefaultBudgetPercent = 20
	maxStretch           = 20.0
	stretchFrom          = 0.5
	inflightMargin       = 2 * maxInFlight
)

// Governor keeps Mitoshi's spending of a token inside a share of its hourly limit, from the rate headers of every response.
type Governor struct {
	percent int
	now     func() time.Time

	mu        sync.Mutex
	limit     int
	remaining int
	reset     time.Time
}

// Pace is what the governor asks of a poller: multiply intervals by Stretch, and do nothing until Until when Paused.
type Pace struct {
	Stretch float64
	Paused  bool
	Until   time.Time
}

// NewGovernor returns a governor spending at most percent of the hourly limit; a value outside 1 to 100 means DefaultBudgetPercent.
func NewGovernor(percent int, now func() time.Time) *Governor {
	if percent < 1 || percent > 100 {
		percent = DefaultBudgetPercent
	}
	if now == nil {
		now = time.Now
	}
	return &Governor{percent: percent, now: now, remaining: -1}
}

// Percent is the share of the hourly limit Mitoshi may spend.
func (g *Governor) Percent() int { return g.percent }

// Observe records the rate headers of one response; a conditional answer reports an unchanged remaining and so costs nothing here.
func (g *Governor) Observe(limit, remaining int, reset time.Time) {
	if limit <= 0 || remaining < 0 {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.limit, g.remaining = limit, remaining
	if !reset.IsZero() {
		g.reset = reset
	}
}

func (g *Governor) floorLocked() int { return g.limit * (100 - g.percent) / 100 }

func (g *Governor) renewedLocked() bool {
	return !g.reset.IsZero() && !g.now().Before(g.reset)
}

// Pace returns the stretch and pause the current budget asks for.
func (g *Governor) Pace() Pace {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.limit <= 0 || g.remaining < 0 || g.renewedLocked() {
		return Pace{Stretch: 1}
	}
	spendable := g.remaining - g.floorLocked() - inflightMargin
	if spendable <= 0 {
		return Pace{Stretch: maxStretch, Paused: true, Until: g.reset}
	}
	share := float64(spendable) / float64(max(1, g.limit-g.floorLocked()-inflightMargin))
	if share >= stretchFrom {
		return Pace{Stretch: 1}
	}
	return Pace{Stretch: min(maxStretch, stretchFrom/share)}
}

// BudgetStatus is a snapshot of the budget for metrics and the interface.
type BudgetStatus struct {
	Limit, Remaining, Floor, Percent int
	Paused                           bool
	Until                            time.Time
	Stretch                          float64
}

// Snapshot returns the current budget.
func (g *Governor) Snapshot() BudgetStatus {
	p := g.Pace()
	g.mu.Lock()
	defer g.mu.Unlock()
	return BudgetStatus{Limit: g.limit, Remaining: g.remaining, Floor: g.floorLocked(), Percent: g.percent, Paused: p.Paused, Until: p.Until, Stretch: p.Stretch}
}

var (
	governorsMu sync.Mutex
	governors   []*Governor
)

func registerGovernor(g *Governor) {
	governorsMu.Lock()
	defer governorsMu.Unlock()
	for _, x := range governors {
		if x == g {
			return
		}
	}
	governors = append(governors, g)
}

// WriteGovernorMetrics writes the budget gauges of every governor in Prometheus text format.
func WriteGovernorMetrics(w io.Writer) {
	governorsMu.Lock()
	list := append([]*Governor(nil), governors...)
	governorsMu.Unlock()
	if len(list) == 0 {
		return
	}
	fmt.Fprintln(w, "# HELP mitoshi_github_budget_floor Remaining requests below which Mitoshi stops polling to leave the rest of the quota to the operator.")
	fmt.Fprintln(w, "# TYPE mitoshi_github_budget_floor gauge")
	fmt.Fprintln(w, "# HELP mitoshi_github_budget_paused 1 while polling is paused to protect the quota.")
	fmt.Fprintln(w, "# TYPE mitoshi_github_budget_paused gauge")
	fmt.Fprintln(w, "# HELP mitoshi_github_budget_stretch Factor poll intervals are stretched by.")
	fmt.Fprintln(w, "# TYPE mitoshi_github_budget_stretch gauge")
	for i, g := range list {
		s := g.Snapshot()
		paused := 0
		if s.Paused {
			paused = 1
		}
		fmt.Fprintf(w, "mitoshi_github_budget_floor{governor=\"%d\"} %d\n", i, s.Floor)
		fmt.Fprintf(w, "mitoshi_github_budget_paused{governor=\"%d\"} %d\n", i, paused)
		fmt.Fprintf(w, "mitoshi_github_budget_stretch{governor=\"%d\"} %.2f\n", i, s.Stretch)
	}
}
