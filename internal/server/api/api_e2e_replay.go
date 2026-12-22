package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/replay"
	"github.com/versatile-sh/mitoshi/internal/server/e2e"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	replayRate   = 40
	replayBurst  = 400
	replayMaxAge = "private, max-age=300"
	notFramed    = "a page of a recording opens only inside Mitoshi"
)

type replayAnswer struct {
	Media string `json:"media"`
	Kind  string `json:"kind"`
	Retry int    `json:"retry"`
	*replay.Replay
}

type replaySource struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

func replayOf(w http.ResponseWriter, r *http.Request) (e2e.ReplayOf, bool) {
	q := r.URL.Query()
	of := e2e.ReplayOf{Test: q.Get("test"), Media: q.Get("media"), Retry: e2e.LastRecorded}
	if !validE2EID(of.Test) || of.Media != "" && !validE2EID(of.Media) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "test must be a test id and media the id of one of its files")
		return of, false
	}
	if q.Has("retry") {
		n, err := strconv.Atoi(q.Get("retry"))
		if err != nil || n < 0 {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid retry")
			return of, false
		}
		of.Retry = n
	}
	return of, true
}

func (s *Handlers) openReplay(w http.ResponseWriter, r *http.Request) (*e2e.Replay, model.Run, bool) {
	of, ok := replayOf(w, r)
	if !ok {
		return nil, model.Run{}, false
	}
	v, ok := s.view(w, r, rbac.ActionReadRuns, rbac.ActionExport)
	if !ok {
		return nil, model.Run{}, false
	}
	if !s.replays.Allow(s.G.RequestActor(r)) {
		httpx.DiagProblem(w, r, http.StatusTooManyRequests, "rate_limited", "Too many requests", "wait a moment before opening more steps", 1)
		return nil, model.Run{}, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), e2eWait)
	defer cancel()
	_ = http.NewResponseController(w).SetWriteDeadline(s.now().Add(e2eMediaDeadline))
	rep, err := s.e2e.Replay(ctx, v.Run, of)
	if err != nil {
		s.replayProblem(w, r, v.Run, err)
		return nil, model.Run{}, false
	}
	return rep, v.Run, true
}

func versionSentence(e *replay.VersionError) string {
	reads := fmt.Sprintf("this server reads the versions %d to %d", e.Oldest, e.Newest)
	if e.Oldest == e.Newest {
		reads = fmt.Sprintf("this server reads version %d", e.Newest)
	}
	switch {
	case e.Version == 0:
		return "the recording does not say which version of the format it has; " + reads
	case e.Tool != "":
		return fmt.Sprintf("Playwright %s wrote version %d of the trace format; %s", e.Tool, e.Version, reads)
	}
	return fmt.Sprintf("the recording has version %d of its format; %s", e.Version, reads)
}

func (s *Handlers) replayProblem(w http.ResponseWriter, r *http.Request, run model.Run, err error) {
	var version *replay.VersionError
	switch {
	case errors.Is(err, e2e.ErrOpening):
		httpx.DiagProblem(w, r, http.StatusServiceUnavailable, "not_ready", "Still fetching", "the recording is still being fetched from its artifact", e2eRetryAfter)
	case errors.Is(err, e2e.ErrNoReplay), errors.Is(err, replay.ErrNotFound):
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	case errors.As(err, &version):
		httpx.DiagProblem(w, r, http.StatusUnsupportedMediaType, "unsupported", "Unknown version", versionSentence(version), 0)
	case errors.Is(err, replay.ErrUnknown):
		httpx.DiagProblem(w, r, http.StatusUnsupportedMediaType, "unsupported", "Not a recording", "the file is neither a trace nor a recording that this server reads", 0)
	case errors.Is(err, replay.ErrDamaged):
		httpx.DiagProblem(w, r, http.StatusUnprocessableEntity, "damaged", "Damaged recording", "the file ends early or holds no step", 0)
	case errors.Is(err, replay.ErrTooLarge):
		httpx.DiagProblem(w, r, http.StatusRequestEntityTooLarge, "too_large", "Too large", "it is over the size this server opens", 0)
	default:
		s.mediaProblem(w, r, run, err)
	}
}

