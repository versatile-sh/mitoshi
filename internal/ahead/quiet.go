package ahead

import (
	"context"
	"log/slog"
)

type quiet struct{ slog.Handler }

// Quiet is h without what is logged under a read ahead: the click after it says it again. Errors stay, unless the read ended at a Miss.
func Quiet(h slog.Handler) slog.Handler { return quiet{h} }

func (q quiet) Handle(ctx context.Context, r slog.Record) error {
	if Missed(ctx) || Is(ctx) && r.Level < slog.LevelError {
		return nil
	}
	return q.Handler.Handle(ctx, r)
}

func (q quiet) WithAttrs(attrs []slog.Attr) slog.Handler { return quiet{q.Handler.WithAttrs(attrs)} }

func (q quiet) WithGroup(name string) slog.Handler { return quiet{q.Handler.WithGroup(name)} }
