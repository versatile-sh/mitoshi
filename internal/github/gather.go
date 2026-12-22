package github

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxShared     = 8 << 20
	e2eDecoders   = 4
	maxWaiting    = 16 << 20
	maxWaitingOne = 1 << 20
	heavyArtifact = 4 << 20
)

var (
	errCrowded = errors.New("github: another large run is being read")

	e2eLarge   = make(chan struct{}, 1)
	e2eSeats   = make(chan struct{}, e2eDecoders)
	e2eWaiting atomic.Int64
)

type permit interface {
	ask(ctx context.Context, size int64) error
	decode(ctx context.Context) error
}

type e2eRead struct {
	a       upload
	got     artifactRead
	err     error
	slot    turn
	seat    turn
	waiting int64
	first   chan struct{}
	done    chan struct{}
}

func newE2ERead(a upload) *e2eRead {
	return &e2eRead{a: a, slot: turn{slots: e2eSlots}, seat: turn{slots: e2eSeats}, first: make(chan struct{}), done: make(chan struct{})}
}

func (j *e2eRead) ask(ctx context.Context, size int64) error {
	if size > heavyArtifact {
		return j.decode(ctx)
	}
	return ctx.Err()
}

func (j *e2eRead) decode(ctx context.Context) error {
	if j.seat.held {
		return nil
	}
	select {
	case j.seat.slots <- struct{}{}:
		j.seat.held = true
	case <-j.first:
	case <-ctx.Done():
	}
	return ctx.Err()
}

func (j *e2eRead) decoded() {
	size := int64(0)
	if j.got.E2E != nil {
		size = int64(j.got.E2E.Weight())
	}
	j.got.Cases, j.got.VTC = nil, nil
	if size <= maxWaitingOne {
		if e2eWaiting.Add(size) <= maxWaiting {
			j.waiting = size
			j.seat.free()
		} else {
			e2eWaiting.Add(-size)
		}
	}
	j.slot.free()
	close(j.done)
}

func (j *e2eRead) wait() {
	close(j.first)
	<-j.done
}

func (j *e2eRead) free() {
	e2eWaiting.Add(-j.waiting)
	j.waiting = 0
	j.seat.free()
}

func (d *DiagSource) gather(ctx context.Context, run model.Run, base string, wanted []upload, large *turn) (*e2ereport.Run, []model.CoverageNote, error) {
	held, notes, err := d.gatherOnce(ctx, run, base, wanted, large)
	if errors.Is(err, errCrowded) {
		if err := large.take(ctx); err != nil {
			return nil, nil, err
		}
		return d.gatherOnce(ctx, run, base, wanted, large)
	}
	return held, notes, err
}

func (d *DiagSource) gatherOnce(ctx context.Context, run model.Run, base string, wanted []upload, large *turn) (*e2ereport.Run, []model.CoverageNote, error) {
	reading, stop := context.WithCancel(ctx)
	defer stop()
	var notes []model.CoverageNote
	held, after, crowded := e2ereport.NewRun(), len(wanted), false
	more := d.readerPass(run.Repo, base, run.ID, maxE2EReads)
	for j := range d.readInOrder(reading, run.Repo, base, wanted) {
		after--
		j.wait()
		if !crowded {
			j.err = more.extend(ctx, j.a.wireRunArtifact, &j.got, j.err)
		}
		switch {
		case crowded:
		case errors.Is(j.err, errTooManyReads):
			notes = append(notes, model.CoverageNote{Reason: model.SkipTooManyArtifacts, Artifact: j.a.Name, Count: 1})
		case j.err != nil:
			notes = append(notes, model.CoverageNote{Reason: skipReason(j.err), Artifact: j.a.Name, Count: 1})
		case j.got.E2E != nil:
			j.got.E2E.CreatedAt, j.got.E2E.ExpiresAt, j.got.E2E.Attempt, j.got.E2E.Earlier = j.a.CreatedAt, j.a.ExpiresAt, j.a.attempt, j.a.earlier
			held.Add(j.got.E2E, after > 0)
			if held.Weight() > maxShared && !large.try() {
				crowded, held = true, nil
				stop()
			}
		}
		j.free()
	}
	switch {
	case ctx.Err() != nil:
		return nil, nil, ctx.Err()
	case crowded:
		return nil, nil, errCrowded
	}
	return held, notes, nil
}
