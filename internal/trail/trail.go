// Package trail remembers which pieces every answer of the server was made from, and tells its reader once the checks behind it are done.
package trail

import (
	"context"
	"hash/maphash"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxAnswers  = 1024
	maxPieces   = 512
	maxPath     = 16 << 10
	maxChanges  = 4096
	forgetAfter = 15 * time.Minute
	sweepGap    = time.Minute
	replayFor   = time.Minute
)

var (
	seed    = maphash.MakeSeed()
	moments atomic.Uint64
)

// Outcome is what a check of one piece found.
type Outcome int

// Outcomes of a check: the piece is as it was held, it is another one now, or the check could not be done.
const (
	Same Outcome = iota
	Changed
	Failed
)

// Event tells one reader that every check behind an answer is done; Changed asks to read the answer again, and At is zero when a check failed.
type Event struct {
	Path    string
	At      time.Time
	Changed bool
}

type answerKey struct{ reader, path string }

type answer struct {
	key     answerKey
	seq     uint64
	open    int
	given   bool
	pieces  map[uint64]time.Time
	sets    []joined
	waiting map[uint64]struct{}
	dated   map[uint64]struct{}
	swept   time.Time
	checked bool
	changed bool
	failed  bool
	told    Event
	toldAt  time.Time
	pace    pace
}

// Board holds the answers given lately, at most 1024, with the pieces each was made from, and the pieces that changed lately.
type Board struct {
	now func() time.Time

	mu      sync.Mutex
	seq     uint64
	answers map[answerKey]*answer
	subs    map[*Sub]struct{}
	changes map[uint64]uint64
	floor   uint64
	last    uint64
}

// New returns an empty Board on the given clock.
func New(now func() time.Time) *Board {
	return &Board{now: now, answers: map[answerKey]*answer{}, subs: map[*Sub]struct{}{}, changes: map[uint64]uint64{}}
}

// Trail records one answer while it is made.
type Trail struct {
	b      *Board
	a      *answer
	at     time.Time
	checks map[uint64]struct{}
	seq    uint64
	toldAt time.Time
}

type ctxKey struct{}

// Open starts the record of the answer to path for reader; what is read under the returned context belongs to it until Close.
// With an empty path nobody waits for the answer: it is recorded and forgotten.
func (b *Board) Open(ctx context.Context, reader, path string) (context.Context, *Trail) {
	b.mu.Lock()
	defer b.mu.Unlock()
	key := answerKey{reader, path}
	a := b.answers[key]
	if a == nil {
		a = &answer{key: key, pieces: map[uint64]time.Time{}, waiting: map[uint64]struct{}{}}
		if path != "" && len(path) <= maxPath {
			b.makeRoom()
			b.answers[key] = a
		}
	}
	b.seq++
	a.seq = b.seq
	a.open++
	t := &Trail{b: b, a: a, checks: map[uint64]struct{}{}, seq: b.seq, toldAt: a.toldAt}
	a.toldAt = time.Time{}
	return context.WithValue(ctx, ctxKey{}, t), t
}

func (b *Board) makeRoom() {
	for len(b.answers) >= maxAnswers {
		var oldest *answer
		for _, a := range b.answers {
			if oldest == nil || a.seq < oldest.seq {
				oldest = a
			}
		}
		delete(b.answers, oldest.key)
	}
}

// Close ends the record; the reader is told at once when every check of the answer is already done.
func (t *Trail) Close() {
	now := t.b.now()
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.a.open--
	t.a.given = true
	t.b.settle(t.a, now)
}

// Drop ends the record of an answer that its reader did not get. An earlier answer to the same path stays recorded; without one the reader is told nothing.
func (t *Trail) Drop() {
	now := t.b.now()
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.a.open--
	if !t.a.given {
		if t.a.open == 0 && t.b.answers[t.a.key] == t.a {
			delete(t.b.answers, t.a.key)
		}
		return
	}
	if t.a.seq == t.seq && t.a.toldAt.IsZero() {
		t.a.toldAt = t.toldAt
	}
	t.b.settle(t.a, now)
}

// Without returns ctx with no record, for the reads that stand behind a piece which is recorded itself.
func Without(ctx context.Context) context.Context {
	if from(ctx) != nil {
		ctx = context.WithValue(ctx, ctxKey{}, (*Trail)(nil))
	}
	if makingOf(ctx) != nil {
		ctx = context.WithValue(ctx, makingKey{}, (*making)(nil))
	}
	if joiningOf(ctx) != nil {
		ctx = context.WithValue(ctx, joinKey{}, (*joining)(nil))
	}
	return ctx
}

func from(ctx context.Context) *Trail {
	t, _ := ctx.Value(ctxKey{}).(*Trail)
	return t
}

// Used records that the answer under ctx was made from piece, last confirmed at the given time. The zero time is a piece that cannot change, which needs no record.
// The case of the letters of a piece does not matter, as GitHub names a repository in any.
func Used(ctx context.Context, piece string, at time.Time) {
	if at.IsZero() {
		return
	}
	h := sumOf(piece)
	for m := makingOf(ctx); m != nil; m = m.outer {
		m.use(at, h)
	}
	if j := joiningOf(ctx); j != nil {
		j.use(at, h)
		return
	}
	t := from(ctx)
	if t == nil {
		return
	}
	now := t.b.now()
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.at = older(t.at, at)
	t.a.use(h, now)
}

