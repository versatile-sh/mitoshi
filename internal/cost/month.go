package cost

import (
	"math"
	"time"
)

const (
	// MinForecastDays is how many whole days a forecast needs.
	MinForecastDays = 5
	minKindDays     = 2
	surePct         = 10
	fairPct         = 25
)

// Reasons a month has no forecast.
const (
	NoForecastDays = "few_days"
	NoForecastGaps = "unread_days"
)

// Chances that the month ends over its budget: the budget is under the range of the forecast, inside it, or above it.
const (
	OverSure     = "over"
	OverPossible = "possible"
	OverUnlikely = "within"
)

// Forecast is what the month is expected to cost when it ends. Four months in five end between Low and High if the days left are like the Days it was made from.
type Forecast struct {
	Micros     int64   `json:"cost_micros"`
	LowMicros  int64   `json:"low_micros"`
	HighMicros int64   `json:"high_micros"`
	Days       int     `json:"days"`
	WidthPct   float64 `json:"width_pct"`
	Confidence string  `json:"confidence"`
	Expected   []int64 `json:"expected_micros"`
}

// BudgetState holds the month against its budget. CrossesOn is the day the expected spend passes it, empty when it does not this month.
type BudgetState struct {
	Micros    int64   `json:"budget_micros"`
	UsedPct   float64 `json:"used_pct"`
	Chance    string  `json:"chance,omitempty"`
	CrossesOn string  `json:"crosses_on,omitempty"`
}

// Month is the calendar month in UTC up to now: what each day cost, what the month will cost, and the budget.
type Month struct {
	Month           string       `json:"month"`
	Days            []string     `json:"days"`
	Measured        []int64      `json:"measured_micros"`
	Estimated       []int64      `json:"estimated_micros"`
	Today           int          `json:"today"`
	SoFarMicros     int64        `json:"so_far_micros"`
	EstimatedMicros int64        `json:"estimated_total_micros"`
	Forecast        *Forecast    `json:"forecast"`
	NoForecast      string       `json:"no_forecast,omitempty"`
	Budget          *BudgetState `json:"budget"`
}

var tenPercent = []float64{
	3.078, 1.886, 1.638, 1.533, 1.476, 1.44, 1.415, 1.397, 1.383, 1.372, 1.363, 1.356, 1.35, 1.345, 1.341,
	1.337, 1.333, 1.33, 1.328, 1.325, 1.323, 1.321, 1.319, 1.318, 1.316, 1.315, 1.314, 1.313, 1.311, 1.31,
}

func quantile(degrees int) float64 {
	if degrees < 1 {
		return tenPercent[0]
	}
	if degrees > len(tenPercent) {
		return 1.282
	}
	return tenPercent[degrees-1]
}

func weekend(d time.Time) bool { return d.Weekday() == time.Saturday || d.Weekday() == time.Sunday }

type sample struct {
	n         int
	mean, dev float64
}

func sampleOf(v []float64) sample {
	s := sample{n: len(v)}
	for _, x := range v {
		s.mean += x / float64(len(v))
	}
	for _, x := range v {
		s.dev += (x - s.mean) * (x - s.mean)
	}
	if s.n > 1 {
		s.dev = math.Sqrt(s.dev / float64(s.n-1))
	}
	return s
}

// MonthOf builds the month that holds now from the runs read since from, which may be earlier so that the forecast has more days to learn from.
// A day before from is not known, and a budget of zero is no budget.
func MonthOf(runs []RunCost, from, now time.Time, budget int64) Month {
	now = now.UTC()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	length := int(end.Sub(start) / dayLength)
	daily := ByDay(runs, start, now)
	m := Month{Month: start.Format("2006-01"), Days: make([]string, length), Today: now.Day() - 1, Measured: daily.Measured, Estimated: daily.Estimated, EstimatedMicros: daily.EstimatedMicros, SoFarMicros: daily.TotalMicros}
	for i := range m.Days {
		m.Days[i] = start.AddDate(0, 0, i).Format(time.DateOnly)
	}
	m.Forecast, m.NoForecast = forecast(runs, m, from, start, now)
	if budget > 0 {
		m.Budget = m.against(budget)
	}
	return m
}

func forecast(runs []RunCost, m Month, from, start, now time.Time) (*Forecast, string) {
	if from.After(start) {
		return nil, NoForecastGaps
	}
	today := now.Truncate(dayLength)
	first := from.UTC().Truncate(dayLength)
	if first.Before(from) {
		first = first.Add(dayLength)
	}
	known := int(today.Sub(first) / dayLength)
	if known < MinForecastDays {
		return nil, NoForecastDays
	}
	past := ByDay(runs, first, today.Add(-time.Nanosecond))
	var all, work, rest []float64
	for i := range past.Days {
		v := float64(past.Measured[i] + past.Estimated[i])
		all = append(all, v)
		if weekend(first.Add(time.Duration(i) * dayLength)) {
			rest = append(rest, v)
		} else {
			work = append(work, v)
		}
	}
	groups := [2]sample{sampleOf(work), sampleOf(rest)}
	for i := range groups {
		if groups[i].n < minKindDays {
			groups[i] = sampleOf(all)
		}
	}
	out := &Forecast{Days: known, Expected: make([]int64, len(m.Days))}
	var ahead [2]float64
	total := float64(m.SoFarMicros)
	for i := m.Today; i < len(m.Days); i++ {
		day := start.AddDate(0, 0, i)
		kind, part := 0, 1.0
		if weekend(day) {
			kind = 1
		}
		if i == m.Today {
			part = 1 - now.Sub(today).Hours()/24
		}
		ahead[kind] += part
		out.Expected[i] = int64(math.Round(groups[kind].mean * part))
		total += groups[kind].mean * part
	}
	variance, fewest := 0.0, known
	for i, g := range groups {
		if ahead[i] > 0 {
			variance += g.dev * g.dev * (ahead[i] + ahead[i]*ahead[i]/float64(g.n))
			fewest = min(fewest, g.n)
		}
	}
	half := quantile(fewest-1) * math.Sqrt(variance)
	out.Micros = int64(math.Round(total))
	out.LowMicros, out.HighMicros = max(m.SoFarMicros, int64(math.Round(total-half))), int64(math.Round(total+half))
	if total > 0 {
		out.WidthPct = math.Round(1000*half/total) / 10
	}
	switch {
	case out.WidthPct <= surePct:
		out.Confidence = "high"
	case out.WidthPct <= fairPct:
		out.Confidence = "medium"
	default:
		out.Confidence = "low"
	}
	return out, ""
}

func (m Month) against(budget int64) *BudgetState {
	b := &BudgetState{Micros: budget, UsedPct: math.Round(1000*float64(m.SoFarMicros)/float64(budget)) / 10}
	var sum int64
	for i := range m.Days {
		if i < len(m.Measured) {
			sum += m.Measured[i] + m.Estimated[i]
		}
		if m.Forecast != nil {
			sum += m.Forecast.Expected[i]
		}
		if sum > budget {
			b.CrossesOn = m.Days[i]
			break
		}
	}
	switch f := m.Forecast; {
	case m.SoFarMicros > budget:
		b.Chance = OverSure
	case f == nil:
	case f.LowMicros > budget:
		b.Chance = OverSure
	case f.HighMicros > budget:
		b.Chance = OverPossible
	default:
		b.Chance = OverUnlikely
	}
	return b
}
