package fleet

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

func TestARepositorySeenByAReadAheadIsNotFollowed(t *testing.T) {
	t.Parallel()
	followed, pushed := 0, 0
	v := &Resolver{
		Discover: &TeamDiscovery{
			Finder: discover.New(discover.Options{}),
			List: func(string) discover.ListFunc {
				return func(context.Context, int) ([]discover.Repo, bool, error) {
					return []discover.Repo{{Name: "o/a", PushedAt: time.Unix(1, 0)}}, false, nil
				}
			},
			Follow: func(string) bool { followed++; return true },
			Push:   func(string, time.Time) { pushed++ },
		},
		Scope: httpx.NewAllowlist([]string{"o/*"}), Log: slog.New(slog.DiscardHandler),
	}
	ana, r := auth.NewSession("ana", "tok", "", true), httptest.NewRequest(http.MethodGet, "/api/config", nil)
	ctx, end := ahead.Bind(t.Context())
	defer end()
	for want, r := range []*http.Request{r.WithContext(ctx), r} {
		if got := v.DiscoveredFor(r, ana, ""); !slices.Equal(got, []string{"o/a"}) || followed != want || pushed != want {
			t.Errorf("%v, followed %d and noted %d times, want %d", got, followed, pushed, want)
		}
	}
}
