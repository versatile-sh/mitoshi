package trail

import (
	"context"
	"slices"
	"sync"
	"time"
)

// Made is what a value that is kept for a while was made from; the zero Made is a value that nothing can change.
type Made struct {
	pieces []uint64
	at     time.Time
	since  uint64
	more   bool
}

type makingKey struct{}

type making struct {
	outer *making

	mu     sync.Mutex
	pieces map[uint64]struct{}
	at     time.Time
	since  uint64
	more   bool
}

func makingOf(ctx context.Context) *making {
	m, _ := ctx.Value(makingKey{}).(*making)
	return m
}

// Making also records what is read under the returned context for a value that is going to be kept; the func returns that record.
func Making(ctx context.Context) (context.Context, func() Made) {
	m := &making{outer: makingOf(ctx), pieces: map[uint64]struct{}{}, since: moments.Load()}
	return context.WithValue(ctx, makingKey{}, m), func() Made {
		m.mu.Lock()
		defer m.mu.Unlock()
		out := Made{pieces: make([]uint64, 0, len(m.pieces)), at: m.at, since: m.since, more: m.more}
		for piece := range m.pieces {
			out.pieces = append(out.pieces, piece)
		}
		return out
	}
}

func (m *making) use(at time.Time, pieces ...uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.at = older(m.at, at)
	for _, piece := range pieces {
		if _, known := m.pieces[piece]; !known && len(m.pieces) >= maxPieces {
			m.more = true
			return
		}
		m.pieces[piece] = struct{}{}
	}
}

// Take records for the answer under ctx what the kept value was made from. It is false when some of that has changed since: the value has to be made again.
func (m Made) Take(ctx context.Context) bool {
	if len(m.pieces) == 0 {
		return true
	}
	if t := from(ctx); t != nil && !t.take(m, joiningOf(ctx)) {
		return false
	}
	for outer := makingOf(ctx); outer != nil; outer = outer.outer {
		outer.use(m.at, m.pieces...)
	}
	return true
}

// Note is Take for a value that is shown in any case, as one that was made just now: when something of it changed meanwhile, the reader is told to read again.
func (m Made) Note(ctx context.Context) {
	if m.Take(ctx) {
		return
	}
	for outer := makingOf(ctx); outer != nil; outer = outer.outer {
		outer.use(m.at, m.pieces...)
		outer.mu.Lock()
		outer.since = min(outer.since, m.since)
		outer.mu.Unlock()
	}
	t, j := from(ctx), joiningOf(ctx)
	j.use(m.at, m.pieces...)
	now := t.b.now()
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if j == nil {
		t.record(m, now)
	}
	t.a.change(now)
}

func (t *Trail) take(m Made, j *joining) bool {
	j.use(m.at, m.pieces...)
	now := t.b.now()
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if t.b.changedSince(m) {
		return false
	}
	if j == nil {
		t.record(m, now)
	}
	return true
}

func (t *Trail) record(m Made, now time.Time) {
	t.at = older(t.at, m.at)
	for _, piece := range m.pieces {
		t.a.use(piece, now)
	}
}

func (b *Board) changedSince(m Made) bool {
	if m.since < b.floor || m.more && b.last > m.since {
		return true
	}
	return slices.ContainsFunc(m.pieces, func(piece uint64) bool { return b.changes[piece] > m.since })
}
