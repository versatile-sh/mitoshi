package queue

import (
	"context"
	"sort"
	"sync"
	"time"
)

type memRow struct {
	Job
	state    State
	priority int
	dedupe   string
	runAt    time.Time
	lease    time.Time
	lockedBy string
	finished time.Time
}

type memBackend struct {
	cfg  Config
	mu   sync.Mutex
	seq  int64
	rows map[int64]*memRow
}

// NewLocal returns a queue held in this process: jobs do not survive a restart and workers are goroutines.
func NewLocal(cfg Config) Queue { return newEngine(cfg, newMem(cfg.withDefaults())) }

func newMem(cfg Config) *memBackend { return &memBackend{cfg: cfg, rows: map[int64]*memRow{}} }

func (m *memBackend) insert(_ context.Context, s Spec) (bool, error) {
	now := m.cfg.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	if s.DedupeKey != "" {
		for _, r := range m.rows {
			if r.Queue == s.Queue && r.dedupe == s.DedupeKey && r.state != Dead {
				return false, nil
			}
		}
	}
	m.seq++
	runAt := s.RunAt
	if runAt.IsZero() {
		runAt = now
	}
	m.rows[m.seq] = &memRow{
		Job: Job{
			ID: m.seq, Queue: s.Queue, Tenant: s.Tenant, Kind: s.Kind,
			Payload: append([]byte(nil), s.Payload...), MaxAttempts: s.MaxAttempts,
		},
		state: Queued, priority: s.Priority, dedupe: s.DedupeKey, runAt: runAt,
	}
	return true, nil
}

func (m *memBackend) claim(_ context.Context, kinds []string, n int, worker string, lease time.Duration) ([]Job, error) {
	now := m.cfg.Now()
	want := map[string]bool{}
	for _, k := range kinds {
		want[k] = true
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var ready []*memRow
	for _, r := range m.rows {
		if r.state == Queued && !r.runAt.After(now) && want[r.Kind] {
			ready = append(ready, r)
		}
	}
	sort.Slice(ready, func(i, j int) bool {
		a, b := ready[i], ready[j]
		if a.priority != b.priority {
			return a.priority < b.priority
		}
		if !a.runAt.Equal(b.runAt) {
			return a.runAt.Before(b.runAt)
		}
		return a.ID < b.ID
	})
	if len(ready) > n {
		ready = ready[:n]
	}
	out := make([]Job, 0, len(ready))
	for _, r := range ready {
		r.state, r.lockedBy, r.lease = Running, worker, now.Add(lease)
		r.Attempt++
		out = append(out, r.Job)
	}
	return out, nil
}

func (m *memBackend) owned(j Job, worker string) *memRow {
	r := m.rows[j.ID]
	if r == nil || r.state != Running || r.lockedBy != worker || r.Attempt != j.Attempt {
		return nil
	}
	return r
}

func (m *memBackend) extend(_ context.Context, j Job, worker string, lease time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.owned(j, worker)
	if r == nil {
		return false, nil
	}
	r.lease = m.cfg.Now().Add(lease)
	return true, nil
}

func (m *memBackend) complete(_ context.Context, j Job, worker string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.owned(j, worker) != nil {
		delete(m.rows, j.ID)
	}
	return nil
}

func (m *memBackend) fail(_ context.Context, j Job, worker, msg string, delay time.Duration, dead bool) error {
	now := m.cfg.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.owned(j, worker)
	if r == nil {
		return nil
	}
	r.LastError, r.lockedBy, r.lease = msg, "", time.Time{}
	if dead {
		r.state, r.finished = Dead, now
		return nil
	}
	r.state, r.runAt = Queued, now.Add(delay)
	return nil
}

func (m *memBackend) release(_ context.Context, j Job, worker string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.owned(j, worker); r != nil {
		r.state, r.lockedBy, r.lease = Queued, "", time.Time{}
		r.Attempt--
		r.runAt = m.cfg.Now()
	}
	return nil
}

func (m *memBackend) reap(_ context.Context) error {
	now := m.cfg.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, r := range m.rows {
		switch {
		case r.state == Running && r.lease.Before(now):
			r.lockedBy, r.lease, r.LastError = "", time.Time{}, "lease expired"
			if r.Attempt >= r.MaxAttempts {
				r.state, r.finished = Dead, now
			} else {
				r.state, r.runAt = Queued, now
			}
		case r.state == Dead && now.Sub(r.finished) > deadRetention:
			delete(m.rows, id)
		}
	}
	return nil
}

func (m *memBackend) stats(_ context.Context) ([]Depth, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	counts := map[[2]string]int{}
	for _, r := range m.rows {
		counts[[2]string{r.Queue, string(r.state)}]++
	}
	out := make([]Depth, 0, len(counts))
	for k, n := range counts {
		out = append(out, Depth{Queue: k[0], State: State(k[1]), Count: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Queue != out[j].Queue {
			return out[i].Queue < out[j].Queue
		}
		return out[i].State < out[j].State
	})
	return out, nil
}

func (m *memBackend) dead(_ context.Context, limit int) ([]Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []*memRow
	for _, r := range m.rows {
		if r.state == Dead {
			rows = append(rows, r)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID > rows[j].ID })
	if len(rows) > limit {
		rows = rows[:limit]
	}
	out := make([]Job, len(rows))
	for i, r := range rows {
		out[i] = r.Job
	}
	return out, nil
}

func (m *memBackend) retry(_ context.Context, id int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rows[id]
	if r == nil || r.state != Dead {
		return false, nil
	}
	r.state, r.Attempt, r.LastError, r.runAt = Queued, 0, "", m.cfg.Now()
	return true, nil
}
