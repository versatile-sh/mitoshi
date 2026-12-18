package sampler

import (
	"context"
	"fmt"
	"io"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

// Relay forwards samples to a live transport; Push never blocks on the network and Close flushes once.
type Relay interface {
	Push(s model.Sample)
	Close(ctx context.Context)
}

type noneRelay struct{}

func (noneRelay) Push(model.Sample)     {}
func (noneRelay) Close(context.Context) {}

func warnf(w io.Writer, format string, args ...any) {
	fmt.Fprintf(w, "::warning::versatile-actions sampler: "+format+"\n", args...)
}
