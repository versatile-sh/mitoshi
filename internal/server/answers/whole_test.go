package answers

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

func readAhead(h http.HandlerFunc) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/api/pr?number=1", nil)
	r.Header.Set(Header, Ahead)
	rec := httptest.NewRecorder()
	rec.Header().Set("X-Request-Id", "one")
	Whole(h).ServeHTTP(rec, r)
	return rec
}

func TestAnAnswerReadAheadIsWholeOrNothing(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		read  http.HandlerFunc
		whole bool
	}{
		"everything is held": {whole: true, read: func(w http.ResponseWriter, r *http.Request) {
			if !github.HeldOnly(r.Context()) {
				t.Error("a route that no page reads does not take what is held")
			}
			w.Header().Set("Cache-Control", "private, max-age=60")
			w.Header().Set("X-Total", "2")
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, "answer")
		}},
		"something is missing": {read: func(w http.ResponseWriter, r *http.Request) {
			ahead.Miss(r.Context())
			w.Header().Set("X-Total", "1")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, "a part")
		}},
		"something is missing and the answer is sent without a status": {read: func(w http.ResponseWriter, r *http.Request) {
			ahead.Miss(r.Context())
			if n, err := io.WriteString(w, "a part"); n != 6 || err != nil {
				t.Errorf("the handler wrote %d, %v", n, err)
			}
			if err := http.NewResponseController(w).Flush(); err != nil {
				t.Errorf("the handler flushed: %v", err)
			}
		}},
		"something is missing and the handler says nothing": {read: func(_ http.ResponseWriter, r *http.Request) { ahead.Miss(r.Context()) }},
		"something is missing and the handler only flushes": {read: func(w http.ResponseWriter, r *http.Request) {
			ahead.Miss(r.Context())
			_ = http.NewResponseController(w).Flush()
		}},
	} {
		rec := readAhead(tc.read)
		body, h := rec.Body.String(), rec.Header()
		if h.Get("Cache-Control") != noStore || h.Get("X-Request-Id") != "one" {
			t.Errorf("%s: headers %v", name, h)
		}
		if tc.whole {
			if rec.Code != http.StatusAccepted || body != "answer" || h.Get("X-Total") != "2" || h.Get(HeldHeader) != "" {
				t.Errorf("%s: %d %s %v", name, rec.Code, body, h)
			}
			continue
		}
		if rec.Code != http.StatusNoContent || h.Get(HeldHeader) != "no" || body != "" || h.Get("Content-Type") != "" || h.Get("X-Total") != "" {
			t.Errorf("%s: %d %s %v", name, rec.Code, body, h)
		}
	}
}

func TestARouteWithNothingToSayIsNotTakenForARefusal(t *testing.T) {
	t.Parallel()
	rec := readAhead(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	if _, says := rec.Header()[HeldHeader]; rec.Code != http.StatusNoContent || says {
		t.Errorf("a 204 of the route itself: %d %v", rec.Code, rec.Header())
	}
}

func TestAnAnswerThatBeganIsBrokenOffWhenSomethingIsMissing(t *testing.T) {
	t.Parallel()
	defer func() {
		if err, _ := recover().(error); !errors.Is(err, http.ErrAbortHandler) {
			t.Errorf("a part of an answer ended as if it were whole: %v", err)
		}
	}()
	readAhead(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "a part")
		ahead.Miss(r.Context())
	})
}

func TestOnlyAReadCanBeAhead(t *testing.T) {
	t.Parallel()
	for how, method := range map[string]string{"": http.MethodGet, Held: http.MethodGet, Fresh: http.MethodGet, "AHEAD": http.MethodGet, Ahead: http.MethodPost} {
		r, rec := httptest.NewRequest(method, "/api/pr?number=1", nil), httptest.NewRecorder()
		r.Header.Set(Header, how)
		Whole(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if ahead.Miss(r.Context()) || r.Context().Err() != nil {
				t.Errorf("%s %q is taken for a read ahead", method, how)
			}
			_, _ = io.WriteString(w, "answer")
		})).ServeHTTP(rec, r)
		if rec.Code != http.StatusOK || rec.Body.String() != "answer" || rec.Header().Get("Cache-Control") != "" || rec.Header().Get(HeldHeader) != "" {
			t.Errorf("%s %q: %d %s %v", method, how, rec.Code, rec.Body, rec.Header())
		}
	}
}

func TestAPageHearsOfWhatItReadAheadAndNotOfARefusal(t *testing.T) {
	t.Parallel()
	s := New(trail.New(clock), pageOf("ana", true))
	ana := s.Subscribe("ana")
	defer ana.Close()
	mux := http.NewServeMux()
	s.Router(mux).HandleFunc("GET /api/pr", func(_ http.ResponseWriter, r *http.Request) {
		trail.Used(r.Context(), "pull", testNow)
		if r.URL.Query().Get("number") == "2" {
			ahead.Miss(r.Context())
		}
	})
	h := Whole(mux)
	for _, number := range []string{"1", "2"} {
		r := httptest.NewRequest(http.MethodGet, "/api/pr?number="+number, nil)
		r.Header.Set(Header, Ahead)
		h.ServeHTTP(httptest.NewRecorder(), r)
		if r.Pattern != "GET /api/pr" || ahead.Is(r.Context()) {
			t.Errorf("the outer handlers see the route %q, still read ahead %v", r.Pattern, ahead.Is(r.Context()))
		}
	}
	s.board.Checked(t.Context(), "o/r", "pull", trail.Changed)
	if got := ana.Take(); len(got) != 1 || got[0].Path != "pr?number=1" {
		t.Errorf("told %+v, want only the answer that was given", got)
	}
}
