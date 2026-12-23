package github

import (
	"context"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/junit"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	testsAtOnce    = 2
	maxTestsAtOnce = 8 << 20
)

type testRead struct {
	a      wireRunArtifact
	report bool
	skip   string
	holds  int64
	got    artifactRead
	err    error
	slot   turn
	parse  turn
	done   chan struct{}
}

func (r *testRead) ask(ctx context.Context, size int64) error {
	if size > junit.MaxArtifactBytes {
		return r.decode(ctx)
	}
	return r.slot.take(ctx)
}

func (r *testRead) decode(ctx context.Context) error {
	if err := r.slot.take(ctx); err != nil {
		return err
	}
	return r.parse.take(ctx)
}

func (r *testRead) free() {
	r.parse.free()
	r.slot.free()
}

type testReads struct {
	d          *DiagSource
	repo, base string
	globs      []string
	left       []wireRunArtifact
	waits      *testRead
	open       []*testRead
	reads      int
	parsing    chan struct{}
}

func (q *testReads) next(ctx context.Context) *testRead {
	for r := q.take(ctx); r != nil; r = q.take(ctx) {
		if !q.fits(r) {
			q.waits = r
			break
		}
		q.read(ctx, r)
		q.open = append(q.open, r)
	}
	if len(q.open) == 0 {
		return nil
	}
	r := q.open[0]
	q.open = q.open[1:]
	<-r.done
	return r
}

func (q *testReads) finish() {
	for _, r := range q.open {
		<-r.done
	}
}

func (q *testReads) fits(next *testRead) bool {
	places, held := 0, next.holds
	for _, r := range q.open {
		if r.skip == "" {
			places, held = places+1, held+r.holds
		}
	}
	return next.skip != "" || places == 0 || places < testsAtOnce && held <= maxTestsAtOnce
}

func (q *testReads) take(ctx context.Context) *testRead {
	if r := q.waits; r != nil {
		q.waits = nil
		return r
	}
	for len(q.left) > 0 {
		a := q.left[0]
		q.left = q.left[1:]
		if r := q.look(ctx, a); r != nil {
			return r
		}
	}
	return nil
}

func (q *testReads) look(ctx context.Context, a wireRunArtifact) *testRead {
	r := &testRead{a: a, report: MatchArtifact(q.globs, a.Name), slot: q.d.place(), parse: turn{slots: q.parsing}, done: make(chan struct{})}
	sampler := strings.HasPrefix(strings.ToLower(a.Name), samplesArtifact)
	if !r.report && !sampler {
		return nil
	}
	got, saved := q.d.savedTests(ctx, q.repo, a.ID, r)
	r.free()
	counted := !sampler || !model.EveryJobTests(ctx)
	switch {
	case a.Expired:
		r.skip = model.SkipExpired
	case !saved && a.Size > maxScanArtifact, sampler && a.Size > junit.MaxArtifactBytes:
		r.skip = model.SkipTooLarge
	case saved:
		r.got = got
	case counted && q.reads >= maxArtifactReads:
		r.skip = model.SkipTooManyArtifacts
	default:
		if counted {
			q.reads++
		}
		r.holds = max(a.Size, 1)
	}
	return r
}

func (q *testReads) read(ctx context.Context, r *testRead) {
	if r.holds == 0 {
		close(r.done)
		return
	}
	go func() {
		defer close(r.done)
		defer r.free()
		r.got, r.err = q.d.artifactTests(ctx, q.repo, q.base, r.a, r)
	}()
}
