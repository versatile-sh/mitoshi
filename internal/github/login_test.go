package github

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestTheLoginIsKeptForItsTokenAlone(t *testing.T) {
	t.Parallel()
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		switch r.Header.Get("Authorization") {
		case "Bearer amy-token":
			_, _ = w.Write([]byte(`{"login":"amy"}`))
		case "Bearer bot-token":
			_, _ = w.Write([]byte(`{"login":""}`))
		default:
			_, _ = w.Write([]byte(`{"login":"joe"}`))
		}
	}))
	t.Cleanup(srv.Close)
	cache := &memCache{m: map[string]model.CacheEntry{}}
	for _, tc := range []struct {
		token, want string
		asked       int32
	}{{"amy-token", "amy", 1}, {"amy-token", "amy", 1}, {"joe-token", "joe", 2}, {"bot-token", "", 3}, {"amy-token", "amy", 3}} {
		c := NewClient(tc.token, srv.URL)
		c.SetCache(cache)
		got, err := c.Login(WithStale(t.Context()))
		if got != tc.want || (err != nil) != (tc.want == "") || asked.Load() != tc.asked {
			t.Fatalf("%s signs in as %q (%v) after %d questions, want %q after %d", tc.token, got, err, asked.Load(), tc.want, tc.asked)
		}
	}
	c := NewClient("amy-token", srv.URL)
	c.SetCache(cache)
	c.now = func() time.Time { return time.Now().Add(48 * time.Hour) }
	c.Bind(t.Context())
	if got, _ := c.Login(WithStale(t.Context())); got != "amy" {
		t.Errorf("two days later the login is %q", got)
	}
}
