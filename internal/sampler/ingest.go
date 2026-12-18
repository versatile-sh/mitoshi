package sampler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

const (
	ingestEvery = 5 * time.Second
	ingestQueue = 1024
)

type ingest struct {
	url    string
	tokens TokenSource
	client *http.Client
	now    func() time.Time
	every  time.Duration
	warn   io.Writer
	max    int
	mu     sync.Mutex
	queue  []model.Sample
	last   time.Time
	failed bool
	kick   chan struct{}
	stop   chan struct{}
	done   chan struct{}
}

// NewIngestRelay returns a Relay that POSTs NDJSON batches to endpoint/api/ingest every 5 s, dropping the oldest samples when the queue is full.
func NewIngestRelay(endpoint string, tokens TokenSource, client *http.Client, now func() time.Time, warn io.Writer) Relay {
	r := newIngest(endpoint, tokens, client, now, warn)
	go r.worker()
	return r
}

func newIngest(endpoint string, tokens TokenSource, client *http.Client, now func() time.Time, warn io.Writer) *ingest {
	return &ingest{
		url: strings.TrimRight(endpoint, "/") + "/api/ingest", tokens: tokens, client: client, now: now, every: ingestEvery,
		warn: warn, max: ingestQueue, last: now(), kick: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}),
	}
}

func (r *ingest) worker() {
	defer close(r.done)
	for {
		select {
		case <-r.kick:
			r.flush(context.Background())
		case <-r.stop:
			return
		}
	}
}

func (r *ingest) Push(s model.Sample) {
	r.mu.Lock()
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
	if err := r.post(ctx, batch); err != nil {
		r.requeue(batch)
		r.mu.Lock()
		first := !r.failed
		r.failed = true
		r.mu.Unlock()
		if first {
			warnf(r.warn, "ingest push failed: %v", err)
		}
		return
	}
	r.mu.Lock()
	r.failed = false
	r.mu.Unlock()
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url, &body)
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
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}
