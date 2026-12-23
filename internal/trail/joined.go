package trail

import (
	"context"
	"encoding/binary"
	"slices"
	"sort"
	"sync"
	"time"
	"unique"
)

const (
	maxSets    = 4
	pieceBytes = 8
	restPer    = 5 * time.Millisecond
	restMost   = 5 * time.Second
	patience   = time.Second
)

type set = unique.Handle[string]

type joined struct {
	set   set
	dated bool
}

type joinKey struct{}

type joining struct {
	mu     sync.Mutex
	pieces []uint64
	at     time.Time
	since  uint64
	dated  bool
}

func joiningOf(ctx context.Context) *joining {
	j, _ := ctx.Value(joinKey{}).(*joining)
	return j
}

func (j *joining) use(at time.Time, pieces ...uint64) {
	if j == nil {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.at = older(j.at, at)
	j.pieces = append(j.pieces, pieces...)
}

func (j *joining) date() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.dated = true
}

// Joined records what is used under the returned context as one set, for an answer over many repositories: however many they are, the reader is told of a change in each.
// Answers that are made from the same pieces share the set. The func ends the record and has to be called before the answer is closed.
func Joined(ctx context.Context) (context.Context, func()) {
	t := from(ctx)
	if t == nil || joiningOf(ctx) != nil {
		return ctx, func() {}
	}
	j := &joining{since: moments.Load()}
	return context.WithValue(ctx, joinKey{}, j), func() {
		j.mu.Lock()
		defer j.mu.Unlock()
		if len(j.pieces) > 0 {
			t.join(j)
		}
	}
}

func setOf(pieces []uint64) set {
	slices.Sort(pieces)
	pieces = slices.Compact(pieces)
	raw := make([]byte, 0, pieceBytes*len(pieces))
	for _, piece := range pieces {
		raw = binary.BigEndian.AppendUint64(raw, piece)
	}
	return unique.Make(string(raw))
}

func holds(s set, piece uint64) bool {
	raw := s.Value()
	at := func(i int) uint64 { return binary.BigEndian.Uint64([]byte(raw[i*pieceBytes : (i+1)*pieceBytes])) }
	n := len(raw) / pieceBytes
	i := sort.Search(n, func(i int) bool { return at(i) >= piece })
	return i < n && at(i) == piece
}

func (t *Trail) join(j *joining) {
	s, now := joined{setOf(j.pieces), j.dated}, t.b.now()
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.at = older(t.at, j.at)
	if !slices.Contains(t.a.sets, s) {
		t.a.sets = append(t.a.sets[max(0, len(t.a.sets)+1-maxSets):], s)
	}
	if t.b.changedSince(Made{pieces: j.pieces, since: j.since}) {
		t.a.change(now)
	}
}

func (a *answer) uses(piece uint64) bool {
	if _, used := a.pieces[piece]; used {
		return true
	}
	if _, waits := a.waiting[piece]; waits {
		return true
	}
	return slices.ContainsFunc(a.sets, func(j joined) bool { return holds(j.set, piece) })
}

func (a *answer) ages(piece uint64) bool {
	if _, dated := a.dated[piece]; dated {
		return true
	}
	return slices.ContainsFunc(a.sets, func(j joined) bool { return j.dated && holds(j.set, piece) })
}

type pace struct {
	since time.Time
	moved time.Time
	wake  time.Time
}

func (a *answer) change(now time.Time) {
	if !a.changed {
		a.pace.since = now
	}
	a.changed, a.checked = true, true
}

func (a *answer) rest() time.Duration {
	most := 0
	for _, j := range a.sets {
		most = max(most, len(j.set.Value())/pieceBytes)
	}
	return min(time.Duration(most)*restPer, restMost)
}

// waits says whether the reader of a is told later. An answer waits for all of its checks; one over many repositories waits a second for them when something changed, as there is always one more that is checked, and is read again every five seconds at most.
func (b *Board) waits(a *answer, now time.Time) bool {
	checks := len(a.waiting) > 0
	if !a.changed || len(a.sets) == 0 {
		return checks
	}
	at := a.pace.moved.Add(a.rest())
	if late := a.pace.since.Add(patience); checks && late.After(at) {
		at = late
	}
	if !at.After(now) {
		a.pace.moved = now
		return false
	}
	if a.pace.wake.IsZero() || at.Before(a.pace.wake) {
		a.pace.wake = at
		time.AfterFunc(at.Sub(now), func() { b.wake(a) })
	}
	return true
}

func (b *Board) wake(a *answer) {
	now := b.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	a.pace.wake = time.Time{}
	b.settle(a, now)
}
