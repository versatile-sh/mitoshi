package server

import (
	"context"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	_ model.StorageSource    = (*rotating)(nil)
	_ model.DeliverySource   = (*rotating)(nil)
	_ model.RunHistorySource = (*rotating)(nil)
	_ model.StorageSource    = sharedRotating{}
	_ model.DeliverySource   = sharedRotating{}
	_ model.RunHistorySource = sharedRotating{}
)

func (r *rotating) CacheUsage(ctx context.Context, repo string) (model.CacheUsage, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return model.CacheUsage{}, err
	}
	return src.CacheUsage(ctx, repo)
}

func (r *rotating) Caches(ctx context.Context, repo string) (model.CacheStore, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return model.CacheStore{}, err
	}
	return src.Caches(ctx, repo)
}

func (r *rotating) Artifacts(ctx context.Context, repo string) (model.ArtifactStore, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return model.ArtifactStore{}, err
	}
	return src.Artifacts(ctx, repo)
}

func (r *rotating) DeliveryFacts(ctx context.Context, repo string, since time.Time) (model.DeliveryFacts, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return model.DeliveryFacts{}, err
	}
	return src.DeliveryFacts(ctx, repo, since)
}

func (r *rotating) RunsSince(ctx context.Context, repo string, since time.Time, limit int) (model.RunHistory, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return model.RunHistory{}, err
	}
	return src.RunsSince(ctx, repo, since, limit)
}

func (r *rotating) RunsOn(ctx context.Context, repo string, day time.Time) (int, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return 0, err
	}
	return src.RunsOn(ctx, repo, day)
}
