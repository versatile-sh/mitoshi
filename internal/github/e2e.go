package github

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxE2EReads = 64
	e2eReaders  = 4
	uploadGrace = time.Minute
)

var errArtifactPanic = errors.New("github: reading an artifact failed")

var _ model.E2ESource = (*DiagSource)(nil)

// inAttempt reports whether an artifact was uploaded while the given run attempt ran; a rerun keeps the artifacts of earlier attempts.
func inAttempt(run model.Run, at *time.Time) bool {
	if at == nil {
		return true
	}
	if run.Attempt > 1 && run.StartedAt != nil && at.Before(*run.StartedAt) {
		return false
	}
	return run.CompletedAt == nil || !at.After(run.CompletedAt.Add(uploadGrace))
}

// E2EReport reads the browser test reports of one run attempt from the artifacts whose names match globs and merges them.
// What an artifact held is cached by its id, and everything left out is a coverage note.
func (d *DiagSource) E2EReport(ctx context.Context, run model.Run, globs []string) (model.E2ERecord, error) {
	rec := model.E2ERecord{
		Ref: run.RunRef, RunNumber: run.Number, Workflow: run.Workflow, Branch: run.Branch, SHA: run.SHA, At: run.CreatedAt,
		Runs: []model.E2ERunRecord{}, Coverage: []model.CoverageNote{},
	}
	if run.StartedAt != nil {
		rec.At = *run.StartedAt
	}
	base, err := repoPath(run.Repo)
	if err != nil {
		return model.E2ERecord{}, err
	}
	list, left, err := d.listArtifacts(ctx, base, run.ID)
	if err != nil {
		return model.E2ERecord{}, err
	}
	skip := func(reason, name string, n int) {
		rec.Coverage = append(rec.Coverage, model.CoverageNote{Reason: reason, Artifact: name, Count: n})
	}
	if left > 0 {
		skip(model.SkipTooManyArtifacts, "", left)
	}
	type job struct {
		a   wireRunArtifact
		got artifactRead
		err error
	}
	var jobs []*job
	reads := 0
	var wg sync.WaitGroup
	slots := make(chan struct{}, e2eReaders)
	for _, a := range list {
		if !MatchArtifact(globs, a.Name) {
			continue
		}
		switch {
		case !inAttempt(run, a.CreatedAt):
			skip(model.SkipOtherAttempt, a.Name, 1)
			continue
		case a.Expired:
			skip(model.SkipExpired, a.Name, 1)
			continue
		case a.Size > MaxE2EArtifact:
			skip(model.SkipTooLarge, a.Name, 1)
			continue
		}
		j := &job{a: a}
		var cached bool
		if j.got, cached = d.savedTests(ctx, run.Repo, a.ID); !cached {
			if reads++; reads > maxE2EReads {
				skip(model.SkipTooManyArtifacts, a.Name, 1)
				continue
			}
			wg.Go(func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				defer func() {
					if recover() != nil {
						j.err = errArtifactPanic
					}
				}()
				j.got, j.err = d.artifactTests(ctx, run.Repo, base, a)
			})
		}
		jobs = append(jobs, j)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return model.E2ERecord{}, ctx.Err()
	}
	var held []*e2ereport.Artifact
	for _, j := range jobs {
		if j.err != nil {
			skip(skipReason(j.err), j.a.Name, 1)
			continue
		}
		if j.got.held != nil {
			j.got.held.CreatedAt, j.got.held.ExpiresAt = j.a.CreatedAt, j.a.ExpiresAt
			held = append(held, j.got.held)
		}
	}
	runs, notes := e2ereport.Build(run.Repo+"#"+strconv.FormatInt(run.ID, 10)+"#"+strconv.Itoa(run.Attempt), held)
	rec.Runs, rec.Coverage = runs, append(rec.Coverage, notes...)
	return rec, nil
}
