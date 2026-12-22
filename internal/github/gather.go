package github

import (
	"context"
	"errors"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxShared = 8 << 20

var (
	errCrowded = errors.New("github: another large run is being read")

	e2eLarge = make(chan struct{}, 1)
)

func (d *DiagSource) gather(ctx context.Context, repo, base string, wanted []upload, large *turn) (*e2ereport.Run, []model.CoverageNote, error) {
	held, notes, err := d.gatherOnce(ctx, repo, base, wanted, large)
	if errors.Is(err, errCrowded) {
		if err := large.take(ctx); err != nil {
			return nil, nil, err
		}
		return d.gatherOnce(ctx, repo, base, wanted, large)
	}
	return held, notes, err
}

func (d *DiagSource) gatherOnce(ctx context.Context, repo, base string, wanted []upload, large *turn) (*e2ereport.Run, []model.CoverageNote, error) {
	reading, stop := context.WithCancel(ctx)
	defer stop()
	var notes []model.CoverageNote
	held, after, crowded := e2ereport.NewRun(), len(wanted), false
	for j := range d.readInOrder(reading, repo, base, wanted) {
		after--
		<-j.done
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
		j.turn.free()
	}
	switch {
	case ctx.Err() != nil:
		return nil, nil, ctx.Err()
	case crowded:
		return nil, nil, errCrowded
	}
	return held, notes, nil
}
