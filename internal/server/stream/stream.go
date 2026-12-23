// Package stream serves the live server-sent events feed of runs, of run views and of what the open pages are told.
package stream

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/follow"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/answers"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

// Authorizer admits a caller to read a repository, writing the problem response when it refuses.
type Authorizer interface {
	Authorize(w http.ResponseWriter, r *http.Request, repo string, actions ...rbac.Action) bool
}

// Config carries what the stream handler reads from the server. Follows hears of the runs that the person of a request follows.
type Config struct {
	G          *guard.Guard
	Authz      Authorizer
	Hub        core.Hub
	Answers    *answers.Service
	Follows    func(r *http.Request) *follow.Sub
	Metrics    *obs.Metrics
	Log        *slog.Logger
	Now        func() time.Time
	AuthOn     bool
	MaxStreams int
	PingEvery  time.Duration
}

type deps struct {
	Hub     core.Hub
	Answers *answers.Service
	Follows func(r *http.Request) *follow.Sub
}

type opt struct {
	AuthOn     bool
	MaxStreams int
	PingEvery  time.Duration
}

// Handlers serve GET /api/stream.
type Handlers struct {
	G       *guard.Guard
	authz   Authorizer
	deps    deps
	opt     opt
	metrics *obs.Metrics
	log     *slog.Logger
	now     func() time.Time
	pages   atomic.Int64
}

// New builds the stream handlers.
func New(c Config) *Handlers {
	return &Handlers{
		G:       c.G,
		authz:   c.Authz,
		deps:    deps{Hub: c.Hub, Answers: c.Answers, Follows: c.Follows},
		opt:     opt{AuthOn: c.AuthOn, MaxStreams: c.MaxStreams, PingEvery: c.PingEvery},
		metrics: c.Metrics,
		log:     c.Log,
		now:     c.Now,
	}
}

// Mount registers the stream route.
func (s *Handlers) Mount(r httpx.Router) {
	r.HandleFunc("GET /api/stream", s.Stream)
}

func (s *Handlers) snapshot(ctx context.Context, repo string, id int64, attempt int) (model.Event, error) {
	now, ctx := s.now(), github.WithStale(ctx)
	if id == 0 {
		return model.Event{T: now, Type: model.EventRuns, Data: nonNilRuns(s.runs(ctx, repo))}, nil
	}
	v, err := s.deps.Hub.View(ctx, repo, id, attempt)
	if err != nil {
		return model.Event{}, err
	}
	ref := v.Run.RunRef
	return model.Event{Rev: v.Rev, T: now, Type: model.EventRunView, Run: &ref, Data: v}, nil
}

func (s *Handlers) runs(ctx context.Context, repo string) []model.RunSummary {
	if hub, ok := s.deps.Hub.(core.Lister); ok {
		return hub.List(ctx, repo)
	}
	return s.deps.Hub.Runs(repo)
}

func nonNilRuns(r []model.RunSummary) []model.RunSummary {
	if r == nil {
		return []model.RunSummary{}
	}
	return r
}

func writeEvent(w http.ResponseWriter, ev model.Event) error {
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	if ev.Seq > 0 {
		if _, err := fmt.Fprintf(w, "id: %s\n", strconv.FormatInt(ev.Seq, 10)); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(w, "data: %s\n\n", b)
	return err
}

func (s *Handlers) join(w http.ResponseWriter, r *http.Request, count *atomic.Int64, limit int) bool {
	if count.Add(1) > int64(limit) {
		count.Add(-1)
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "too many streams")
		return false
	}
	return true
}

func begin(w http.ResponseWriter) *http.ResponseController {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	return rc
}

func comment(w http.ResponseWriter, rc *http.ResponseController, text string) error {
	if _, err := fmt.Fprint(w, ": "+text+"\n\n"); err != nil {
		return err
	}
	return rc.Flush()
}

func (s *Handlers) tell(w http.ResponseWriter, r *http.Request, rc *http.ResponseController, told *trail.Sub) error {
	for _, ev := range told.Take() {
		if !s.mayKnow(r, ev.Path) {
			continue
		}
		if err := writeEvent(w, answers.EventOf(ev, s.now())); err != nil {
			return err
		}
	}
	return rc.Flush()
}

func (s *Handlers) followsOf(r *http.Request) *follow.Sub {
	if s.deps.Follows == nil {
		return nil
	}
	return s.deps.Follows(r)
}

