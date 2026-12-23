package model

import (
	"context"
	"errors"
	"time"
)

// ErrLogNotCached is returned by a log read that may only use the cache when the log is not in it.
var ErrLogNotCached = errors.New("job log not cached")

type cachedLogsKey struct{}

// WithCachedLogsOnly marks ctx so a log source answers from its cache and never fetches.
func WithCachedLogsOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, cachedLogsKey{}, true)
}

// CachedLogsOnly reports whether ctx forbids fetching logs.
func CachedLogsOnly(ctx context.Context) bool {
	v, _ := ctx.Value(cachedLogsKey{}).(bool)
	return v
}

// Log levels of a searched line.
const (
	LevelInfo  = "info"
	LevelWarn  = "warn"
	LevelError = "error"
)

// LogLine is one line of a job log; Text comes from CI output and is untrusted.
// N is its number in the log, counted from 1, or 0 when the search did not read the log itself.
type LogLine struct {
	T        time.Time `json:"t"`
	N        int       `json:"n,omitempty"`
	Repo     string    `json:"repo"`
	Workflow string    `json:"workflow"`
	RunID    int64     `json:"run_id"`
	Attempt  int       `json:"attempt"`
	Job      string    `json:"job"`
	JobID    int64     `json:"job_id"`
	Step     string    `json:"step"`
	Level    string    `json:"level"`
	Text     string    `json:"text"`
}

// LogBucket counts the matching lines of one histogram bucket starting at T.
type LogBucket struct {
	T      time.Time `json:"t"`
	Count  int       `json:"count"`
	Errors int       `json:"errors"`
}

// FacetValue is one value of a field and how many matching lines carry it.
type FacetValue struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// LogCoverage says what a log search looked at; it only reads logs already cached, so it can miss jobs.
type LogCoverage struct {
	Source        string `json:"source"`
	RunsScanned   int    `json:"runs_scanned"`
	JobsSearched  int    `json:"jobs_searched"`
	JobsNotCached int    `json:"jobs_not_cached"`
	Truncated     bool   `json:"truncated"`
}

// LogSearch is the answer of GET /api/logs: newest lines first, the matching total, a histogram and the facets of every matching line.
type LogSearch struct {
	Lines     []LogLine               `json:"lines"`
	Total     int                     `json:"total"`
	Histogram []LogBucket             `json:"histogram"`
	Fields    map[string][]FacetValue `json:"fields"`
	Coverage  LogCoverage             `json:"coverage"`
}

// NumberedLine is one line of a job log and its number in it, counted from 1; Text comes from CI output and is untrusted.
type NumberedLine struct {
	N    int    `json:"n"`
	Text string `json:"text"`
}

// LogAround is the answer of GET /api/logs/around: some lines of a job log in their order; those from From to To were written at the moment asked for.
type LogAround struct {
	From  int            `json:"from"`
	To    int            `json:"to"`
	Lines []NumberedLine `json:"lines"`
}

// FindingRun points to one run that raised a finding group.
type FindingRun struct {
	Repo    string  `json:"repo"`
	RunID   int64   `json:"run_id"`
	Attempt int     `json:"attempt"`
	URL     string  `json:"url,omitempty"`
	SavingS float64 `json:"saving_s"`
}

// Trends of a finding group.
const (
	TrendRising  = "rising"
	TrendFalling = "falling"
	TrendSteady  = "steady"
	TrendNew     = "new"
)

// FindingGroup is one detector at one location, aggregated over runs; Title is the worst occurrence and untrusted, Confidence the lowest of them and Occurrence the full worst one.
// PerWeek* extrapolate the savings seen over BasisDays to a week (nil under a day); New was seen in the last seven days and in no analysed run of the seven days before.
type FindingGroup struct {
	Detector   string     `json:"detector"`
	Target     string     `json:"target"`
	Repo       string     `json:"repo"`
	Workflow   string     `json:"workflow"`
	Title      string     `json:"title"`
	Severity   string     `json:"severity"`
	Confidence string     `json:"confidence"`
	Count      int        `json:"count"`
	Runs       int        `json:"runs"`
	SavingS    float64    `json:"saving_s"`
	SavingUSD  float64    `json:"saving_usd"`
	PerWeekS   *float64   `json:"per_week_s"`
	PerWeekUSD *float64   `json:"per_week_usd"`
	BasisDays  float64    `json:"basis_days"`
	FirstSeen  time.Time  `json:"first_seen"`
	LastSeen   time.Time  `json:"last_seen"`
	Trend      string     `json:"trend"`
	New        bool       `json:"new,omitempty"`
	Worst      FindingRun `json:"worst"`
	Occurrence Finding    `json:"occurrence"`
}

// FindingsTotals sums every group of a findings report.
type FindingsTotals struct {
	Findings  int     `json:"findings"`
	Groups    int     `json:"groups"`
	SavingS   float64 `json:"saving_s"`
	SavingUSD float64 `json:"saving_usd"`
}

// RepoCoverage counts the finished runs of one repository in a findings report: analysed, still loading, failed to load, and Unread, which nobody analysed.
// Compared are the analysed runs of the week before last week, which say what is new.
type RepoCoverage struct {
	Repo     string `json:"repo"`
	Analysed int    `json:"analysed"`
	Unread   int    `json:"unread,omitempty"`
	Failed   int    `json:"failed,omitempty"`
	Pending  int    `json:"pending,omitempty"`
	Compared int    `json:"compared,omitempty"`
}

// FindingsCoverage says how many runs fed a findings report, whether the scan was cut, how many runs are still loading (Pending) and how many nobody analysed (RunsUnread).
// Compared and Comparing count the runs of the week before last week that say what is new, and the ones of them still being opened.
type FindingsCoverage struct {
	RunsConsidered int            `json:"runs_considered"`
	RunsAnalysed   int            `json:"runs_analysed"`
	RunsFailed     int            `json:"runs_failed"`
	RunsUnread     int            `json:"runs_unread"`
	Truncated      bool           `json:"truncated"`
	Pending        int            `json:"pending,omitempty"`
	Compared       int            `json:"compared,omitempty"`
	Comparing      int            `json:"comparing,omitempty"`
	Repos          []RepoCoverage `json:"repos"`
}

// FindingsReport is the answer of GET /api/findings, biggest savings first.
type FindingsReport struct {
	Groups   []FindingGroup   `json:"groups"`
	Totals   FindingsTotals   `json:"totals"`
	Coverage FindingsCoverage `json:"coverage"`
}
