package extension

import (
	"cmp"
	"fmt"
	"iter"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
)

const (
	day          = 24 * time.Hour
	maxSince     = 90 * day
	maxHours     = 7 * day
	defaultSince = 7 * day
	defaultLimit = 8
	maxLimit     = 20
	maxHeat      = 40
	maxBins      = 20
	maxTitle     = 80
)

// The things a panel counts, and the pages it stands on.
const (
	FromRuns     = "runs"
	FromJobs     = "jobs"
	FromFindings = "findings"
	FromTests    = "tests"

	OnHome       = "home"
	OnRepository = "repository"
	OnRun        = "run"
)

var (
	timed   = []string{"hour", "day", "week"}
	cycles  = []string{"hour_of_day", "weekday"}
	inRun   = []string{"repo", "workflow", "branch", "event", "ref"}
	spans   = []string{"duration", "queue", "cost"}
	folds   = []string{"avg", "p50", "p95", "sum", "max"}
	sources = map[string]struct{ by, count, spans []string }{
		FromRuns:     {slices.Concat(inRun, []string{"actor", "conclusion"}), []string{"count", "failures", "failure_rate"}, spans},
		FromJobs:     {slices.Concat(inRun, []string{"job", "runner", "conclusion"}), []string{"count", "failures", "failure_rate"}, spans},
		FromFindings: {slices.Concat(inRun, []string{"detector", "severity"}), []string{"count"}, nil},
		FromTests:    {slices.Concat(inRun, []string{"test", "suite", "file", "status"}), []string{"count", "failures", "failure_rate", "flaky"}, spans[:1]},
	}
	charts   = []string{"line", "area", "bars", "stack", "rank", "table", "heat", "histogram", "stat"}
	weekdays = []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
)

func measures(from string) []string {
	s := sources[from]
	out := slices.Clone(s.count)
	for _, span := range s.spans {
		for _, fold := range folds {
			out = append(out, span+"_"+fold)
		}
	}
	return out
}

func oneOf(key, v string, allowed []string) error {
	if slices.Contains(allowed, v) {
		return nil
	}
	return fmt.Errorf("%s must be one of %s, got %q", key, strings.Join(allowed, ", "), v)
}

func checkPanel(p *config.ManifestPanel) error {
	if len(p.On) == 0 {
		p.On = []string{OnHome}
	}
	if p.Title == "" || len(p.Title) > maxTitle {
		return fmt.Errorf("title must be 1 to %d characters", maxTitle)
	}
	onRun := slices.Contains(p.On, OnRun)
	for _, on := range p.On {
		if err := oneOf("on", on, []string{OnHome, OnRepository, OnRun}); err != nil {
			return err
		}
	}
	from := sortedKeys(sources)
	if onRun {
		from = slices.DeleteFunc(from, func(s string) bool { return s == FromRuns })
	}
	if err := oneOf("query.from", p.From, from); err != nil {
		return err
	}
	if err := oneOf("chart", p.Chart, charts); err != nil {
		return err
	}
	allowed := measures(p.From)
	if p.Chart == "histogram" {
		if allowed = sources[p.From].spans; len(allowed) == 0 {
			return fmt.Errorf("a histogram of %s has nothing to measure", p.From)
		}
	}
	if err := oneOf("query.measure", p.Measure, allowed); err != nil {
		return err
	}
	if err := checkBy(p, onRun); err != nil {
		return err
	}
	for key := range p.Where {
		if err := oneOf("query.where", key, sources[p.From].by); err != nil {
			return err
		}
	}
	switch {
	case p.Since == 0:
		p.Since = defaultSince
	case onRun:
		return fmt.Errorf("query.since does not apply to a run")
	case p.Since > maxSince:
		return fmt.Errorf("query.since is at most 90d")
	case p.Since > maxHours && slices.Contains(p.By, "hour"):
		return fmt.Errorf("query.since is at most 7d with hours")
	}
	if p.Limit == 0 {
		p.Limit = defaultLimit
	}
	if p.Limit < 1 || p.Limit > maxLimit {
		return fmt.Errorf("query.limit must be 1 to %d", maxLimit)
	}
	return nil
}

