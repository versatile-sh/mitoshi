package settingsapi

import (
	"context"
	"log/slog"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	// CacheBudget is the blob cache size the pruner keeps.
	CacheBudget int64 = 256 << 20
	// CachePruneEvery is the pruner interval.
	CachePruneEvery = time.Hour
	cachePruneLimit = time.Minute
)

// PruneCache trims the blob cache to budget every interval until ctx ends. Job logs take half of it at the most, so that they push out nothing else a page needs.
func PruneCache(ctx context.Context, p model.CachePruner, log *slog.Logger, every time.Duration, budget int64) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		pctx, cancel := context.WithTimeout(ctx, cachePruneLimit)
		n, err := trim(pctx, p, budget)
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

func trim(ctx context.Context, p model.CachePruner, budget int64) (int, error) {
	logs, err := p.PruneCache(ctx, model.CacheKindLog, budget/2)
	if err != nil {
		return logs, err
	}
	rest, err := p.PruneCache(ctx, "", budget)
	return logs + rest, err
}
