package server

import (
	"context"
	"log/slog"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	cacheBudget     int64 = 256 << 20
	cachePruneEvery       = time.Hour
	cachePruneLimit       = time.Minute
)

func pruneCache(ctx context.Context, p model.CachePruner, log *slog.Logger, every time.Duration, budget int64) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		pctx, cancel := context.WithTimeout(ctx, cachePruneLimit)
		n, err := p.PruneCache(pctx, budget)
		cancel()
		switch {
		case err != nil:
			log.Warn("cache prune failed", "err", err.Error())
		case n > 0:
			log.Info("cache pruned", "removed", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
