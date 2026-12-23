package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/answers"
	"github.com/versatile-sh/mitoshi/internal/server/core"
)

func TestTheRunsOfARepositoryNobodyReadAreWaitedForOrCalledUnread(t *testing.T) {
	const patience = 1500 * time.Millisecond
	for _, tc := range []struct {
		name, how  string
		takes      time.Duration
		answers    time.Duration
		runs, code int
		why, again string
	}{
		{"a quick GitHub", "", 500 * time.Millisecond, 500 * time.Millisecond, 30, http.StatusOK, "", ""},
		{"a slow GitHub", "", 5 * time.Second, patience, 0, http.StatusOK, model.UnreadPending, "1"},
		{"a slow GitHub, fresh", answers.Fresh, 5 * time.Second, 5 * time.Second, 30, http.StatusOK, "", ""},
		{"no answer, fresh", answers.Fresh, time.Hour, 28 * time.Second, 0, http.StatusGatewayTimeout, model.UnreadPending, "5"},
		{"what is held", answers.Held, 500 * time.Millisecond, 0, 0, http.StatusOK, model.UnreadPending, "1"},
		{"a read ahead", answers.Ahead, 500 * time.Millisecond, 0, 0, http.StatusNoContent, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h, stop := overSlowGitHub(t, newSlowGitHub(tc.takes, 1))
				defer stop()
				synctest.Wait()
				from := time.Now()
				rec := do(h, http.MethodGet, "/api/runs?repo=o/r", func(r *http.Request) { r.Header.Set(answers.Header, tc.how) })
				var rows []model.RunSummary
				if rec.Code == http.StatusOK {
					if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
						t.Fatalf("%v: %s", err, rec.Body)
					}
				}
				if took := time.Since(from); took != tc.answers || rec.Code != tc.code || len(rows) != tc.runs {
					t.Fatalf("after %s: %d with %d runs, want %d with %d after %s", took, rec.Code, len(rows), tc.code, tc.runs, tc.answers)
				}
				if why, again := rec.Header().Get(answers.UnreadHeader), rec.Header().Get("Retry-After"); why != tc.why || again != tc.again {
					t.Fatalf("%d runs with %s: %q and Retry-After %q", len(rows), answers.UnreadHeader, why, again)
				}
			})
		})
	}
}

func TestEveryRouteMadeOfListsSaysWhenOneWasNotRead(t *testing.T) {
	made := []string{
		"runs", "stats", "failures", "findings", "tests", "flaky", "cost", "cost/window", "cost/month", "queue", "queue/plan", "delivery", "trends/fleet", "tuning", "tests/timings", "logs?query=x",
	}
	for _, route := range made {
		t.Run(route, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h, stop := overSlowGitHub(t, newSlowGitHub(20*time.Second, 1))
				defer stop()
				synctest.Wait()
				path := "/api/" + route
				if !strings.Contains(route, "?") {
					path += "?repo=o/r"
				}
				rec := do(h, http.MethodGet, path, nil)
				if why := rec.Header().Get(answers.UnreadHeader); rec.Code != http.StatusOK || why != model.UnreadPending || rec.Header().Get("Retry-After") != "1" {
					t.Errorf("%d with %s %q and Retry-After %q", rec.Code, answers.UnreadHeader, why, rec.Header().Get("Retry-After"))
				}
			})
		})
	}
}

func TestATrendIsUnreadOnlyWhenNobodyHasItsRuns(t *testing.T) {
	t.Run("GitHub gives them", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h, stop := overSlowGitHub(t, newSlowGitHub(5*time.Second, 1))
			defer stop()
			synctest.Wait()
			rec := do(h, http.MethodGet, "/api/trends?repo=o/r", nil)
			var points []json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &points); err != nil || len(points) == 0 || rec.Header().Get(answers.UnreadHeader) != "" {
				t.Fatalf("%d points, %v, with %s %q", len(points), err, answers.UnreadHeader, rec.Header().Get(answers.UnreadHeader))
			}
		})
	})
	t.Run("GitHub refuses", func(t *testing.T) {
		hub := &unreadHub{fakeHub: newFakeHub(), unread: map[string]unreadList{"o/r": {why: model.UnreadRefused}}}
		rec := do(New(Deps{Hub: hub, UI: testUI}, Options{Repos: []string{"o/r"}}).Handler(), http.MethodGet, "/api/trends?repo=o/r", nil)
		if why := rec.Header().Get(answers.UnreadHeader); rec.Code != http.StatusOK || why != model.UnreadRefused || len(hub.waits) != 1 {
			t.Fatalf("%d with %s %q after waits for %v", rec.Code, answers.UnreadHeader, why, hub.waits)
		}
	})
}

func TestAnAnswerThatIsNotMadeOfListsDoesNotWaitForOne(t *testing.T) {
	for _, route := range []string{"e2e", "e2e/suites", "interface", "flaky/quarantine", "tests/profile", "overview", "sync"} {
		t.Run(route, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h, stop := overSlowGitHub(t, newSlowGitHub(20*time.Second, 1))
				defer stop()
				synctest.Wait()
				from := time.Now()
				rec := do(h, http.MethodGet, "/api/"+route, nil)
				if took := time.Since(from); rec.Code != http.StatusOK || took >= time.Second || rec.Header().Get(answers.UnreadHeader) != "" {
					t.Errorf("%d after %s with %s %q", rec.Code, took, answers.UnreadHeader, rec.Header().Get(answers.UnreadHeader))
				}
			})
		})
	}
}

type unreadList struct {
	why   string
	again time.Time
}

type unreadHub struct {
	*fakeHub
	takes  time.Duration
	unread map[string]unreadList

	at    sync.Mutex
	waits [][]string
}

