package sampler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	ingestEvery    = 5 * time.Second
	ingestMaxEvery = time.Minute
	ingestQueue    = 1024
	ingestChunk    = 256
	ingestTimeout  = 15 * time.Second
	ingestMaxDeny  = 5
)

type statusError int

func (e statusError) Error() string { return fmt.Sprintf("status %d", int(e)) }

func (e statusError) permanent() bool {
	c := int(e)
	return c >= 400 && c < 500 && c != http.StatusRequestTimeout && c != http.StatusTooManyRequests
}

type ingest struct {
	url     string
	query   string
	tokens  TokenSource
	client  *http.Client
	now     func() time.Time
	every   time.Duration
	base    time.Duration
	warn    io.Writer
	max     int
	mu      sync.Mutex
	queue   []model.Sample
	last    time.Time
	failed  bool
	lastErr string
	denied  int
	off     bool
	kick    chan struct{}
	stop    chan struct{}
	done    chan struct{}
	tests   testsState
}

// NewIngestRelay returns a Relay that POSTs NDJSON batches to endpoint/api/ingest every 5 s while the job runs.
// It backs off to one minute on failure and drops the oldest samples when the queue is full.
func NewIngestRelay(endpoint string, tokens TokenSource, client *http.Client, now func() time.Time, warn io.Writer) Relay {
	return NewIngestRelayFor(endpoint, "", tokens, client, now, warn)
}

// NewIngestRelayFor is NewIngestRelay with a query string appended to every request, for servers that identify the run by query instead of by OIDC claims.
func NewIngestRelayFor(endpoint, query string, tokens TokenSource, client *http.Client, now func() time.Time, warn io.Writer) Relay {
	r := newIngest(endpoint, tokens, client, now, warn)
	r.query = query
	go r.worker()
	return r
}

func newIngest(endpoint string, tokens TokenSource, client *http.Client, now func() time.Time, warn io.Writer) *ingest {
	return &ingest{
		url: strings.TrimRight(endpoint, "/") + "/api/ingest", tokens: tokens, client: client, now: now, every: ingestEvery, base: ingestEvery,
		warn: warn, max: ingestQueue, last: now(), kick: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}),
	}
}

func (r *ingest) worker() {
	defer close(r.done)
	tick := time.NewTicker(testsEvery)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			r.flushTests(context.Background(), false)
		case <-r.kick:
			r.flush(context.Background())
		case <-r.stop:
			return
		}
	}
}

func (r *ingest) Push(s model.Sample) {
	r.mu.Lock()
	if r.off {
		r.mu.Unlock()
		return
	}
	r.queue = append(r.queue, s)
	if over := len(r.queue) - r.max; over > 0 {
		r.queue = append(r.queue[:0], r.queue[over:]...)
	}
	due := r.now().Sub(r.last) >= r.every
	r.mu.Unlock()
	if due {
		select {
		case r.kick <- struct{}{}:
		default:
		}
	}
}

func (r *ingest) Close(ctx context.Context) {
	close(r.stop)
	<-r.done
	r.flush(ctx)
	r.flushTests(ctx, true)
}

func (r *ingest) flush(ctx context.Context) {
	r.mu.Lock()
	batch := r.queue
	r.queue = nil
	r.last = r.now()
	r.mu.Unlock()
	if len(batch) == 0 {
		return
	}
	for len(batch) > 0 {
		n := min(len(batch), ingestChunk)
		if err := r.post(ctx, batch[:n]); err != nil {
			if r.deny(err) {
				return
			}
			r.requeue(batch)
			r.mu.Lock()
			changed := !r.failed || r.lastErr != err.Error()
			r.failed = true
			r.lastErr = err.Error()
			r.every = min(r.every*2, ingestMaxEvery)
			r.mu.Unlock()
			if changed {
				warnf(r.warn, "ingest push failed: %v", err)
			}
			return
		}
		batch = batch[n:]
	}
	r.mu.Lock()
	r.failed = false
	r.denied = 0
	r.every = r.base
	r.mu.Unlock()
}

func (r *ingest) deny(err error) bool {
	var se statusError
	r.mu.Lock()
	defer r.mu.Unlock()
	if !errors.As(err, &se) || !se.permanent() {
		r.denied = 0
		return false
	}
	r.denied++
	if r.denied < ingestMaxDeny {
		return false
	}
	r.off = true
	r.queue = nil
	warnf(r.warn, "ingest relay stopped: the server answered %d %d times in a row; check the OIDC audience and the repository binding", int(se), r.denied)
	return true
}

func (r *ingest) requeue(batch []model.Sample) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.queue = append(batch, r.queue...)
	if over := len(r.queue) - r.max; over > 0 {
		r.queue = append([]model.Sample(nil), r.queue[over:]...)
	}
}

func (r *ingest) post(ctx context.Context, batch []model.Sample) error {
	ctx, cancel := context.WithTimeout(ctx, ingestTimeout)
	defer cancel()
	token, err := r.tokens.Token(ctx)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	enc := json.NewEncoder(&body)
	for i := range batch {
		if err := enc.Encode(&batch[i]); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url+r.query, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/x-ndjson")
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
