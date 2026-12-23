package fleet

import (
	"context"
	"time"

	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
)

// Glance lets the poller that reads repo look at one run for those who follow it, and reports live.ErrNotFollowed when no poller does.
func (f *Fleet) Glance(ctx context.Context, repo string, id int64, held model.Glimpse, fresh time.Duration) (model.Glimpse, error) {
	if h, ok := f.hubFor(repo).(core.Glancer); ok {
		return h.Glance(ctx, repo, id, held, fresh)
	}
	return held, live.ErrNotFollowed
}
