package sampler

import (
	"context"
	"fmt"
	"io"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Relay forwards samples to a live transport; Push never blocks on the network and Close flushes once.
type Relay interface {
	Push(s model.Sample)
	Close(ctx context.Context)
}

type noneRelay struct{}

func (noneRelay) Push(model.Sample)     {}
func (noneRelay) Close(context.Context) {}

func errorf(w io.Writer, format string, args ...any) {
	fmt.Fprintf(w, "::error::mitoshi sampler: "+format+"\n", args...)
}

func warnf(w io.Writer, format string, args ...any) {
	fmt.Fprintf(w, "::warning::mitoshi sampler: "+format+"\n", args...)
}

// TestsRelay is a Relay that also forwards per-test batches; PushTests never blocks on the network.
type TestsRelay interface {
	Relay
	PushTests(b model.TestBatch)
}
