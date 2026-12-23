package store

import (
	"context"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// QuietLimit is how long no server may have written to a database before the next one takes it for a database that was brought back from a backup.
const QuietLimit = 10 * time.Minute

const (
	beatEvery   = time.Minute
	beatAgain   = 5 * time.Second
	beatTimeout = time.Minute
	beatJump    = 1000

	reasonOlder = "older_than_this_server"
	reasonQuiet = "no_server_for_long"
)

// Behind is a database that a server found as it was some time ago. Certain is true when this server had written to it later; else it was only without a server for longer than QuietLimit.
type Behind struct {
	Settled
	Certain bool
}

// Pulse leaves a sign of life in the database once a minute, and knows by it when the database was brought back from a backup.
type Pulse struct {
	st     *postgres
	behind func(Behind)
	times  atomic.Int64
	mu     sync.Mutex
	last   int64
}

// NewPulse returns the pulse of one server on st, and nil for a store that is not Postgres; behind hears each time that the sessions ended because the database was behind.
func NewPulse(st model.Store, behind func(Behind)) *Pulse {
	p, ok := st.(*postgres)
	if !ok {
		return nil
	}
	return &Pulse{st: p, behind: behind}
}

// Beat writes one sign of life. Before that it ends the sessions of a database that is behind, so a server calls it before it answers anybody.
func (p *Pulse) Beat(ctx context.Context) error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, beatTimeout)
	defer cancel()
	var found *Behind
	var next int64
	err := p.st.db.InTx(ctx, adminTenant, func(tx pgx.Tx) (err error) {
		if found, err = p.look(ctx, tx); err != nil {
			return err
		}
		step := 1
		if found != nil {
			step = beatJump
		}
		return tx.QueryRow(ctx, "UPDATE server_beat SET n = greatest(n, $1) + $2, seen = now() RETURNING n", p.last, step).Scan(&next)
	})
	if err != nil {
		return fmt.Errorf("store: sign of life: %w", err)
	}
	p.last = next
	if found != nil {
		p.times.Add(1)
		p.behind(*found)
	}
	return nil
}

func (p *Pulse) look(ctx context.Context, tx pgx.Tx) (*Behind, error) {
	first, err := tx.Exec(ctx, "INSERT INTO server_beat DEFAULT VALUES ON CONFLICT DO NOTHING")
	if err != nil {
		return nil, err
	}
	var n int64
	var seen time.Time
	var quiet bool
	if err := tx.QueryRow(ctx, "SELECT n, seen, seen < now() - make_interval(secs => $1) FROM server_beat FOR UPDATE", QuietLimit.Seconds()).Scan(&n, &seen, &quiet); err != nil {
		return nil, err
	}
	older := n < p.last
	if !older && (p.last > 0 || !quiet) {
		return nil, nil
	}
	s := settling{action: ActionBehind, actor: "system", before: "reason=" + reasonQuiet}
	if older {
		s.before = "reason=" + reasonOlder
	}
	if first.RowsAffected() == 0 {
		s.until = seen.UTC()
	}
	out, err := s.run(ctx, tx)
	return &Behind{Settled: out, Certain: older}, err
}

// Run writes a sign of life every minute until ctx ends, and sooner after one that failed; onErr hears the first failure of a row of them.
func (p *Pulse) Run(ctx context.Context, onErr func(error)) {
	if p != nil {
		keepBeating(ctx, p.Beat, onErr)
	}
}

func keepBeating(ctx context.Context, beat func(context.Context) error, onErr func(error)) {
	wait := beatEvery
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		err := beat(ctx)
		switch {
		case err == nil:
			wait = beatEvery
		case ctx.Err() == nil && wait == beatEvery:
			onErr(err)
			fallthrough
		default:
			wait = beatAgain
		}
	}
}

// WriteMetrics writes how often this server found its database behind.
func (p *Pulse) WriteMetrics(w io.Writer) {
	if p == nil {
		return
	}
	_, _ = fmt.Fprintf(w, "# HELP mitoshi_database_behind_total Times this server found its database as it was some time ago and ended the sessions.\n# TYPE mitoshi_database_behind_total counter\nmitoshi_database_behind_total %d\n", p.times.Load())
}
