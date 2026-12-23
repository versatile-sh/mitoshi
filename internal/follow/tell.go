package follow

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	sendPatience = 30 * time.Second
	tellAgainIn  = 5 * time.Minute
	tellFor      = time.Hour
)

func (t *tracked) waiting() []string {
	sinks := map[string]bool{}
	for _, row := range t.rows {
		for _, sink := range row.Tell {
			sinks[sink] = true
		}
	}
	return slices.Sorted(maps.Keys(sinks))
}

func (s *Service) tell(ctx context.Context, t *tracked) {
	now := s.cfg.Now()
	s.mu.Lock()
	st, waiting := t.state, t.waiting()
	ready := s.cfg.Send != nil && st.Over() && !now.Before(t.sendAt)
	s.mu.Unlock()
	if !ready || len(waiting) == 0 {
		return
	}
	last := now.Sub(st.SeenEndAt) >= tellFor
	var again, lost []string
	for _, sink := range waiting {
		if ctx.Err() != nil {
			return
		}
		err := s.tellOne(ctx, t, st, sink, last)
		switch {
		case err == nil:
		case last || errors.Is(err, ErrNoSink):
			lost = append(lost, sink)
		default:
			again = append(again, sink)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old := t.unsent
	t.unsent, t.sendAt = "", time.Time{}
	switch {
	case len(again) > 0:
		t.sendAt = s.cfg.Now().Add(tellAgainIn)
		t.unsent = "No message reached " + strings.Join(again, " and ") + " yet, next try at " + s.clock(t.sendAt)
		if t.sendAt.Before(t.next) {
			t.next, t.state.NextAt = t.sendAt, t.sendAt
		}
	case len(lost) > 0:
		t.unsent = "No message reached " + strings.Join(lost, " and ")
	}
	if t.unsent != old && (t.state.Note == "" || t.state.Note == old) {
		t.state.Note, t.saved = t.unsent, time.Time{}
		s.changedLocked(t)
	}
}

func (s *Service) tellOne(ctx context.Context, t *tracked, st model.FollowState, sink string, last bool) error {
	keep := context.WithoutCancel(ctx)
	mine, err := s.pass(t, sink, false, func() (bool, error) { return s.cfg.Store.TakeTell(keep, t.repo, t.id, st.Attempt, sink) })
	if err != nil || !mine || s.cfg.Now().Sub(st.EndedAt) > Keep {
		return err
	}
	send, cancel := context.WithTimeout(keep, sendPatience)
	defer cancel()
	defer context.AfterFunc(ctx, func() { time.AfterFunc(Farewell, cancel) })()
	if err = s.cfg.Send(send, sink, Message{Repo: t.repo, ID: t.id, State: st}); err == nil {
		return nil
	}
	s.cfg.Log.WarnContext(ctx, "a sink was not told how a followed run ended", "sink", sink, "repo", t.repo, "run", t.id, "err", err.Error())
	if last || errors.Is(err, ErrNoSink) {
		return err
	}
	if _, back := s.pass(t, sink, true, func() (bool, error) {
		return true, s.cfg.Store.GiveTell(keep, t.repo, t.id, st.Attempt, sink)
	}); back != nil {
		return back
	}
	return err
}

func (s *Service) pass(t *tracked, sink string, back bool, write func() (bool, error)) (bool, error) {
	s.edit.Lock()
	defer s.edit.Unlock()
	ok, err := write()
	if err != nil || !ok {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for person, row := range t.rows {
		row.Pass(sink, back)
		t.rows[person] = row
	}
	return true, nil
}