func checkBy(p *config.ManifestPanel, onRun bool) error {
	names := sources[p.From].by
	first, rest := names, names
	least, most := 1, 1
	switch p.Chart {
	case "histogram", "stat":
		least, most = 0, 0
	case "line", "area", "bars", "stack":
		first, most = timed, 2
	case "heat":
		first, rest, least, most = slices.Concat(cycles, names), slices.Concat(timed, cycles, names), 2, 2
	case "table":
		most = 2
	}
	if len(p.By) < least || len(p.By) > most {
		if least == most {
			return fmt.Errorf("query.by: a %s chart takes %d names, got %d", p.Chart, most, len(p.By))
		}
		return fmt.Errorf("query.by: a %s chart takes %d to %d names, got %d", p.Chart, least, most, len(p.By))
	}
	for i, by := range p.By {
		allowed := first
		if i > 0 {
			allowed = rest
		}
		if onRun {
			allowed = slices.DeleteFunc(slices.Clone(allowed), func(s string) bool { return slices.Contains(timed, s) || slices.Contains(cycles, s) })
			if len(allowed) == 0 {
				return fmt.Errorf("chart: a run has no time axis, so it takes no %s chart", p.Chart)
			}
		}
		if err := oneOf("query.by", by, allowed); err != nil {
			return err
		}
	}
	if len(p.By) == 2 && p.By[0] == p.By[1] {
		return fmt.Errorf("query.by holds %s twice", p.By[0])
	}
	return nil
}

func (b *builder) panels(v *version) {
	for i := range v.manifest.Panels {
		p := &v.manifest.Panels[i]
		if err := checkPanel(p); err != nil {
			b.wrong(p.Line, "panel %s: %v", p.ID, err)
		}
	}
}

// Row is one run, job, finding or test with what a query may ask of it: Text holds the names and Number the seconds and the dollars.
// A failure rate is of the rows that Passed or Failed; one that was cancelled or skipped did neither.
type Row struct {
	At     time.Time
	Text   map[string]string
	Number map[string]float64
	Passed bool
	Failed bool
	Flaky  bool
}

// Bin is one bar of a histogram, from From up to To.
type Bin struct {
	From  float64 `json:"from"`
	To    float64 `json:"to"`
	Count int     `json:"count"`
}

// Answer is what a panel draws: Values has a row for each name in Rows and a column for each in Cols, which are instants when Time is set. A missing value is
// null. Counted is how many things were counted, and LeftOut how many names did not fit.
type Answer struct {
	Unit    string       `json:"unit"`
	Since   time.Time    `json:"since"`
	Until   time.Time    `json:"until"`
	Time    bool         `json:"time,omitempty"`
	StepS   int          `json:"step_s,omitempty"`
	Rows    []string     `json:"rows"`
	Cols    []string     `json:"cols"`
	Values  [][]*float64 `json:"values"`
	Bins    []Bin        `json:"bins,omitempty"`
	Counted int          `json:"counted"`
	LeftOut int          `json:"left_out,omitempty"`
}

func unitOf(measure string) string {
	switch {
	case measure == "failure_rate":
		return "percent"
	case strings.HasPrefix(measure, "duration"), strings.HasPrefix(measure, "queue"):
		return "seconds"
	case strings.HasPrefix(measure, "cost"):
		return "usd"
	}
	return "count"
}

type cell struct {
	n, passed, failed, flaky int
	values                   []float64
}

func (c *cell) add(r Row, span string) {
	c.n++
	if r.Passed {
		c.passed++
	}
	if r.Failed {
		c.failed++
	}
	if r.Flaky {
		c.flaky++
	}
	if v, ok := r.Number[span]; ok {
		c.values = append(c.values, v)
	}
}

