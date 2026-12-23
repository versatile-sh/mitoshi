package github

import (
	"fmt"
	"io"
	"sync"
	"time"
)

const (
	// DefaultBudgetPercent is the share of the token's hourly limit Mitoshi itself may spend on background polling.
	DefaultBudgetPercent = 20
	maxStretch           = 20.0
	stretchFrom          = 0.5
	inflightMargin       = 2 * maxInFlight
	sameWindow           = 30 * time.Second
)

// Governor keeps Mitoshi's own background spending inside a share of the hourly limit, counting only the billed requests it sent in the current rate-limit window.
// GitHub counts the points of GraphQL apart: they are watched, and are no part of the share.
type Governor struct {
	now func() time.Time

	mu      sync.Mutex
	percent int
	rest    rateWindow
	queries rateWindow
	spent   int
}

type rateWindow struct {
	limit     int
	remaining int
	reset     time.Time
}

func (w *rateWindow) see(limit, remaining int, reset time.Time) (next bool) {
	if !reset.IsZero() && (w.reset.IsZero() || reset.After(w.reset.Add(sameWindow))) {
		w.reset, next = reset, true
	}
	if limit > 0 && remaining >= 0 {
		w.limit, w.remaining = limit, remaining
	}
	return next
}

func (w *rateWindow) over(now time.Time) bool { return !w.reset.IsZero() && !now.Before(w.reset) }

func (w *rateWindow) exhausted(now time.Time) (time.Time, bool) {
	if w.limit <= 0 || w.remaining < 0 || w.over(now) || w.remaining > inflightMargin {
		return time.Time{}, false
	}
	return w.reset, true
}

// Pace is what the governor asks of a background poller: multiply intervals by Stretch, and do nothing until Until when Paused. Exhausted marks GitHub's own limit, which also refuses requests a person asked for.
type Pace struct {
	Stretch   float64
	Paused    bool
	Exhausted bool
	Until     time.Time
}

// NewGovernor returns a governor letting Mitoshi spend at most percent of the hourly limit; a value outside 1 to 100 means DefaultBudgetPercent.
func NewGovernor(percent int, now func() time.Time) *Governor {
	if percent < 1 || percent > 100 {
		percent = DefaultBudgetPercent
	}
	if now == nil {
		now = time.Now
	}
	return &Governor{percent: percent, now: now, rest: rateWindow{remaining: -1}}
}

// Percent is the share of the hourly limit Mitoshi may spend.
func (g *Governor) Percent() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.percent
}

// SetPercent changes the share from now on, with what was already spent still counted; a value outside 1 to 100 means DefaultBudgetPercent.
func (g *Governor) SetPercent(percent int) {
	if percent < 1 || percent > 100 {
		percent = DefaultBudgetPercent
	}
	g.mu.Lock()
	g.percent = percent
	g.mu.Unlock()
}

// Observe records the rate headers of one response and counts it as spent when billed; a conditional answer is free.
func (g *Governor) Observe(limit, remaining int, reset time.Time, billed bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.rest.see(limit, remaining, reset) {
		g.spent = 0
	}
	if billed {
		g.spent++
	}
}

// ObserveQuery records the rate headers of one GraphQL answer.
func (g *Governor) ObserveQuery(limit, remaining int, reset time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.queries.see(limit, remaining, reset)
}

func (g *Governor) allowanceLocked() int { return g.rest.limit * g.percent / 100 }

// Exhaustion reports GitHub's own limit being spent, by whoever spent it, and when it resets.
func (g *Governor) Exhaustion() (time.Time, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.rest.exhausted(g.now())
}

// QueryExhaustion reports the same of the points of GraphQL.
func (g *Governor) QueryExhaustion() (time.Time, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.queries.exhausted(g.now())
}

// Pace returns the stretch and pause the budget asks of background polling.
func (g *Governor) Pace() Pace {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.rest.limit <= 0 || g.rest.over(g.now()) {
		return Pace{Stretch: 1}
	}
	if until, ok := g.rest.exhausted(g.now()); ok {
		return Pace{Stretch: maxStretch, Paused: true, Exhausted: true, Until: until}
	}
	room := g.allowanceLocked() - inflightMargin
	spendable := room - g.spent
	if spendable <= 0 {
		return Pace{Stretch: maxStretch, Paused: true, Until: g.rest.reset}
	}
	share := float64(spendable) / float64(max(1, room))
	if share >= stretchFrom {
		return Pace{Stretch: 1}
	}
	return Pace{Stretch: min(maxStretch, stretchFrom/share)}
}

// BudgetStatus is a snapshot of the budget for metrics and the interface; Limit, Remaining and Reset are what GitHub said last.
type BudgetStatus struct {
	Limit, Remaining, Allowance, Spent, Percent int
	Paused, Exhausted                           bool
	Reset, Until                                time.Time
	Stretch                                     float64
}

// Snapshot returns the current budget.
func (g *Governor) Snapshot() BudgetStatus {
	p := g.Pace()
	g.mu.Lock()
	defer g.mu.Unlock()
	s := BudgetStatus{Limit: g.rest.limit, Remaining: g.rest.remaining, Allowance: g.allowanceLocked(), Spent: g.spent, Percent: g.percent, Paused: p.Paused, Exhausted: p.Exhausted, Reset: g.rest.reset, Until: p.Until, Stretch: p.Stretch}
	if g.rest.over(g.now()) {
		s.Remaining, s.Spent = s.Limit, 0
	}
	return s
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
	fmt.Fprintln(w, "# HELP mitoshi_github_budget_allowance Billed requests per rate-limit window Mitoshi may spend on background polling.")
	fmt.Fprintln(w, "# TYPE mitoshi_github_budget_allowance gauge")
	fmt.Fprintln(w, "# HELP mitoshi_github_budget_spent Billed requests Mitoshi sent in the current rate-limit window.")
	fmt.Fprintln(w, "# TYPE mitoshi_github_budget_spent gauge")
	fmt.Fprintln(w, "# HELP mitoshi_github_budget_paused 1 while background polling is paused.")
	fmt.Fprintln(w, "# TYPE mitoshi_github_budget_paused gauge")
	fmt.Fprintln(w, "# HELP mitoshi_github_budget_stretch Factor poll intervals are stretched by.")
	fmt.Fprintln(w, "# TYPE mitoshi_github_budget_stretch gauge")
	for i, g := range list {
		s := g.Snapshot()
		paused := 0
		if s.Paused {
			paused = 1
		}
		fmt.Fprintf(w, "mitoshi_github_budget_allowance{governor=\"%d\"} %d\n", i, s.Allowance)
		fmt.Fprintf(w, "mitoshi_github_budget_spent{governor=\"%d\"} %d\n", i, s.Spent)
		fmt.Fprintf(w, "mitoshi_github_budget_paused{governor=\"%d\"} %d\n", i, paused)
		fmt.Fprintf(w, "mitoshi_github_budget_stretch{governor=\"%d\"} %.2f\n", i, s.Stretch)
	}
}
