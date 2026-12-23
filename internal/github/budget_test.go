package github

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const hourly = 5000

type countingGitHub struct {
	*httptest.Server
	reset time.Time

	mu   sync.Mutex
	used map[string]int
}

func newCountingGitHub(t *testing.T) *countingGitHub {
	t.Helper()
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("a log\n")) }))
	t.Cleanup(files.Close)
	g := &countingGitHub{reset: time.Now().Add(time.Hour).Truncate(time.Second), used: map[string]int{}}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		const tag = `"one"`
		h := w.Header()
		switch path := r.URL.Path; {
		case path == "/rate_limit":
			g.count(h, limitREST, 0)
			_, _ = w.Write([]byte(`{"resources":{"core":{"limit":5000,"remaining":` + strconv.Itoa(hourly-g.spent(limitREST)) + `,"reset":` + strconv.FormatInt(g.reset.Unix(), 10) + `}}}`))
		case path == "/graphql":
			g.count(h, limitGraphQL, 7)
			_, _ = w.Write([]byte(`{"data":{"viewer":{}}}`))
		case strings.HasPrefix(path, "/repos/o/old/"):
			g.count(h, limitREST, 1)
			http.Redirect(w, r, strings.Replace(path, "/old/", "/r/", 1), http.StatusMovedPermanently)
		case strings.HasSuffix(path, "/logs"):
			g.count(h, limitREST, 1)
			http.Redirect(w, r, files.URL+"/log", http.StatusFound)
		case strings.HasSuffix(path, "/missing"):
			g.count(h, limitREST, 1)
			w.WriteHeader(http.StatusNotFound)
		case r.Header.Get("If-None-Match") == tag:
			g.count(h, limitREST, 0)
			w.WriteHeader(http.StatusNotModified)
		default:
			g.count(h, limitREST, 1)
			h.Set("ETag", tag)
			_, _ = w.Write([]byte(`{"id":1}`))
		}
	}))
	t.Cleanup(g.Close)
	return g
}

func (g *countingGitHub) count(h http.Header, resource string, cost int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.used[resource] += cost
	h.Set("X-RateLimit-Resource", resource)
	h.Set("X-RateLimit-Limit", strconv.Itoa(hourly))
	h.Set("X-RateLimit-Remaining", strconv.Itoa(hourly-g.used[resource]))
	reset := g.reset
	if resource == limitGraphQL {
		reset = reset.Add(20 * time.Minute)
	}
	h.Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
}

func (g *countingGitHub) spent(resource string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.used[resource]
}

func TestTheShareCountsWhatGitHubCounts(t *testing.T) {
	t.Parallel()
	hub := newCountingGitHub(t)
	c := NewClient("t", hub.URL)
	gov := NewGovernor(10, nil)
	c.SetGovernor(gov)
	ctx := t.Context()
	var v struct{ ID int }
	steps := []struct {
		name string
		ask  func() error
		cost int
	}{
		{"a first answer", func() error { return c.GetJSON(ctx, "/repos/o/r/actions/runs/1", &v) }, 1},
		{"an answer that did not change", func() error { return c.GetJSON(ctx, "/repos/o/r/actions/runs/1", &v) }, 0},
		{"a query", func() error { _, err := c.GraphQL(ctx, "query{viewer{login}}", nil, &v); return err }, 0},
		{"the limit itself", func() error { c.Status(ctx, "a token"); return nil }, 0},
		{"a log that is stored elsewhere", func() error {
			resp, err := c.Get(ctx, "/repos/o/r/actions/jobs/9/logs")
			if err != nil {
				return err
			}
			return resp.Body.Close()
		}, 1},
		{"a repository with another name now", func() error { return c.GetJSON(ctx, "/repos/o/old/actions/runs/2", &v) }, 2},
		{"what is not there", func() error { _ = c.GetJSON(ctx, "/repos/o/r/missing", &v); return nil }, 1},
		{"another query", func() error { _, err := c.GraphQL(ctx, "query{viewer{login}}", nil, &v); return err }, 0},
		{"an answer that did not change, again", func() error { return c.GetJSON(ctx, "/repos/o/r/actions/runs/1", &v) }, 0},
	}
	want := 0
	for _, step := range steps {
		if err := step.ask(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		want += step.cost
		got := gov.Snapshot()
		if got.Spent != want || got.Spent != hub.spent(limitREST) {
			t.Errorf("after %s: counted %d, GitHub counted %d, want %d", step.name, got.Spent, hub.spent(limitREST), want)
		}
		if got.Remaining != hourly-want || c.RateRemaining() != hourly-want {
			t.Errorf("after %s: %d and %d left, GitHub says %d", step.name, got.Remaining, c.RateRemaining(), hourly-want)
		}
	}
}

func TestTheEndOfOneLimitLeavesTheOtherAlone(t *testing.T) {
	t.Parallel()
	hub := newCountingGitHub(t)
	c := NewClient("t", hub.URL)
	c.SetGovernor(NewGovernor(10, nil))
	var v struct{ ID int }
	query := func() error { _, err := c.GraphQL(t.Context(), "query{viewer{login}}", nil, &v); return err }

	hub.used[limitGraphQL] = hourly - inflightMargin
	if err := query(); err != nil {
		t.Fatal(err)
	}
	asked := hub.spent(limitGraphQL)
	if err := query(); err == nil || hub.spent(limitGraphQL) != asked {
		t.Errorf("a query went out with no points left: %v", err)
	}
	if err := c.GetJSON(t.Context(), "/repos/o/r/actions/runs/1", &v); err != nil {
		t.Errorf("a request was refused because the points of the queries were spent: %v", err)
	}

	hub.used[limitREST], hub.used[limitGraphQL] = hourly-inflightMargin, 0
	if err := c.GetJSON(t.Context(), "/repos/o/r/actions/runs/2", &v); err != nil {
		t.Fatal(err)
	}
	if err := c.GetJSON(t.Context(), "/repos/o/r/actions/runs/3", &v); err == nil {
		t.Error("a request went out with none left")
	}
}

func TestANewHourStartsWithNothingSpent(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	g := NewGovernor(10, func() time.Time { return now })
	spend(g, 300, hourly, 4000, now.Add(time.Minute))
	if s := g.Snapshot(); s.Spent != 300 || s.Remaining != 4000 {
		t.Fatalf("before the hour ends: %+v", s)
	}
	now = now.Add(2 * time.Minute)
	if s := g.Snapshot(); s.Spent != 0 || s.Remaining != hourly {
		t.Errorf("after the hour ended: %+v, want a whole limit", s)
	}
}