// RunE2EReplay serves the steps, pages, pictures, console and network of one recorded attempt, without the content of any of them.
func (s *Handlers) RunE2EReplay(w http.ResponseWriter, r *http.Request) {
	rep, run, ok := s.openReplay(w, r)
	if !ok {
		return
	}
	defer rep.Release()
	s.G.Audit(r.Context(), s.G.RequestActor(r), "e2e.replay", run.Repo, "run="+strconv.FormatInt(run.ID, 10)+" kind="+rep.Media.Kind)
	httpx.WriteJSON(w, http.StatusOK, replayAnswer{Media: rep.Media.ID, Kind: rep.Media.Kind, Retry: rep.Retry, Replay: rep.Replay()})
}

func (s *Handlers) replayPart(w http.ResponseWriter, r *http.Request, serve func(rep *e2e.Replay, n int) error) {
	n, err := strconv.Atoi(r.URL.Query().Get("n"))
	if err != nil || n < 1 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid n")
		return
	}
	rep, run, ok := s.openReplay(w, r)
	if !ok {
		return
	}
	defer rep.Release()
	if err := serve(rep, n); err != nil {
		s.replayProblem(w, r, run, err)
	}
}

type framedErrors struct {
	http.ResponseWriter
	r    *http.Request
	sent bool
}

func (a *framedErrors) WriteHeader(code int) {
	if code < http.StatusBadRequest {
		a.ResponseWriter.WriteHeader(code)
		return
	}
	a.sent = true
	a.Header().Del("Content-Length")
	httpx.WriteFramed(a.ResponseWriter, a.r, code, replay.PagePolicy, replay.Notice(pageSentence(code)))
}

func (a *framedErrors) Write(p []byte) (int, error) {
	if a.sent {
		return len(p), nil
	}
	return a.ResponseWriter.Write(p)
}

func (a *framedErrors) Unwrap() http.ResponseWriter { return a.ResponseWriter }

func pageSentence(code int) string {
	switch code {
	case http.StatusTooManyRequests:
		return "Too many pages at once. Wait a moment and select the step again."
	case http.StatusServiceUnavailable:
		return "The recording is still being fetched. Select the step again in a moment."
	case http.StatusRequestEntityTooLarge:
		return "This page is too large to show."
	case http.StatusGone:
		return "The artifact that held this page is gone."
	}
	return "This page cannot be shown."
}

// RunE2EReplayPage serves one page of a recording as a document that runs, loads and sends nothing, and that only a frame of the portal shows.
func (s *Handlers) RunE2EReplayPage(w http.ResponseWriter, r *http.Request) {
	if !httpx.Framed(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, notFramed)
		return
	}
	if r.Header.Get("Sec-Fetch-Dest") == "iframe" {
		w = &framedErrors{ResponseWriter: w, r: r}
	}
	s.replayPart(w, r, func(rep *e2e.Replay, n int) error {
		doc, err := rep.Page(n)
		if err != nil {
			return err
		}
		w.Header().Set("Cache-Control", replayMaxAge)
		httpx.WriteFramed(w, r, http.StatusOK, replay.PagePolicy, doc)
		return nil
	})
}

// RunE2EReplayFrame serves one picture of the screen, with the type its bytes say it has.
func (s *Handlers) RunE2EReplayFrame(w http.ResponseWriter, r *http.Request) {
	s.replayPart(w, r, func(rep *e2e.Replay, n int) error {
		raw, kind, err := rep.Frame(n)
		if err != nil {
			return err
		}
		h := w.Header()
		h.Set("Content-Type", kind)
		h.Set("Content-Security-Policy", e2eMediaCSP)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cache-Control", replayMaxAge)
		h.Set("Content-Length", strconv.Itoa(len(raw)))
		_, _ = w.Write(raw)
		return nil
	})
}

// RunE2EReplaySource serves the text of one source file that the recording carries.
func (s *Handlers) RunE2EReplaySource(w http.ResponseWriter, r *http.Request) {
	s.replayPart(w, r, func(rep *e2e.Replay, n int) error {
		text, err := rep.Source(n)
		if err != nil {
			return err
		}
		httpx.WriteJSON(w, http.StatusOK, replaySource{Path: rep.Replay().Files[n-1].Path, Text: text})
		return nil
	})
}

// DemoReplay serves the recording of the demo from files, with the headers that the pages of a real one have.
func DemoReplay(files http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if path.Ext(r.URL.Path) == ".html" {
			if !httpx.Framed(r) {
				httpx.WriteProblem(w, r, http.StatusForbidden, notFramed)
				return
			}
			httpx.FramedHeaders(w.Header(), replay.PagePolicy)
		}
		files.ServeHTTP(w, r)
	})
}
