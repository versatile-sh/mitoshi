package api

import (
	"context"
	"encoding/json"
	"maps"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/cachelog"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

const cachesKind = "log-caches-1"

type jobLogRead struct {
	State string         `json:"state"`
	Uses  []cachelog.Use `json:"uses"`
}

func (r jobLogRead) lasts() bool {
	return r.Uses != nil && (r.State == CachesRead || r.State == CachesTooLong)
}

func cachesKey(run model.RunRef) string {
	return "/" + run.Repo + "#" + strconv.FormatInt(run.ID, 10) + "#" + strconv.Itoa(run.Attempt)
}

func (s *Handlers) keptCaches(ctx context.Context, run model.RunRef) map[int64]jobLogRead {
	kept := map[int64]jobLogRead{}
	if s.deps.Facts == nil || sources.IsLocalRepo(run.Repo) {
		return kept
	}
	e, ok, err := s.deps.Facts.GetCache(ctx, cachesKind, cachesKey(run))
	if err != nil || !ok || json.Unmarshal(e.Body, &kept) != nil || kept == nil {
		return map[int64]jobLogRead{}
	}
	maps.DeleteFunc(kept, func(_ int64, r jobLogRead) bool { return !r.lasts() })
	return kept
}

func (s *Handlers) keepCaches(ctx context.Context, run model.RunRef, kept map[int64]jobLogRead) {
	if s.deps.Facts == nil || sources.IsLocalRepo(run.Repo) || ahead.Is(ctx) {
		return
	}
	if raw, err := json.Marshal(kept); err == nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), core.StateTimeout)
		defer cancel()
		_ = s.deps.Facts.PutCache(ctx, cachesKind, cachesKey(run), model.CacheEntry{Immutable: true, Body: raw, At: s.now()})
	}
}
