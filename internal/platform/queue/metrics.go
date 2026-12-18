package queue

import (
	"fmt"
	"io"
	"sort"
	"sync"
	"time"
)

type kindStat struct {
	count uint64
	secs  float64
	dead  uint64
}

type metrics struct {
	mu     sync.Mutex
	kinds  map[string]*kindStat
	errors uint64
}

func newMetrics() *metrics { return &metrics{kinds: map[string]*kindStat{}} }

func (m *metrics) stat(kind string) *kindStat {
	s := m.kinds[kind]
	if s == nil {
		s = &kindStat{}
		m.kinds[kind] = s
	}
	return s
}

func (m *metrics) observe(kind string, d time.Duration) {
	m.mu.Lock()
	s := m.stat(kind)
	s.count++
	s.secs += d.Seconds()
	m.mu.Unlock()
}

func (m *metrics) died(kind string) {
	m.mu.Lock()
	m.stat(kind).dead++
	m.mu.Unlock()
}

func (m *metrics) error() {
	m.mu.Lock()
	m.errors++
	m.mu.Unlock()
}

func (m *metrics) write(w io.Writer) {
	m.mu.Lock()
	kinds := make([]string, 0, len(m.kinds))
	snap := map[string]kindStat{}
	for k, s := range m.kinds {
		kinds = append(kinds, k)
		snap[k] = *s
	}
	errs := m.errors
	m.mu.Unlock()
	sort.Strings(kinds)
	fmt.Fprintln(w, "# HELP mitoshi_queue_job_seconds Handler run time by kind on this pod.")
	fmt.Fprintln(w, "# TYPE mitoshi_queue_job_seconds summary")
	for _, k := range kinds {
		fmt.Fprintf(w, "mitoshi_queue_job_seconds_sum{kind=%q} %g\n", k, snap[k].secs)
		fmt.Fprintf(w, "mitoshi_queue_job_seconds_count{kind=%q} %d\n", k, snap[k].count)
	}
	fmt.Fprintln(w, "# HELP mitoshi_queue_dead_total Jobs sent to the dead letters by this pod, by kind.")
	fmt.Fprintln(w, "# TYPE mitoshi_queue_dead_total counter")
	for _, k := range kinds {
		fmt.Fprintf(w, "mitoshi_queue_dead_total{kind=%q} %d\n", k, snap[k].dead)
	}
	fmt.Fprintln(w, "# HELP mitoshi_queue_errors_total Claim and reap failures on this pod.")
	fmt.Fprintln(w, "# TYPE mitoshi_queue_errors_total counter")
	fmt.Fprintf(w, "mitoshi_queue_errors_total %d\n", errs)
}