func (c *cell) value(measure string) *float64 {
	out := 0.0
	span, fold, _ := strings.Cut(measure, "_")
	switch {
	case measure == "count":
		out = float64(c.n)
	case measure == "failures":
		out = float64(c.failed)
	case measure == "flaky":
		out = float64(c.flaky)
	case measure == "failure_rate":
		settled := c.passed + c.failed
		if settled == 0 {
			return nil
		}
		out = 100 * float64(c.failed) / float64(settled)
	case fold == "sum":
		for _, v := range c.values {
			out += v
		}
	case len(c.values) == 0:
		return nil
	default:
		v := slices.Sorted(slices.Values(c.values))
		switch fold {
		case "avg":
			for _, x := range v {
				out += x / float64(len(v))
			}
		case "max":
			out = v[len(v)-1]
		case "p50":
			out = rank(v, 0.5)
		default:
			out = rank(v, 0.95)
		}
	}
	digits := 1e3
	if span == "cost" {
		digits = 1e6
	}
	out = math.Round(out*digits) / digits
	return &out
}

func rank(sorted []float64, p float64) float64 {
	return sorted[min(len(sorted), max(1, int(math.Ceil(p*float64(len(sorted))))))-1]
}

func (p Panel) takes(r Row) bool {
	for key, words := range p.Where {
		if !slices.ContainsFunc(words, func(w string) bool {
			if start, ok := strings.CutSuffix(w, "*"); ok {
				return strings.HasPrefix(strings.ToLower(r.Text[key]), strings.ToLower(start))
			}
			return strings.EqualFold(w, r.Text[key])
		}) {
			return false
		}
	}
	return true
}

// Window returns the span of time that the panel asks for, which ends at now.
func (p Panel) Window(now time.Time) (since, until time.Time) { return now.Add(-p.Since), now }

// Answer counts rows. Days and hours begin where they do offset east of UTC.
func (p Panel) Answer(rows iter.Seq[Row], now time.Time, offset time.Duration) Answer {
	since, until := p.Window(now)
	zone := time.FixedZone("", int(offset.Seconds()))
	out := Answer{Unit: unitOf(p.Measure), Since: since, Until: until, Rows: []string{}, Cols: []string{}, Values: [][]*float64{}}
	if p.Chart == "histogram" {
		var values []float64
		for r := range rows {
			if !p.takes(r) {
				continue
			}
			out.Counted++
			if v, ok := r.Number[p.Measure]; ok && v >= 0 {
				values = append(values, v)
			}
		}
		out.Bins = bins(values)
		return out
	}
	by := slices.Clone(p.By)
	if len(by) > 0 && slices.Contains(timed, by[0]) {
		by = append(by[1:], by[0])
		if len(by) == 1 {
			by = append([]string{""}, by...)
		}
	}
	for len(by) < 2 {
		by = append(by, "")
	}
	span, _, _ := strings.Cut(p.Measure, "_")
	cells, totals := map[[2]string]*cell{}, [2]map[string]*cell{{}, {}}
	for r := range rows {
		if !p.takes(r) {
			continue
		}
		out.Counted++
		at := [2]string{nameOf(r, by[0], zone), nameOf(r, by[1], zone)}
		for _, c := range []*cell{into(cells, at), into(totals[0], at[0]), into(totals[1], at[1])} {
			c.add(r, span)
		}
	}
	limit := p.Limit
	if p.Chart == "heat" {
		limit = maxHeat
	}
	var left [2]int
	out.Rows, left[0] = p.names(by[0], totals[0], since, until, zone, limit)
	out.Cols, left[1] = p.names(by[1], totals[1], since, until, zone, limit)
	out.LeftOut = left[0] + left[1]
	out.Rows, out.Cols = append([]string{}, out.Rows...), append([]string{}, out.Cols...)
	for _, row := range out.Rows {
		line := make([]*float64, len(out.Cols))
		for i, col := range out.Cols {
			c := cells[[2]string{row, col}]
			if c == nil {
				c = &cell{}
			}
			if line[i] = c.value(p.Measure); c.n == 0 && !out.adds(p.Measure) {
				line[i] = nil
			}
		}
		out.Values = append(out.Values, line)
	}
	if slices.Contains(timed, by[1]) {
		out.Time, out.StepS = true, int(stepOf(by[1]).Seconds())
	}
	return out
}

