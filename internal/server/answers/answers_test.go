package answers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

var testNow = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

func clock() time.Time { return testNow }

func pageOf(name string, page bool) Reader {
	return func(*http.Request) (string, bool) { return name, page }
}

func ask(s *Service, method, target, how string, h http.HandlerFunc) *http.Request {
	mux := http.NewServeMux()
	routes := s.Router(mux)
	routes.HandleFunc("GET /api/pr", h)
	routes.Handle("POST /api/pr", h)
	r := httptest.NewRequest(method, target, nil)
	if how != "" {
		r.Header.Set(Header, how)
	}
	mux.ServeHTTP(httptest.NewRecorder(), r)
	return r
}

func TestThePageSaysHowItsAnswerIsMade(t *testing.T) {
	t.Parallel()
	type mode struct{ asks, heldFirst, heldOnly bool }
	for _, tc := range []struct {
		name, method, how string
		want              mode
	}{
		{"a page that is opened", http.MethodGet, "", mode{heldFirst: true}},
		{"a person who pressed refresh", http.MethodGet, Fresh, mode{asks: true}},
		{"a page that was told of a change", http.MethodGet, Held, mode{heldFirst: true, heldOnly: true}},
		{"a page that reads ahead", http.MethodGet, Ahead, mode{heldFirst: true, heldOnly: true}},
		{"a word nobody knows", http.MethodGet, "now!", mode{heldFirst: true}},
		{"a write", http.MethodPost, Held, mode{}},
	} {
		var got mode
		r := ask(New(trail.New(clock), pageOf("", true)), tc.method, "/api/pr?number=1", tc.how, func(_ http.ResponseWriter, r *http.Request) {
			got = mode{github.Asked(r.Context()), github.HeldFirst(r.Context()), github.HeldOnly(r.Context())}
		})
		if got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
		if r.Pattern != tc.method+" /api/pr" {
			t.Errorf("%s: the outer handlers see the route %q", tc.name, r.Pattern)
		}
	}
}

func TestOnlyTheAnswersThatShowHowFarARunIsAreToldAtEachStep(t *testing.T) {
	aside := map[string]bool{}
	mux := http.NewServeMux()
	router := New(trail.New(clock), pageOf("page", true)).Router(mux)
	paths := []string{"/api/run", "/api/run/samples", "/api/runs", "/api/pr", "/api/pr/runs", "/api/run/graph", "/api/run/tests", "/api/overview", "/api/sync", "/api/pr/e2e"}
	for _, path := range paths {
		router.HandleFunc("GET "+path, func(_ http.ResponseWriter, r *http.Request) { aside[path] = model.StepsAside(r.Context()) })
		mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path+"?repo=o/r", nil))
	}
	for i, path := range paths {
		if aside[path] != (i >= 5) {
			t.Errorf("%s stands aside for the steps: %v", path, aside[path])
		}
	}
}

func TestAPageIsToldUnderTheAddressItAskedFor(t *testing.T) {
	t.Parallel()
	s := New(trail.New(clock), pageOf("ana", true))
	ana, bia := s.Subscribe("ana"), s.Subscribe("bia")
	defer ana.Close()
	defer bia.Close()
	ask(s, http.MethodGet, "/api/pr?repo=O%2FR&number=1", "", func(_ http.ResponseWriter, r *http.Request) {
		r.URL.RawQuery = "repo=o/r&number=1"
		trail.Used(r.Context(), "pull", testNow.Add(-time.Minute))
	})
	s.board.Checked(t.Context(), "o/r", "pull", trail.Changed)
	if got := ana.Take(); len(got) != 1 || got[0].Path != "pr?repo=O%2FR&number=1" || !got[0].Changed {
		t.Errorf("told %+v, want the address as the page wrote it", got)
	}
	if got := bia.Take(); len(got) != 0 {
		t.Errorf("another person was told %+v", got)
	}
}

func TestACallerWithoutAPageIsToldNothing(t *testing.T) {
	t.Parallel()
	s := New(trail.New(clock), pageOf("", false))
	sub := s.Subscribe("")
	defer sub.Close()
	at := testNow.Add(-time.Minute)
	ask(s, http.MethodGet, "/api/pr?number=1", "", func(_ http.ResponseWriter, r *http.Request) {
		trail.Used(r.Context(), "pull", at)
		if got, _ := trail.Age(r.Context()); !got.Equal(at) {
			t.Errorf("the answer is from %v, want %v", got, at)
		}
	})
	s.board.Checked(t.Context(), "o/r", "pull", trail.Changed)
	if got := sub.Take(); len(got) != 0 {
		t.Errorf("told %+v", got)
	}
}

func TestAnAnswerEventSaysWhatThePageHasToKnow(t *testing.T) {
	t.Parallel()
	for want, ev := range map[string]trail.Event{
		`{"path":"pr?number=1","at":"2026-12-21T10:00:00Z","changed":true}`: {Path: "pr?number=1", At: testNow, Changed: true},
		`{"path":"pr?number=2","changed":false}`:                            {Path: "pr?number=2"},
	} {
		got := EventOf(ev, testNow)
		data, err := json.Marshal(got.Data)
		if err != nil || got.Type != "answer" || !got.T.Equal(testNow) || string(data) != want {
			t.Errorf("%s %v %s (%v), want %s", got.Type, got.T, data, err, want)
		}
	}
}
