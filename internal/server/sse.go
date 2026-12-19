package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

func (s *Server) snapshot(ctx context.Context, repo string, id int64, attempt int) (model.Event, error) {
	now := s.now()
	if id == 0 {
		return model.Event{T: now, Type: model.EventRuns, Data: nonNilRuns(s.deps.Hub.Runs(repo))}, nil
	}
	v, err := s.deps.Hub.View(ctx, repo, id, attempt)
	if err != nil {
		return model.Event{}, err
	}
	ref := v.Run.RunRef
	return model.Event{Rev: v.Rev, T: now, Type: model.EventRunView, Run: &ref, Data: v}, nil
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

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo := q.Get("repo")
	if !s.api.Authorize(w, r, repo, ActionReadRuns, ActionReadSamples, ActionReadAnalysis) {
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
	if s.metrics.Streams.Add(1) > int64(s.opt.MaxStreams) {
		s.metrics.Streams.Add(-1)
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "too many streams")
		return
	}
	defer s.metrics.Streams.Add(-1)
	ch, cancel := s.deps.Hub.Subscribe(repo, id)
	defer cancel()
	first, err := s.snapshot(r.Context(), repo, id, attempt)
	if err != nil {
		s.log.Warn("snapshot failed", "repo", repo, "run", id, "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusBadGateway, "run unavailable")
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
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
		case <-ping.C:
			if s.streamRevoked(r, repo) {
				return
			}
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

func (s *Server) streamRevoked(r *http.Request, repo string) bool {
	if s.opt.Auth == nil {
		return false
	}
	code, _ := s.checkWith(r, repo, false, ActionReadRuns, ActionReadSamples, ActionReadAnalysis)
	return code != 0
}
