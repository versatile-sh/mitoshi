// Package bus carries wake-up hints between pods: ids only, at most once, never the source of truth.
//
// A notification says that something changed, not what. Every subscriber must re-read the
// row through its normal authorized path, and must treat a Resync event as "re-read everything
// you watch". Postgres delivers a notification only when the publishing transaction commits.
// LISTEN needs a direct or session-pooled connection: PgBouncer transaction pooling breaks it.
package bus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	// MaxPayload is the largest encoded Event, far below the 8000 byte limit of NOTIFY.
	MaxPayload = 2048
	// KindResync is the Kind of the event delivered each time the listener begins to listen.
	KindResync = "resync"
	bufferSize = 64
)

// ErrPayloadTooLarge reports an Event whose encoding exceeds MaxPayload.
var ErrPayloadTooLarge = errors.New("bus: payload exceeds the cap; send ids only")

// ErrInvalidEvent reports an Event without a kind.
var ErrInvalidEvent = errors.New("bus: event needs a kind")

// Event is a hint made of ids; Resync marks the synthetic event that says hints may have been missed.
type Event struct {
	Kind   string `json:"k"`
	Tenant string `json:"t,omitempty"`
	Repo   string `json:"r,omitempty"`
	RunID  string `json:"u,omitempty"`
	Rev    int64  `json:"v,omitempty"`
	ID     string `json:"i,omitempty"`
	Resync bool   `json:"-"`
}

// Tx is the part of a transaction Publish needs; pgx.Tx satisfies it.
type Tx interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Bus publishes hints and delivers them to subscribers.
type Bus interface {
	// Publish sends ev; with a non-nil tx the Postgres adapter delivers it at commit, and the local adapter at once.
	Publish(ctx context.Context, tx Tx, ev Event) error
	// Subscribe returns a channel of events of the given kinds (all when none), closed when ctx ends. Resync events always arrive.
	Subscribe(ctx context.Context, kinds ...string) <-chan Event
	// Run delivers events until ctx ends.
	Run(ctx context.Context) error
	// WriteMetrics writes the Prometheus text of the bus counters.
	WriteMetrics(w io.Writer)
}

func encode(ev Event) ([]byte, error) {
	if ev.Kind == "" {
		return nil, ErrInvalidEvent
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxPayload {
		return nil, fmt.Errorf("%w (%d bytes)", ErrPayloadTooLarge, len(raw))
	}
	return raw, nil
}

type sub struct {
	kinds map[string]bool
	ch    chan Event
}

type hub struct {
	mu      sync.Mutex
	subs    map[*sub]struct{}
	counts  map[string]uint64
	resyncs atomic.Uint64
}

func newHub() *hub {
	return &hub{subs: map[*sub]struct{}{}, counts: map[string]uint64{}}
}

func (h *hub) subscribe(ctx context.Context, kinds []string) <-chan Event {
	s := &sub{ch: make(chan Event, bufferSize)}
	if len(kinds) > 0 {
		s.kinds = make(map[string]bool, len(kinds))
		for _, k := range kinds {
			s.kinds[k] = true
		}
	}
	h.mu.Lock()
	h.subs[s] = struct{}{}
	h.mu.Unlock()
	go func() {
		<-ctx.Done()
		h.mu.Lock()
		delete(h.subs, s)
		close(s.ch)
		h.mu.Unlock()
	}()
	return s.ch
}

func (s *sub) offer(ev Event) {
	select {
	case s.ch <- ev:
		return
	default:
	}
	for drained := false; !drained; {
		select {
		case <-s.ch:
		default:
			drained = true
		}
	}
	select {
	case s.ch <- Event{Kind: KindResync, Resync: true}:
	default:
	}
}

func (h *hub) dispatch(ev Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.counts[ev.Kind]++
	for s := range h.subs {
		if s.kinds == nil || s.kinds[ev.Kind] {
			s.offer(ev)
		}
	}
}

func (h *hub) resync() {
	h.resyncs.Add(1)
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		s.offer(Event{Kind: KindResync, Resync: true})
	}
}

func (h *hub) writeMetrics(w io.Writer) {
	h.mu.Lock()
	kinds := make([]string, 0, len(h.counts))
	for k := range h.counts {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	counts := make([]uint64, len(kinds))
	for i, k := range kinds {
		counts[i] = h.counts[k]
	}
	h.mu.Unlock()
	fmt.Fprintln(w, "# HELP mitoshi_bus_notifications_total Notifications delivered by this pod, by kind.")
	fmt.Fprintln(w, "# TYPE mitoshi_bus_notifications_total counter")
	for i, k := range kinds {
		fmt.Fprintf(w, "mitoshi_bus_notifications_total{kind=%q} %d\n", k, counts[i])
	}
	fmt.Fprintln(w, "# HELP mitoshi_bus_resyncs_total Times the listener began to listen and told everybody to read again; 1 after a start, more after lost connections.")
	fmt.Fprintln(w, "# TYPE mitoshi_bus_resyncs_total counter")
	fmt.Fprintf(w, "mitoshi_bus_resyncs_total %d\n", h.resyncs.Load())
}