func (h *unreadHub) AwaitRuns(_ context.Context, repos []string) {
	h.at.Lock()
	h.waits = append(h.waits, slices.Clone(repos))
	h.at.Unlock()
	time.Sleep(h.takes)
}

func (h *unreadHub) Unread(repo string) (string, time.Time) {
	list := h.unread[repo]
	return list.why, list.again
}

func nineRepos() (repos []string) {
	for i := range 9 {
		repos = append(repos, "o/r"+strconv.Itoa(i))
	}
	return repos
}

func TestManyRepositoriesAreWaitedForTogether(t *testing.T) {
	t.Parallel()
	for _, route := range []string{"stats", "failures", "findings", "flaky", "cost", "queue", "logs?query=x"} {
		t.Run(route, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				hub := &unreadHub{fakeHub: newFakeHub(), takes: time.Second}
				s := New(Deps{Hub: hub, UI: testUI}, Options{Repos: nineRepos()})
				from := time.Now()
				rec := do(s.Handler(), http.MethodGet, "/api/"+route, nil)
				if took := time.Since(from); rec.Code != http.StatusOK || took != time.Second || len(hub.waits) != 1 || len(hub.waits[0]) != 9 {
					t.Fatalf("%d after %s, waits for %v", rec.Code, took, hub.waits)
				}
				if h := rec.Header(); h.Get(answers.UnreadHeader) != "" || h.Get("Retry-After") != "" {
					t.Fatalf("every list was read: %v", h)
				}
			})
		})
	}
}

func TestTheAnswerNamesTheListThatIsReadNext(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	paused := func(d time.Duration) unreadList { return unreadList{model.UnreadPaused, now.Add(d)} }
	for name, tc := range map[string]struct {
		unread     map[string]unreadList
		why, again string
	}{
		"refused for good":           {map[string]unreadList{"o/r1": {why: model.UnreadRefused}}, model.UnreadRefused, ""},
		"refused, to be tried again": {map[string]unreadList{"o/r1": {model.UnreadRefused, now.Add(5 * time.Second)}}, model.UnreadRefused, "5"},
		"paused":                     {map[string]unreadList{"o/r1": paused(90500 * time.Millisecond)}, model.UnreadPaused, "91"},
		"one refused, one paused":    {map[string]unreadList{"o/r1": {why: model.UnreadRefused}, "o/r2": paused(time.Minute)}, model.UnreadPaused, "60"},
		"two paused, one for longer": {map[string]unreadList{"o/r1": paused(time.Hour), "o/r2": paused(time.Minute)}, model.UnreadPaused, "60"},
		"over already":               {map[string]unreadList{"o/r1": paused(-time.Minute)}, model.UnreadPaused, "1"},
		"another repository":         {map[string]unreadList{"o/x": paused(time.Minute)}, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			hub := &unreadHub{fakeHub: newFakeHub(), unread: tc.unread}
			s := New(Deps{Hub: hub, UI: testUI, Now: func() time.Time { return now }}, Options{Repos: nineRepos()})
			h := do(s.Handler(), http.MethodGet, "/api/stats", nil).Header()
			if why, again := h.Get(answers.UnreadHeader), h.Get("Retry-After"); why != tc.why || again != tc.again {
				t.Fatalf("%q, again in %q s, want %q in %q s", why, again, tc.why, tc.again)
			}
		})
	}
}

func TestAStreamBeginsWithoutAListThatNobodyRead(t *testing.T) {
	t.Parallel()
	hub := &unreadHub{fakeHub: newFakeHub(), unread: map[string]unreadList{"o/r": {model.UnreadPending, time.Now().Add(time.Second)}}}
	ts := httptest.NewServer(New(Deps{Hub: hub, UI: testUI}, Options{Repos: []string{"o/r"}, PingEvery: time.Hour}).Handler())
	t.Cleanup(ts.Close)
	rd, _, _ := openStream(t, ts, "/api/stream?repo=o/r", nil)
	if first := rd.next(t); len(first) != 1 || first[0] != ": open" {
		t.Fatalf("the stream begins with %v", first)
	}
	hub.events <- model.Event{Seq: 3, Type: model.EventRuns, Data: []model.RunSummary{}}
	if next := rd.next(t); len(next) != 2 || !strings.Contains(next[1], `"type":"runs"`) {
		t.Fatalf("the list that was read came as %v", next)
	}
}

func TestAnAgentHearsThatAListIsNotReadYet(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	for name, tc := range map[string]struct {
		list unreadList
		want string
	}{
		"to be read":       {unreadList{model.UnreadPaused, now.Add(90 * time.Second)}, "the runs of o/r are not read yet; ask again in 90 seconds"},
		"refused for good": {unreadList{why: model.UnreadRefused}, "GitHub did not give the runs of o/r: it does not exist, or the token cannot read it"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			hub := &unreadHub{fakeHub: newFakeHub(), unread: map[string]unreadList{"o/r": tc.list}}
			h := New(Deps{Hub: hub, UI: testUI, Now: func() time.Time { return now }}, Options{Mode: core.ModeLocal, IngestToken: "tok", Repos: []string{"o/r", "o/s"}}).Handler()
			for _, call := range []string{mcpCall("list_runs", `{"repo":"o/r"}`), mcpCall("get_insights", `{"repo":"o/r"}`)} {
				if text, isErr := toolText(t, mcpPostReq(h, call, withToken)); !isErr || !strings.Contains(text, tc.want) {
					t.Errorf("%s = %s", call, text)
				}
			}
			for _, call := range []string{mcpCall("list_runs", `{"repo":"o/s"}`), mcpCall("get_insights", `{}`)} {
				if text, isErr := toolText(t, mcpPostReq(h, call, withToken)); isErr {
					t.Errorf("%s = %s", call, text)
				}
			}
		})
	}
}
