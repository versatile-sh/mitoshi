package settingsapi

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func TestJobLogsPushOutOlderLogsAndNothingElse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st, err := store.Open("memory")
		if err != nil {
			t.Fatal(err)
		}
		cache := st.(model.Cache)
		put := func(kind, key string, age time.Duration) {
			if err := cache.PutCache(t.Context(), kind, key, model.CacheEntry{Body: make([]byte, 100), At: time.Now().Add(-age)}); err != nil {
				t.Fatal(err)
			}
		}
		kept := func() (keys []string) {
			for _, slot := range [][2]string{{"hub-view", "a run of last month"}, {"http", "its jobs"}, {model.CacheKindLog, "oldest"}, {model.CacheKindLog, "older"}, {model.CacheKindLog, "newest"}} {
				if _, ok, err := cache.GetCache(t.Context(), slot[0], slot[1]); err != nil {
					t.Fatal(err)
				} else if ok {
					keys = append(keys, slot[1])
				}
			}
			return keys
		}
		put("hub-view", "a run of last month", 31*24*time.Hour)
		put("http", "its jobs", 30*24*time.Hour)
		put(model.CacheKindLog, "oldest", 3*time.Hour)
		put(model.CacheKindLog, "older", 2*time.Hour)
		put(model.CacheKindLog, "newest", time.Hour)

		ctx, stop := context.WithCancel(t.Context())
		go PruneCache(ctx, st.(model.CachePruner), slog.New(slog.DiscardHandler), time.Hour, 400)
		synctest.Wait()
		if got, want := kept(), []string{"a run of last month", "its jobs", "older", "newest"}; !slices.Equal(got, want) {
			t.Fatalf("kept %q, want %q", got, want)
		}
		put("http", "a new answer", 0)
		time.Sleep(time.Hour)
		synctest.Wait()
		if got, want := kept(), []string{"its jobs", "older", "newest"}; !slices.Equal(got, want) {
			t.Fatalf("above the whole budget kept %q, want the oldest of all gone: %q", got, want)
		}
		stop()
	})
}
