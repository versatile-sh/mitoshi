package github

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const jobsGiveUp = 10 * time.Second

type slowJobs struct {
	runs   map[int64]int
	perJob time.Duration

	mu         sync.Mutex
	asked      []string
	open, most int
}

func (g *slowJobs) RoundTrip(req *http.Request) (*http.Response, error) {
	g.mu.Lock()
	g.asked = append(g.asked, req.URL.RequestURI())
	g.open++
	g.most = max(g.most, g.open)
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.open--
	}()
	status, body, wait := g.answer(req)
	select {
	case <-time.After(wait):
	case <-req.Context().Done():
		return nil, req.Context().Err()
	}
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body)), Request: req}, nil
}

func (g *slowJobs) answer(req *http.Request) (int, []byte, time.Duration) {
	dir, last := path.Split(req.URL.Path)
	if last != "jobs" {
		ids := make([]int64, 0, len(g.runs))
		for id := range g.runs {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		slices.Reverse(ids)
		var runs []string
		for _, id := range ids {
			runs = append(runs, fmt.Sprintf(`{"id":%d,"run_attempt":1,"status":"completed","conclusion":"success","created_at":%q}`, id, dayOf(id).Format(time.RFC3339)))
		}
		return http.StatusOK, []byte(`{"workflow_runs":[` + strings.Join(runs, ",") + `]}`), 300 * time.Millisecond
	}
	id, _ := strconv.ParseInt(strings.Split(dir, "/")[6], 10, 64)
	total := g.runs[id]
	size, _ := strconv.Atoi(req.URL.Query().Get("per_page"))
	page, _ := strconv.Atoi(req.URL.Query().Get("page"))
	from := max(page-1, 0) * size
	var jobs []string
	for n := from; n < min(from+size, total); n++ {
		jobs = append(jobs, fmt.Sprintf(`{"id":%d,"name":"job %d","status":"completed"}`, n+1, n+1))
	}
	wait := 500*time.Millisecond + time.Duration(len(jobs))*g.perJob
	if wait > jobsGiveUp {
		return http.StatusBadGateway, []byte(`{"message":"Server Error"}`), jobsGiveUp
	}
	return http.StatusOK, fmt.Appendf(nil, `{"total_count":%d,"jobs":[%s]}`, total, strings.Join(jobs, ",")), wait
}

func dayOf(id int64) time.Time { return time.Date(2026, 12, 1, int(id), 0, 0, 0, time.UTC) }

func slowSource(g *slowJobs) *source {
	c := NewClient("t", "https://github.test")
	c.hc.Transport = g
	return NewSource(c).(*source)
}

func (g *slowJobs) take() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	asked := g.asked
	g.asked, g.most = nil, 0
	for i, a := range asked {
		asked[i] = a[strings.Index(a, "?")+1:]
	}
	slices.Sort(asked)
	return asked
}

func listed(id int64) model.Run {
	return model.Run{RunRef: model.RunRef{Repo: "o/r", ID: id, Attempt: 1}, WorkflowPath: ".github/workflows/ci.yml", CreatedAt: dayOf(id)}
}

func TestTheJobsOfALargeRunDoNotWaitForGitHubToGiveUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := &slowJobs{runs: map[int64]int{20: 222, 21: 222, 22: 250, 23: 40}, perJob: 150 * time.Millisecond}
		s := slowSource(g)
		for _, read := range []struct {
			id    int64
			limit time.Duration
			asks  int
		}{
			{20, 8 * time.Second, 10},
			{21, 5 * time.Second, 8},
			{22, 8500 * time.Millisecond, 9},
			{23, 5 * time.Second, 9},
		} {
			start := time.Now()
			run, err := s.withJobs(context.Background(), listed(read.id))
			if err != nil {
				t.Fatal(err)
			}
			took := time.Since(start)
			for i, j := range run.Jobs {
				if j.ID != int64(i+1) {
					t.Fatalf("run %d: job %d is at place %d", read.id, j.ID, i+1)
				}
			}
			if asks := g.take(); len(run.Jobs) != g.runs[read.id] || took > read.limit || len(slices.DeleteFunc(asks, notJobs)) != read.asks {
				t.Errorf("run %d: %d jobs in %v with %v, want %d jobs within %v in %d questions", read.id, len(run.Jobs), took, asks, g.runs[read.id], read.limit, read.asks)
			}
		}
	})
}

func notJobs(query string) bool { return !strings.HasPrefix(query, "per_page=") }

func TestAWorkflowWithFewJobsAsksOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := &slowJobs{runs: map[int64]int{20: 28, 21: 28}, perJob: 150 * time.Millisecond}
		s := slowSource(g)
		for _, read := range []struct {
			id   int64
			want []string
		}{{20, []string{"per_page=1", "per_page=100"}}, {21, []string{"per_page=100"}}} {
			run, err := s.withJobs(context.Background(), listed(read.id))
			if asks := slices.DeleteFunc(g.take(), notJobs); err != nil || len(run.Jobs) != 28 || !slices.Equal(asks, read.want) {
				t.Errorf("run %d: %d jobs, err %v, asked %v, want %v", read.id, len(run.Jobs), err, asks, read.want)
			}
		}
	})
}

func TestEarlierRunsAreReadAFewAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := &slowJobs{runs: map[int64]int{}, perJob: 50 * time.Millisecond}
		for id := range int64(12) {
			g.runs[id+1] = 10
		}
		s := slowSource(g)
		start := time.Now()
		earlier, err := s.History(context.Background(), listed(12), 10)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, r := range earlier {
			ids = append(ids, r.ID)
		}
		if want := []int64{11, 10, 9, 8, 7, 6, 5, 4, 3, 2}; !slices.Equal(ids, want) {
			t.Errorf("runs %v, want %v", ids, want)
		}
		if took := time.Since(start); took > 2500*time.Millisecond || g.most > maxInFlight-2 {
			t.Errorf("took %v with %d requests at once, want 2 rounds of 1 s that leave 2 of %d requests to others", took, g.most, maxInFlight)
		}
	})
}

func TestTheHistoryOfALargeRunHasATimeLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := &slowJobs{runs: map[int64]int{}, perJob: 150 * time.Millisecond}
		for id := range int64(12) {
			g.runs[id+1] = 222
		}
		s := slowSource(g)
		if _, err := s.withJobs(context.Background(), listed(12)); err != nil {
			t.Fatal(err)
		}
		g.take()
		start := time.Now()
		earlier, err := s.History(context.Background(), listed(12), 10)
		var partial *model.PartialError
		if !errors.As(err, &partial) || partial.Reason != fmt.Sprintf("%d of 10 earlier runs read in 20 s", len(earlier)) {
			t.Errorf("err = %v with %d runs, want how many were read", err, len(earlier))
		}
		if took := time.Since(start); len(earlier) < 4 || took > 26*time.Second || g.most > maxInFlight || !partial.Late {
			t.Errorf("%d runs in %v with %d requests at once, late %v, want at least 4 within 26 s and at most %d", len(earlier), took, g.most, partial.Late, maxInFlight)
		}
		if all, err := s.History(model.WithPatience(context.Background()), listed(12), 10); err != nil || len(all) != 10 {
			t.Errorf("with patience: %d runs and %v, want all 10", len(all), err)
		}
	})
}
