package sampler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	testsEvery    = 2 * time.Second
	testsMaxEvery = time.Minute
	testsMaxQueue = 4 * model.MaxBatchResults
)

type testsState struct {
	mu      sync.Mutex
	pending *model.TestBatch
	every   time.Duration
	nextAt  time.Time
	denied  int
	off     bool
	failed  bool
}

func (r *ingest) testsURL() string { return r.url + "/tests" + r.query }

// PushTests queues the latest per-test batch; the running set and counters of a queued batch are replaced and finished results accumulate.
func (r *ingest) PushTests(b model.TestBatch) {
	s := &r.tests
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.off {
		return
	}
	s.pending = mergeBatch(s.pending, b)
}

func mergeBatch(have *model.TestBatch, b model.TestBatch) *model.TestBatch {
	if have == nil {
		out := b
		out.Finished = slices.Clone(b.Finished)
		return &out
	}
	finished := append(have.Finished, b.Finished...)
	*have = b
	have.Finished = finished
	for len(have.Finished) > testsMaxQueue {
		i := slices.IndexFunc(have.Finished, func(t model.TestResult) bool { return t.Outcome != model.OutcomeFail })
		if i < 0 {
			i = 0
		}
		have.Finished = slices.Delete(have.Finished, i, i+1)
	}
	return have
}

func (r *ingest) flushTests(ctx context.Context, final bool) {
	s := &r.tests
	s.mu.Lock()
	if s.pending == nil || s.off || (!final && r.now().Before(s.nextAt)) {
		s.mu.Unlock()
		return
	}
	batch := s.pending
	s.pending = nil
	s.mu.Unlock()
	err := r.postTests(ctx, *batch)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		s.denied, s.every, s.failed = 0, 0, false
		return
	}
	if s.pending == nil {
		s.pending = batch
	} else {
		s.pending = mergeBatch(batch, *s.pending)
	}
	var se statusError
	if errors.As(err, &se) && se.permanent() && int(se) != http.StatusConflict && int(se) != http.StatusUnprocessableEntity {
		s.denied++
		if s.denied >= ingestMaxDeny {
			s.off, s.pending = true, nil
			warnf(r.warn, "per-test relay stopped: the server answered %d %d times in a row; it may predate per-test data, samples keep flowing", int(se), s.denied)
			return
		}
	}
	s.every = min(max(s.every, testsEvery)*2, testsMaxEvery)
	s.nextAt = r.now().Add(s.every)
	if !s.failed {
		s.failed = true
		warnf(r.warn, "per-test push failed: %v", err)
	}
}

func (r *ingest) postTests(ctx context.Context, b model.TestBatch) error {
	ctx, cancel := context.WithTimeout(ctx, ingestTimeout)
	defer cancel()
	token, err := r.tokens.Token(ctx)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.testsURL(), bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.client.Do(req)
	if err != nil {
		return fmt.Errorf("request failed")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode/100 != 2 {
		return statusError(resp.StatusCode)
	}
	return nil
}
