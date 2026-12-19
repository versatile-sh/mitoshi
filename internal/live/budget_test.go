package live

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
)

type quotaServer struct {
	*httptest.Server
	mu        sync.Mutex
	limit     int
	remaining int
	lowest    int
	reset     time.Time
	total     int
}

func newQuotaServer(limit int, reset time.Time) *quotaServer {
	q := &quotaServer{limit: limit, remaining: limit, lowest: limit, reset: reset}
	q.Server = httptest.NewServer(http.HandlerFunc(q.serve))
	return q
}

func (q *quotaServer) serve(w http.ResponseWriter, r *http.Request) {
	q.mu.Lock()
	if !time.Now().Before(q.reset) && q.remaining < q.limit {
		q.remaining, q.reset = q.limit, time.Now().Add(time.Hour)
	}
	q.remaining--
	q.total++
	q.lowest = min(q.lowest, q.remaining)
	rem, reset := q.remaining, q.reset
	q.mu.Unlock()
	w.Header().Set("X-RateLimit-Limit", strconv.Itoa(q.limit))
	w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(rem))
	w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
	p := r.URL.Path
	switch {
	case strings.HasSuffix(p, "/actions/workflows"):
		_, _ = fmt.Fprint(w, `{"total_count":1,"workflows":[]}`)
	case strings.HasSuffix(p, "/jobs"):
		_, _ = fmt.Fprint(w, `{"jobs":[{"id":1,"name":"j","status":"completed","conclusion":"success"}]}`)
	case strings.Contains(p, "/actions/runs/"):
		_, _ = fmt.Fprint(w, quotaRun(p))
	case strings.HasSuffix(p, "/actions/runs"):
		_, _ = fmt.Fprintf(w, `{"workflow_runs":[%s,%s,%s]}`, quotaRun(p+"/1"), quotaRun(p+"/2"), quotaRun(p+"/3"))
	default:
		_, _ = fmt.Fprintf(w, `{"pushed_at":%q}`, time.Now().UTC().Format(time.RFC3339))
	}
}

func quotaRun(path string) string {
	id := int64(0)
	for _, c := range path {
		id = (id*31 + int64(c)) % 1_000_000_007
	}
	return fmt.Sprintf(`{"id":%d,"name":"ci","status":"in_progress","run_attempt":1,"created_at":"2026-12-19T10:00:00Z","updated_at":"2026-12-19T10:01:00Z"}`, id)
}

func (q *quotaServer) snapshot() (lowest, total int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.lowest, q.total
}

func TestColdStartOfFiftyRepositoriesNeverCrossesTheBudgetFloorAndResumesAfterTheReset(t *testing.T) {
	const limit = 1000
	reset := time.Now().Truncate(time.Second).Add(3 * time.Second)
	fake := newQuotaServer(limit, reset)
	defer fake.Close()
	client := github.NewClient("tok", fake.URL)
	gov := github.NewGovernor(20, nil)
	client.SetGovernor(gov)
	repos := make([]string, 50)
	for i := range repos {
		repos[i] = fmt.Sprintf("o/r%d", i)
	}
	p := New(Options{Repos: repos, Source: github.NewSource(client), Fast: 5 * time.Millisecond, Slow: 5 * time.Millisecond, Budget: gov})
	p.v = fakeViewer{}
	startPoller(t, p)
	floor := limit * 80 / 100

	deadline := time.Now().Add(2 * time.Second)
	for !gov.Pace().Paused {
		if time.Now().After(deadline) {
			t.Fatal("polling never paused although a cold start of 50 repositories wants more than the budget")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if lowest, _ := fake.snapshot(); lowest < floor {
		t.Fatalf("remaining fell to %d, below the floor %d", lowest, floor)
	}
	st, ok := p.Sync(repos[0])
	if !ok || st.Stale != "budget" || st.PausedUntil == nil {
		t.Fatalf("sync while paused = %+v", st)
	}
	time.Sleep(150 * time.Millisecond)
	_, before := fake.snapshot()
	time.Sleep(300 * time.Millisecond)
	if lowest, after := fake.snapshot(); after != before || lowest < floor {
		t.Fatalf("requests while paused: %d -> %d, lowest %d", before, after, lowest)
	}

	waitWithin(t, 6*time.Second, func() bool { _, n := fake.snapshot(); return n > before })
	waitWithin(t, 3*time.Second, func() bool { s, _ := p.Sync(repos[0]); return s.Stale == "" })
}

func waitWithin(t *testing.T, d time.Duration, ok func() bool) {
	t.Helper()
	end := time.Now().Add(d)
	for !ok() {
		if time.Now().After(end) {
			t.Fatal("condition not met")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type stretchPacer struct{ pace github.Pace }

func (s stretchPacer) Pace() github.Pace { return s.pace }

func TestPollIntervalsStretchWithTheBudgetAndHoldWhilePaused(t *testing.T) {
	t.Parallel()
	base := func(pacer Pacer) time.Duration {
		p := New(Options{Repos: []string{repo}, Source: newFakeSource(), Fast: 100 * time.Millisecond, Slow: 100 * time.Millisecond, Budget: pacer})
		r := p.repo(repo)
		return p.nextWait(r, false)
	}
	plain := base(nil)
	stretched := base(stretchPacer{github.Pace{Stretch: 4}})
	if stretched < 3*plain {
		t.Fatalf("stretched wait %v is not about 4x the plain %v", stretched, plain)
	}
	until := time.Now().Add(time.Minute)
	if held := base(stretchPacer{github.Pace{Stretch: 20, Paused: true, Until: until}}); held < 50*time.Second {
		t.Fatalf("paused wait = %v, want until the reset", held)
	}
}
