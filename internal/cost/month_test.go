package cost

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

func spend(from time.Time, days int, micros func(time.Time) int64) []RunCost {
	var out []RunCost
	for i := range days {
		day := from.AddDate(0, 0, i)
		out = append(out, RunCost{Repo: "o/r", Workflow: "CI", At: day.Add(12 * time.Hour), Measured: true, Classes: map[string]int64{"linux": micros(day)}})
	}
	return out
}

func weekly(day time.Time) int64 {
	if weekend(day) {
		return 1_000_000
	}
	return 10_000_000
}

func TestTheForecastKnowsWeekends(t *testing.T) {
	t.Parallel()
	from := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	m := MonthOf(spend(from, 29, weekly), from, now, 200_000_000)
	var real int64
	for i := range 31 {
		real += weekly(time.Date(2026, 12, 1+i, 0, 0, 0, 0, time.UTC))
	}
	if m.Month != "2026-12" || len(m.Days) != 31 || m.Today != 14 || len(m.Measured) != 15 {
		t.Fatalf("month = %+v", m)
	}
	if f := m.Forecast; f == nil || f.Micros != real || f.LowMicros != real || f.Confidence != "high" || f.Days != 29 {
		t.Fatalf("forecast = %+v, want %d", m.Forecast, real)
	}
	if m.Budget.Chance != OverSure || m.Budget.CrossesOn != "2026-12-28" || m.Budget.UsedPct != 52 {
		t.Errorf("budget = %+v", m.Budget)
	}
	if b := m.against(real + 1); b.Chance != OverUnlikely || b.CrossesOn != "" {
		t.Errorf("budget = %+v", b)
	}
}

func TestFourMonthsInFiveEndInsideTheRange(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(5, 9))
	from := time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)
	inside, trials := 0, 1500
	for trial := range trials {
		day := 6 + trial%20
		all := spend(from, 48, func(d time.Time) int64 {
			return int64(float64(weekly(d)) * math.Exp(0.4*rng.NormFloat64()))
		})
		now := time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC)
		var past []RunCost
		var real int64
		for _, r := range all {
			if r.At.Before(now) {
				past = append(past, r)
			}
			if r.At.Month() == time.December {
				real += r.total()
			}
		}
		if f := MonthOf(past, from, now, 0).Forecast; f.LowMicros <= real && real <= f.HighMicros {
			inside++
		}
	}
	if pct := 100 * inside / trials; pct < 74 || pct > 90 {
		t.Errorf("%d%% of the months ended inside the range, want about 80%%", pct)
	}
}

func TestAMonthWithoutEnoughDaysHasNoForecast(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	now := start.AddDate(0, 0, 3)
	m := MonthOf(spend(start, 3, weekly), start, now, 1_000_000)
	if m.Forecast != nil || m.NoForecast != NoForecastDays || m.SoFarMicros != 30_000_000 {
		t.Errorf("month = %+v", m)
	}
	if m.Budget.Chance != OverSure || m.Budget.CrossesOn != "2026-12-01" {
		t.Errorf("a budget already spent needs no forecast: %+v", m.Budget)
	}
	late := MonthOf(spend(start.AddDate(0, 0, 10), 8, weekly), start.AddDate(0, 0, 10), start.AddDate(0, 0, 18), 1<<50)
	if late.Forecast != nil || late.NoForecast != NoForecastGaps || late.Budget.Chance != "" {
		t.Errorf("month = %+v budget %+v", late, late.Budget)
	}
}

func TestTheRangeNeverPromisesLessThanWasSpent(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(1, 1))
	from := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	m := MonthOf(spend(from, 40, func(time.Time) int64 { return int64(math.Exp(14 + 3*rng.NormFloat64())) }), from, time.Date(2026, 12, 30, 20, 0, 0, 0, time.UTC), 0)
	if m.Forecast.LowMicros < m.SoFarMicros || m.Forecast.Micros < m.SoFarMicros || m.Forecast.HighMicros < m.Forecast.Micros {
		t.Errorf("forecast = %+v so far %d", m.Forecast, m.SoFarMicros)
	}
}
