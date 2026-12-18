package bus

import (
	"context"
	"io"
)

// Local is the in-process bus of single-process deployments.
type Local struct{ h *hub }

// NewLocal returns an in-process bus.
func NewLocal() *Local { return &Local{h: newHub()} }

// Publish delivers ev to this process at once; a transaction cannot defer it, so a rollback is not reflected.
func (l *Local) Publish(_ context.Context, _ Tx, ev Event) error {
	if _, err := encode(ev); err != nil {
		return err
	}
	l.h.dispatch(ev)
	return nil
}

// Subscribe returns the events of kinds until ctx ends.
func (l *Local) Subscribe(ctx context.Context, kinds ...string) <-chan Event {
	return l.h.subscribe(ctx, kinds)
}

// Run blocks until ctx ends; the local bus has nothing to listen to.
func (l *Local) Run(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

// WriteMetrics writes the bus counters.
func (l *Local) WriteMetrics(w io.Writer) { l.h.writeMetrics(w) }