func (Answer) adds(measure string) bool {
	return measure == "count" || measure == "failures" || measure == "flaky" || strings.HasSuffix(measure, "_sum")
}

func into[K comparable](m map[K]*cell, k K) *cell {
	c := m[k]
	if c == nil {
		c = &cell{}
		m[k] = c
	}
	return c
}

func stepOf(by string) time.Duration {
	switch by {
	case "hour":
		return time.Hour
	case "week":
		return 7 * day
	}
	return day
}

func startOf(at time.Time, by string, zone *time.Location) time.Time {
	at = at.In(zone)
	if by == "hour" {
		return time.Date(at.Year(), at.Month(), at.Day(), at.Hour(), 0, 0, 0, zone)
	}
	at = time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, zone)
	if by == "week" {
		at = at.AddDate(0, 0, -(int(at.Weekday())+6)%7)
	}
	return at
}

func nameOf(r Row, by string, zone *time.Location) string {
	switch by {
	case "":
		return ""
	case "hour", "day", "week":
		return startOf(r.At, by, zone).UTC().Format(time.RFC3339)
	case "hour_of_day":
		return twoDigits(r.At.In(zone).Hour())
	case "weekday":
		return weekdays[(int(r.At.In(zone).Weekday())+6)%7]
	}
	if v := r.Text[by]; v != "" {
		return v
	}
	return "none"
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

func (p Panel) names(by string, totals map[string]*cell, since, until time.Time, zone *time.Location, limit int) (out []string, left int) {
	switch {
	case by == "":
		return []string{""}, 0
	case slices.Contains(timed, by):
		for at := startOf(since, by, zone); !at.After(until); at = at.Add(stepOf(by)) {
			out = append(out, at.UTC().Format(time.RFC3339))
		}
		return out, 0
	case by == "weekday":
		return weekdays, 0
	case by == "hour_of_day":
		for h := range 24 {
			out = append(out, twoDigits(h))
		}
		return out, 0
	}
	weight := func(name string) float64 {
		if v := totals[name].value(p.Measure); v != nil {
			return *v
		}
		return 0
	}
	out = slices.SortedFunc(maps.Keys(totals), func(a, b string) int {
		return cmp.Or(cmp.Compare(weight(b), weight(a)), strings.Compare(a, b))
	})
	left = max(0, len(out)-limit)
	return out[:len(out)-left], left
}

func bins(values []float64) []Bin {
	if len(values) == 0 {
		return []Bin{}
	}
	top := slices.Max(values)
	step := niceStep(top / maxBins)
	n := min(maxBins, int(top/step)+1)
	out := make([]Bin, n)
	for i := range out {
		out[i].From, out[i].To = tidy(float64(i)*step), tidy(float64(i+1)*step)
	}
	for _, v := range values {
		out[min(n-1, int(v/step))].Count++
	}
	return out
}

func niceStep(least float64) float64 {
	if least <= 0 {
		return 1
	}
	unit := math.Pow(10, math.Floor(math.Log10(least)))
	for _, m := range []float64{1, 2, 5} {
		if m*unit > least {
			return tidy(m * unit)
		}
	}
	return tidy(10 * unit)
}

func tidy(v float64) float64 {
	f, err := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 6, 64), 64)
	if err != nil {
		return v
	}
	return f
}