func (s *Handlers) tellFollows(w http.ResponseWriter, rc *http.ResponseController) error {
	if err := writeEvent(w, model.Event{T: s.now(), Type: model.EventFollows}); err != nil {
		return err
	}
	return rc.Flush()
}

func (s *Handlers) mayKnow(r *http.Request, path string) bool {
	_, query, _ := strings.Cut(path, "?")
	q, err := url.ParseQuery(query)
	if err != nil || !s.opt.AuthOn || !q.Has("repo") {
		return err == nil
	}
	code, _ := s.G.CheckWith(r, q.Get("repo"), false, rbac.ActionReadRuns)
	return code == 0
}

func (s *Handlers) pageStream(w http.ResponseWriter, r *http.Request) {
	reader, page := s.deps.Answers.Reader(r)
	if !page {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
		return
	}
	if !s.join(w, r, &s.pages, max(s.opt.MaxStreams/2, 1)) {
		return
	}
	defer s.pages.Add(-1)
	if !s.join(w, r, &s.metrics.Streams, s.opt.MaxStreams) {
		return
	}
	defer s.metrics.Streams.Add(-1)
	told := s.deps.Answers.Subscribe(reader)
	defer told.Close()
	followed := s.followsOf(r)
	defer followed.Close()
	rc := begin(w)
	if comment(w, rc, "open") != nil {
		return
	}
	ping := time.NewTicker(s.opt.PingEvery)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-told.Ready():
			if s.tell(w, r, rc, told) != nil {
				return
			}
		case <-followed.Ready():
			if s.tellFollows(w, rc) != nil {
				return
			}
		case <-ping.C:
			if now, still := s.deps.Answers.Reader(r); !still || now != reader || comment(w, rc, "ping") != nil {
				return
			}
		}
	}
}

// Stream serves one SSE subscription to the run list or a single run view, together with what the page is told about its answers and the followed runs; with answers=true it carries only the latter two.
// It waits for what comes, so there is no reading it ahead.
func (s *Handlers) Stream(w http.ResponseWriter, r *http.Request) {
	if ahead.Miss(r.Context()) {
		return
	}
	q := r.URL.Query()
	if q.Get("answers") == "true" {
		s.pageStream(w, r)
		return
	}
	repo := q.Get("repo")
	if !s.authz.Authorize(w, r, repo, rbac.ActionReadRuns, rbac.ActionReadSamples, rbac.ActionReadAnalysis) {
		return
	}
	var id int64
	var attempt int
	if q.Has("id") {
		var ok bool
		if _, id, attempt, ok = api.RunParams(w, r, httpx.PlainFail); !ok {
			return
		}
	}
	if !s.join(w, r, &s.metrics.Streams, s.opt.MaxStreams) {
		return
	}
	defer s.metrics.Streams.Add(-1)
	ch, cancel := s.deps.Hub.Subscribe(repo, id)
	defer cancel()
	var told *trail.Sub
	var ready <-chan struct{}
	if reader, page := s.deps.Answers.Reader(r); page {
		told = s.deps.Answers.Subscribe(reader)
		defer told.Close()
		ready = told.Ready()
	}
	followed := s.followsOf(r)
	defer followed.Close()
	first, err := s.snapshot(r.Context(), repo, id, attempt)
	if err != nil {
		s.log.Warn("snapshot failed", "repo", repo, "run", id, "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusBadGateway, "run unavailable")
		return
	}
	rc := begin(w)
	if writeEvent(w, first) != nil || rc.Flush() != nil {
		return
	}
	ping := time.NewTicker(s.opt.PingEvery)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			if id != 0 && ev.Type == model.EventRunView && ev.Rev < first.Rev {
				continue
			}
			if writeEvent(w, ev) != nil || rc.Flush() != nil {
				return
			}
		case <-ready:
			if s.tell(w, r, rc, told) != nil {
				return
			}
		case <-followed.Ready():
			if s.tellFollows(w, rc) != nil {
				return
			}
		case <-ping.C:
			if s.streamRevoked(r, repo) || comment(w, rc, "ping") != nil {
				return
			}
		}
	}
}

func (s *Handlers) streamRevoked(r *http.Request, repo string) bool {
	if !s.opt.AuthOn {
		return false
	}
	code, _ := s.G.CheckWith(r, repo, false, rbac.ActionReadRuns, rbac.ActionReadSamples, rbac.ActionReadAnalysis)
	return code != 0
}