// Dated is Used for an answer that itself says when piece was last confirmed: its reader has to read again after every check of it.
func Dated(ctx context.Context, piece string, at time.Time) {
	Used(ctx, piece, at)
	t := from(ctx)
	if t == nil || at.IsZero() {
		return
	}
	if j := joiningOf(ctx); j != nil {
		j.date()
		return
	}
	h := sumOf(piece)
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if _, used := t.a.pieces[h]; !used {
		return
	}
	if t.a.dated == nil {
		t.a.dated = map[uint64]struct{}{}
	}
	t.a.dated[h] = struct{}{}
}

func sumOf(piece string) uint64 { return maphash.String(seed, strings.ToLower(piece)) }

func older(a, b time.Time) time.Time {
	if a.IsZero() || !b.IsZero() && b.Before(a) {
		return b
	}
	return a
}

func (a *answer) use(piece uint64, now time.Time) bool {
	if _, known := a.pieces[piece]; !known && len(a.pieces) >= maxPieces {
		if now.Sub(a.swept) < sweepGap {
			return false
		}
		a.swept = now
		maps.DeleteFunc(a.pieces, func(_ uint64, last time.Time) bool { return now.Sub(last) > forgetAfter })
		maps.DeleteFunc(a.dated, func(piece uint64, _ struct{}) bool { _, used := a.pieces[piece]; return !used })
		if len(a.pieces) >= maxPieces {
			return false
		}
	}
	a.pieces[piece] = now
	return true
}

// Checking records that piece is being checked behind the answer under ctx; the caller makes sure that the check cannot end meanwhile.
func Checking(ctx context.Context, piece string) {
	t := from(ctx)
	if t == nil {
		return
	}
	now := t.b.now()
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	h := sumOf(piece)
	if joiningOf(ctx) == nil && !t.a.use(h, now) {
		return
	}
	t.a.waiting[h] = struct{}{}
	t.a.checked = true
	t.checks[h] = struct{}{}
}

// Age returns when the oldest piece of the answer under ctx was last confirmed, zero when none can change, and how many checks go on behind it.
func Age(ctx context.Context) (at time.Time, checks int) {
	t := from(ctx)
	if t == nil {
		return time.Time{}, 0
	}
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	return t.at, len(t.checks)
}

// Checked ends the check of piece, and tells every reader whose answer waited for it or has to be read again.
// The answer under ctx is not told: it has the piece as it is now.
func (b *Board) Checked(ctx context.Context, _, piece string, found Outcome) {
	now, h := b.now(), sumOf(piece)
	var own *answer
	if t := from(ctx); t != nil {
		own = t.a
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if found == Changed {
		b.noteChange(h)
	}
	for _, a := range b.answers {
		if a == own || !a.uses(h) {
			continue
		}
		_, waited := a.waiting[h]
		delete(a.waiting, h)
		if found == Changed || found == Same && a.ages(h) {
			a.change(now)
		}
		if waited && found == Failed {
			a.failed = true
		}
		b.settle(a, now)
	}
}

func (b *Board) noteChange(piece uint64) {
	if len(b.changes) >= maxChanges {
		clear(b.changes)
		b.floor = moments.Load()
	}
	b.last = moments.Add(1)
	b.changes[piece] = b.last
}

func (b *Board) settle(a *answer, now time.Time) {
	if a.open > 0 || !a.checked || b.waits(a, now) {
		return
	}
	ev := Event{Path: a.key.path, At: now, Changed: a.changed}
	if a.failed {
		ev.At = time.Time{}
	}
	a.told, a.toldAt = ev, now
	checks := len(a.waiting) > 0
	a.checked, a.changed, a.failed = checks, false, a.failed && checks
	for s := range b.subs {
		if s.reader == a.key.reader {
			s.add(ev)
		}
	}
}

// Sub receives the events of one reader; events that wait for it are joined by path, so that none is lost.
type Sub struct {
	b      *Board
	reader string
	ready  chan struct{}
	events map[string]Event
}

// Subscribe starts a Sub of reader, which begins with the events of the last minute that no newer answer replaced.
func (b *Board) Subscribe(reader string) *Sub {
	now := b.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	s := &Sub{b: b, reader: reader, ready: make(chan struct{}, 1), events: map[string]Event{}}
	for _, a := range b.answers {
		if a.key.reader == reader && !a.toldAt.IsZero() && now.Sub(a.toldAt) < replayFor {
			s.add(a.told)
		}
	}
	b.subs[s] = struct{}{}
	return s
}

func (s *Sub) add(ev Event) {
	ev.Changed = ev.Changed || s.events[ev.Path].Changed
	s.events[ev.Path] = ev
	select {
	case s.ready <- struct{}{}:
	default:
	}
}

// Ready receives a value when Take has something to return.
func (s *Sub) Ready() <-chan struct{} { return s.ready }

// Take returns the waiting events, ordered by path, and forgets them.
func (s *Sub) Take() []Event {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	out := slices.SortedFunc(maps.Values(s.events), func(x, y Event) int { return strings.Compare(x.Path, y.Path) })
	clear(s.events)
	return out
}

// Close ends the subscription.
func (s *Sub) Close() {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	delete(s.b.subs, s)
}
