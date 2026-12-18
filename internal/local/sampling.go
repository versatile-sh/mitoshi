package local

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

const pushTimeout = 1500 * time.Millisecond

type sampling struct {
	d       Deps
	ref     model.RunRef
	jobID   int64
	mu      sync.Mutex
	pending []model.Sample
	seq     int64
	badSave bool
	pushOff bool
	stop    chan struct{}
	done    chan struct{}
}

func startSampling(ctx context.Context, d Deps, ref model.RunRef, jobID int64) *sampling {
	s := &sampling{d: d, ref: ref, jobID: jobID, stop: make(chan struct{}), done: make(chan struct{})}
	s.take()
	s.flush(ctx)
	go s.loop(ctx)
	return s
}

func (s *sampling) loop(ctx context.Context) {
	defer close(s.done)
	t := time.NewTicker(s.d.Interval)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			s.take()
			s.flush(ctx)
		case <-s.stop:
			return
		}
	}
}

func (s *sampling) take() {
	now := s.d.Now()
	smp := s.d.Collector.Collect(now)
	if smp.T.IsZero() {
		smp.T = now
	}
	smp.JobID = s.jobID
	s.mu.Lock()
	smp.Seq = s.seq
	s.seq++
	s.pending = append(s.pending, smp)
	s.mu.Unlock()
}

func (s *sampling) flush(ctx context.Context) {
	s.mu.Lock()
	batch := s.pending
	s.pending = nil
	s.mu.Unlock()
	if len(batch) == 0 {
		return
	}
	if s.d.Store != nil {
		if err := s.d.Store.PutSamples(ctx, s.ref, batch); err != nil && !s.badSave {
			s.badSave = true
			fmt.Fprintf(s.d.Stderr, "versatile-actions: cannot record samples: %v\n", err)
		}
	}
	if s.d.Pusher == nil || s.pushOff {
		return
	}
	pctx, cancel := context.WithTimeout(ctx, pushTimeout)
	defer cancel()
	if err := s.d.Pusher.Push(pctx, s.ref, batch); err != nil {
		s.pushOff = true
		if s.d.PushWarn {
			fmt.Fprintf(s.d.Stderr, "versatile-actions: live push to the local server stopped: %v\n", err)
		}
	}
}

func (s *sampling) finish(ctx context.Context) {
	close(s.stop)
	<-s.done
	s.take()
	s.flush(ctx)
	_ = s.d.Collector.Close()
}
