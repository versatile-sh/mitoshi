// Package queue is a durable job queue: leases, retries with backoff and dead letters behind one port.
//
// Handlers must be idempotent. A job is delivered at least once: a worker that dies, or loses
// its lease to a slow heartbeat, has its job run again by another worker. A handler runs with
// store.WithTenant(job.Tenant) unless the job is a system job. The jobs table is a system table:
// its rows carry ids and opaque payloads, never run content, and are reachable only with the
// system scope, so workers re-enter a tenant through the context rather than through row-level security.
package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/redact"
)

const (
	// DefaultQueue is the queue name of a Spec that names none.
	DefaultQueue = "default"
	// SystemTenant is the tenant of jobs that act on no tenant.
	SystemTenant = "_system"
	// MaxPayload is the largest job payload in bytes.
	MaxPayload = 64 << 10

	maxName       = 100
	maxDedupe     = 200
	maxErrorLen   = 1024
	deadRetention = 14 * 24 * time.Hour
)

var (
	// ErrPayloadTooLarge reports a payload over MaxPayload.
	ErrPayloadTooLarge = errors.New("queue: payload exceeds the cap; store the data elsewhere and enqueue its id")
	// ErrInvalidSpec reports a Spec the queue refuses to store.
	ErrInvalidSpec = errors.New("queue: invalid job")
	// ErrRunning reports a change to a queue whose workers already started.
	ErrRunning = errors.New("queue: workers already started")
)

// State is where a stored job is in its life; a job that succeeds is deleted.
type State string

// The states of a stored job.
const (
	Queued  State = "queued"
	Running State = "running"
	Dead    State = "dead"
)

// Spec describes a job to enqueue; zero fields take the defaults.
type Spec struct {
	Queue       string
	Tenant      string
	Kind        string
	Payload     json.RawMessage
	DedupeKey   string
	Priority    int
	RunAt       time.Time
	MaxAttempts int
}

// Job is a claimed or listed job; Attempt counts the runs including the current one.
type Job struct {
	ID          int64
	Queue       string
	Tenant      string
	Kind        string
	Payload     json.RawMessage
	Attempt     int
	MaxAttempts int
	LastError   string
}

// Depth counts the stored jobs of one queue in one state.
type Depth struct {
	Queue string
	State State
	Count int
}

// Handler runs one job; a nil return deletes it, an error retries it with backoff, and Permanent sends it to the dead letters.
type Handler func(ctx context.Context, job Job) error

// Queue stores jobs and runs their handlers.
type Queue interface {
	// Enqueue stores a job and reports false when a live job already has the same queue and dedupe key.
	Enqueue(ctx context.Context, s Spec) (bool, error)
	// Handle registers the handler of a kind; it must be called before Run.
	Handle(kind string, h Handler) error
	// Run claims and runs jobs of the registered kinds until ctx ends, then waits for the running handlers.
	Run(ctx context.Context) error
	// Stats counts the stored jobs by queue and state.
	Stats(ctx context.Context) ([]Depth, error)
	// Dead lists up to limit dead jobs, newest first.
	Dead(ctx context.Context, limit int) ([]Job, error)
	// Retry puts a dead job back in the queue with its attempts reset; it reports false when no such dead job exists.
	Retry(ctx context.Context, id int64) (bool, error)
	// WriteMetrics writes the Prometheus text of the queue metrics.
	WriteMetrics(w io.Writer)
}

// Config tunes workers, leases and retries; a zero field selects its default.
type Config struct {
	Workers     int
	Lease       time.Duration
	Poll        time.Duration
	MaxAttempts int
	BaseBackoff time.Duration
	MaxBackoff  time.Duration
	Now         func() time.Time
}

func (c Config) withDefaults() Config {
	if c.Workers <= 0 {
		c.Workers = 4
	}
	if c.Lease <= 0 {
		c.Lease = time.Minute
	}
	if c.Poll <= 0 {
		c.Poll = 5 * time.Second
	}
	if c.MaxAttempts <= 0 {
		c.MaxAttempts = 5
	}
	if c.BaseBackoff <= 0 {
		c.BaseBackoff = 5 * time.Second
	}
	if c.MaxBackoff <= 0 {
		c.MaxBackoff = time.Hour
	}
	if c.MaxBackoff < c.BaseBackoff {
		c.MaxBackoff = c.BaseBackoff
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return c
}

func (c Config) backoff(attempt int) time.Duration {
	d := c.BaseBackoff
	for i := 1; i < attempt && d < c.MaxBackoff; i++ {
		d *= 2
	}
	return min(d, c.MaxBackoff)
}

type permanent struct{ err error }

func (p permanent) Error() string { return p.err.Error() }
func (p permanent) Unwrap() error { return p.err }

// Permanent marks err so the job goes straight to the dead letters instead of retrying.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return permanent{err: err}
}

// IsPermanent reports whether err was marked with Permanent.
func IsPermanent(err error) bool {
	var p permanent
	return errors.As(err, &p)
}

func (s Spec) normalized(c Config) (Spec, error) {
	if s.Queue == "" {
		s.Queue = DefaultQueue
	}
	s.Tenant = strings.ToLower(strings.TrimSpace(s.Tenant))
	if s.Tenant == "" {
		s.Tenant = SystemTenant
	}
	if s.Kind == "" || len(s.Kind) > maxName || len(s.Queue) > maxName || len(s.Tenant) > maxName || len(s.DedupeKey) > maxDedupe {
		return s, fmt.Errorf("%w: kind, queue, tenant and dedupe key must be set and short", ErrInvalidSpec)
	}
	if len(s.Payload) == 0 {
		s.Payload = json.RawMessage(`{}`)
	}
	if len(s.Payload) > MaxPayload {
		return s, ErrPayloadTooLarge
	}
	if !json.Valid(s.Payload) {
		return s, fmt.Errorf("%w: payload is not JSON", ErrInvalidSpec)
	}
	if s.MaxAttempts <= 0 {
		s.MaxAttempts = c.MaxAttempts
	}
	return s, nil
}

func clip(msg string) string {
	msg = redact.Redact(msg)
	if len(msg) > maxErrorLen {
		return strings.ToValidUTF8(msg[:maxErrorLen], "")
	}
	return msg
}
