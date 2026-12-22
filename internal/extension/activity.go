package extension

import (
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	maxDeeds = 50
	maxRuns  = 2048
)

func itoa(n int) string { return strconv.Itoa(n) }

// Deed is one thing that a part of an extension did. Count is the findings, the test results or the tries of a message; Error says why it failed.
type Deed struct {
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Part   string    `json:"part"`
	Repo   string    `json:"repo,omitempty"`
	RunID  int64     `json:"run_id,omitempty"`
	What   string    `json:"what,omitempty"`
	Count  int       `json:"count"`
	Millis int64     `json:"ms"`
	Error  string    `json:"error,omitempty"`
}

// Did is what an extension did since the server started: the runs that it looked at, and what came of it. Recent holds the last deeds, the newest first.
type Did struct {
	Runs     int64  `json:"runs"`
	Findings int64  `json:"findings"`
	Messages int64  `json:"messages"`
	Reports  int64  `json:"reports"`
	Results  int64  `json:"results"`
	Errors   int64  `json:"errors"`
	Millis   int64  `json:"ms"`
	Recent   []Deed `json:"recent"`
}

type activity struct {
	mu    sync.Mutex
	did   Did
	spent time.Duration
	seen  map[string]struct{}
	order []string
}

func (a *activity) first(key string) bool {
	if _, ok := a.seen[key]; ok {
		return false
	}
	if a.seen == nil {
		a.seen = map[string]struct{}{}
	}
	if len(a.order) >= maxRuns {
		delete(a.seen, a.order[0])
		a.order = a.order[1:]
	}
	a.seen[key] = struct{}{}
	a.order = append(a.order, key)
	return true
}

func (a *activity) add(d Deed, took time.Duration, key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.spent += took
	if d.Kind == "" || key != "" && !a.first(key) {
		return
	}
	switch d.Kind {
	case KindDetector:
		a.did.Runs++
		a.did.Findings += int64(d.Count)
	case KindReader:
		a.did.Reports++
		a.did.Results += int64(d.Count)
	case KindSink:
		a.did.Messages++
	}
	if d.Error != "" {
		a.did.Errors++
	}
	if d.Kind == KindDetector && d.Count == 0 && d.Error == "" {
		return
	}
	d.Millis, d.Error, d.What = took.Milliseconds(), textx.Clip(d.Error, 300), textx.Clip(d.What, 200)
	if len(a.did.Recent) >= maxDeeds {
		a.did.Recent = slices.Delete(a.did.Recent, 0, len(a.did.Recent)-maxDeeds+1)
	}
	a.did.Recent = append(a.did.Recent, d)
}

func (a *activity) read() Did {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.did
	out.Millis = a.spent.Milliseconds()
	out.Recent = append([]Deed{}, a.did.Recent...)
	slices.Reverse(out.Recent)
	return out
}
