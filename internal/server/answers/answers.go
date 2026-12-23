// Package answers lets the reads of a page be answered at once by what is held, and tells the page once the checks behind an answer are done.
package answers

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

// Header is the request header with which a page says how its answer has to be made; without it what is held answers and GitHub is asked behind it.
const Header = "Mitoshi-Read"

// Values of Header.
const (
	// Fresh asks GitHub before the answer: a person pressed refresh.
	Fresh = "fresh"
	// Held asks GitHub only for what is missing: the page was told that what is held has changed.
	Held = "held"
	// Ahead is Held for what nobody opened yet: when something is missing the answer is a 204 with HeldHeader, and GitHub is not asked.
	Ahead = "ahead"
)

// HeldHeader is the response header that says "no" on the 204 of a read ahead that could not be answered from what is held.
// A 204 without it is the answer of a route that has nothing to say.
const HeldHeader = "Mitoshi-Held"

// UnreadHeader is the response header that says why the runs of a repository of the answer are not known yet, as model.RepoCard.Unread does.
// Retry-After then tells in how many seconds to ask again, and is left out where that would end the same.
const UnreadHeader = "Mitoshi-Unread"

const apiPrefix = "/api/"

// Pressed reports whether r was sent because a person pressed refresh, and not by a timer.
func Pressed(r *http.Request) bool { return r.Header.Get(Header) == Fresh }

var toldEveryStep = map[string]bool{
	"GET /api/run":         true,
	"GET /api/run/samples": true,
	"GET /api/runs":        true,
	"GET /api/pr":          true,
	"GET /api/pr/runs":     true,
	"GET /api/queue":       true,
}

// Reader names the person whose page sends r; ok is false for a caller without a page, such as a token.
type Reader func(r *http.Request) (name string, ok bool)

// Service remembers which page got which answer.
type Service struct {
	board  *trail.Board
	reader Reader
}

// New returns a Service that records on board.
func New(board *trail.Board, reader Reader) *Service { return &Service{board: board, reader: reader} }

// Reader names the person whose page sends r, as the Reader given to New does.
func (s *Service) Reader(r *http.Request) (string, bool) { return s.reader(r) }

// Subscribe starts to receive what the pages of reader are told.
func (s *Service) Subscribe(reader string) *trail.Sub { return s.board.Subscribe(reader) }

// Router returns a router on next whose GET routes are answered at once by what is held.
func (s *Service) Router(next httpx.Router) httpx.Router { return router{next: next, s: s} }

type router struct {
	next httpx.Router
	s    *Service
}

func (m router) Handle(pattern string, h http.Handler) {
	if strings.HasPrefix(pattern, "GET ") {
		h = m.s.read(h, toldEveryStep[pattern])
	}
	m.next.Handle(pattern, h)
}

func (m router) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	m.Handle(pattern, http.HandlerFunc(h))
}

func (s *Service) read(next http.Handler, progress bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, page := s.reader(r)
		path := ""
		if page {
			path = PathOf(r)
		}
		ctx, open := s.board.Open(modeOf(r), name, path)
		if !progress {
			ctx = model.WithoutSteps(ctx)
		}
		defer func() {
			if ahead.Missed(ctx) {
				open.Drop()
			} else {
				open.Close()
			}
		}()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// PathOf is the address of r as its page asked for it, without what stands before /api/.
func PathOf(r *http.Request) string {
	_, path, _ := strings.Cut(r.RequestURI, apiPrefix)
	return path
}

func modeOf(r *http.Request) context.Context {
	switch r.Header.Get(Header) {
	case Fresh:
		return github.WithAsk(r.Context())
	case Held, Ahead:
		return github.WithHeld(r.Context())
	}
	return github.WithStale(r.Context())
}

// Told is the data of an answer event: the checks behind the answer to Path are done, and Changed asks to read it again.
type Told struct {
	Path    string     `json:"path"`
	At      *time.Time `json:"at,omitempty"`
	Changed bool       `json:"changed"`
}

// EventOf returns ev as an event of the live stream, at the time now.
func EventOf(ev trail.Event, now time.Time) model.Event {
	told := Told{Path: ev.Path, Changed: ev.Changed}
	if !ev.At.IsZero() {
		told.At = &ev.At
	}
	return model.Event{T: now, Type: model.EventAnswer, Data: told}
}
