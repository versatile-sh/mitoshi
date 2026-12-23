// Package hookhealth counts webhook deliveries per repository and turns them, with the poller view, into one health row each.
package hookhealth

import (
	"sort"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxRepos = 4096

// Status values of Repo.Status.
const (
	StatusHealthy       = "healthy"
	StatusStale         = "stale"
	StatusMisconfigured = "misconfigured"
	StatusNone          = "none"
)

type counts struct {
	accepted     uint64
	rejected     uint64
	mismatches   uint64
	lastAccepted time.Time
	lastMismatch time.Time
	looked       bool
	missing      []string
}

// Tracker counts the deliveries of each repository; a nil Tracker ignores every call.
type Tracker struct {
	mu     sync.Mutex
	now    func() time.Time
	global counts
	repos  map[string]*counts
}

// New returns an empty Tracker that reads time from now.
func New(now func() time.Time) *Tracker {
	return &Tracker{now: now, repos: map[string]*counts{}}
}

func (t *Tracker) of(repo string) *counts {
	c := t.repos[repo]
	if c == nil && repo != "" && len(t.repos) < maxRepos {
		c = &counts{}
		t.repos[repo] = c
	}
	return c
}

func (t *Tracker) bump(repo string, f func(*counts, time.Time)) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	at := t.now()
	f(&t.global, at)
	if c := t.of(repo); c != nil {
		f(c, at)
	}
}

// Accepted records a verified delivery for repo.
func (t *Tracker) Accepted(repo string) {
	t.bump(repo, func(c *counts, at time.Time) { c.accepted++; c.lastAccepted = at })
}

// Rejected records a verified delivery that could not be applied for repo.
func (t *Tracker) Rejected(repo string) {
	t.bump(repo, func(c *counts, _ time.Time) { c.rejected++ })
}

// Mismatch records a delivery whose signature did not verify; repo is the unauthenticated claim of the payload, empty when there was none.
func (t *Tracker) Mismatch(repo string) {
	t.bump(repo, func(c *counts, at time.Time) { c.mismatches++; c.lastMismatch = at })
}

// Looked records which events GitHub says the webhook of repo does not send; none when it lacks nothing or another webhook sends them.
func (t *Tracker) Looked(repo string, missing []string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if c := t.of(repo); c != nil {
		c.looked, c.missing = true, missing
	}
}

// NotLooked returns at most limit repositories that are fed by a webhook nobody looked at since the start.
func (t *Tracker) NotLooked(sources []live.SourceInfo, limit int) []string {
	var out []string
	for _, in := range sources {
		if len(out) < limit && in.Source == live.SourceWebhook && !t.countsOf(in.Repo).looked {
			out = append(out, in.Repo)
		}
	}
	return out
}

// Totals are the counts over every delivery the endpoint received.
type Totals struct {
	Accepted            uint64     `json:"accepted"`
	Rejected            uint64     `json:"rejected"`
	SignatureMismatches uint64     `json:"signature_mismatches"`
	LastMismatchAt      *time.Time `json:"last_mismatch_at"`
}

// Repo is the webhook health of one followed repository.
type Repo = model.WebhookHealth

func at(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// Totals returns the endpoint-wide counts.
func (t *Tracker) Totals() Totals {
	if t == nil {
		return Totals{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return Totals{Accepted: t.global.accepted, Rejected: t.global.rejected, SignatureMismatches: t.global.mismatches, LastMismatchAt: at(t.global.lastMismatch)}
}

func statusOf(in live.SourceInfo, c counts) string {
	switch {
	case in.Source == live.SourceWebhook:
		return StatusHealthy
	case c.mismatches > 0 && (in.LastDelivery.IsZero() || c.lastMismatch.After(in.LastDelivery)):
		return StatusMisconfigured
	case !in.LastDelivery.IsZero():
		return StatusStale
	}
	return StatusNone
}

func (t *Tracker) countsOf(repo string) counts {
	if t == nil {
		return counts{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if c := t.repos[repo]; c != nil {
		return *c
	}
	return counts{}
}

// Build returns one health row per source, sorted by repository; repoOK filters the rows the caller may read.
func (t *Tracker) Build(sources []live.SourceInfo, repoOK func(repo string) bool) []Repo {
	out := make([]Repo, 0, len(sources))
	for _, in := range sources {
		if repoOK != nil && !repoOK(in.Repo) {
			continue
		}
		c := t.countsOf(in.Repo)
		row := Repo{
			Repo: in.Repo, Status: statusOf(in, c), Source: in.Source, LastDelivery: at(in.LastDelivery),
			Accepted: c.accepted, Rejected: c.rejected, SignatureMismatches: c.mismatches, LastMismatchAt: at(c.lastMismatch),
			MissingEvents: c.missing,
		}
		if in.PollInterval > 0 {
			s := in.PollInterval.Seconds()
			row.PollIntervalS = &s
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Repo < out[j].Repo })
	return out
}
