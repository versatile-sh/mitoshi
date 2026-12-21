package github

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxE2EReads   = 64
	maxOtherNames = 20
	e2eReaders    = 4
	uploadGrace   = time.Minute
)

var (
	errArtifactPanic = errors.New("github: reading an artifact failed")
	errTooManyReads  = errors.New("github: too many artifacts")

	e2eSlots = make(chan struct{}, e2eReaders)

	likeReport = regexp.MustCompile(`(?i)e2e|browser|report|result|test|spec`)
)

var _ model.E2ESource = (*DiagSource)(nil)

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
// What an artifact held is cached by its id, and everything left out is a coverage note. The whole server reads a few artifacts at a time.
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
	var wanted []wireRunArtifact
	if left == 0 && run.Status == model.StatusCompleted {
		rec.Coverage = append(rec.Coverage, otherNames(run, list, globs)...)
	}
	for _, a := range list {
		switch {
		case !MatchArtifact(globs, a.Name):
		case !inAttempt(run, a.CreatedAt):
			skip(model.SkipOtherAttempt, a.Name, 1)
		case a.Expired:
			skip(model.SkipExpired, a.Name, 1)
		case a.Size > MaxE2EArtifact:
			skip(model.SkipTooLarge, a.Name, 1)
		default:
			wanted = append(wanted, a)
		}
	}
	held, after := e2ereport.NewRun(), len(wanted)
	for j := range d.readInOrder(ctx, run.Repo, base, wanted) {
		after--
		<-j.done
		switch {
		case errors.Is(j.err, errTooManyReads):
			skip(model.SkipTooManyArtifacts, j.a.Name, 1)
		case j.err != nil:
			skip(skipReason(j.err), j.a.Name, 1)
		case j.got.E2E != nil:
			j.got.E2E.CreatedAt, j.got.E2E.ExpiresAt = j.a.CreatedAt, j.a.ExpiresAt
			held.Add(j.got.E2E, after > 0)
		}
		j.turn.free()
	}
	if ctx.Err() != nil {
		return model.E2ERecord{}, ctx.Err()
	}
	runs, notes := e2ereport.Build(run.Repo+"#"+strconv.FormatInt(run.ID, 10)+"#"+strconv.Itoa(run.Attempt), held.Artifacts)
	rec.Runs, rec.Coverage = runs, append(rec.Coverage, notes...)
	return rec, nil
}

func otherNames(run model.Run, list []wireRunArtifact, globs []string) []model.CoverageNote {
	var likely, others []string
	for _, a := range list {
		switch {
		case MatchArtifact(globs, a.Name):
			return nil
		case !inAttempt(run, a.CreatedAt), strings.HasPrefix(strings.ToLower(a.Name), samplesArtifact):
		case likeReport.MatchString(a.Name):
			likely = append(likely, a.Name)
		default:
			others = append(others, a.Name)
		}
	}
	slices.Sort(likely)
	slices.Sort(others)
	names := append(likely, others...)
	if len(names) == 0 {
		return nil
	}
	return []model.CoverageNote{{Reason: model.SkipOtherNames, Count: len(names), Names: names[:min(len(names), maxOtherNames)], Patterns: globs}}
}

type e2eRead struct {
	a    wireRunArtifact
	got  artifactRead
	err  error
	turn turn
	done chan struct{}
}

func (d *DiagSource) readInOrder(ctx context.Context, repo, base string, wanted []wireRunArtifact) <-chan *e2eRead {
	out := make(chan *e2eRead, e2eReaders)
	go func() {
		defer close(out)
		reads := 0
		for _, a := range wanted {
			j := &e2eRead{a: a, turn: turn{slots: e2eSlots}, done: make(chan struct{})}
			if j.turn.take(ctx) != nil {
				return
			}
			out <- j
			var cached bool
			if j.got, cached = d.savedTests(ctx, repo, a.ID, &j.turn); !cached {
				reads++
			}
			switch {
			case cached:
				close(j.done)
			case reads > maxE2EReads:
				j.err = errTooManyReads
				close(j.done)
			default:
				go func() {
					defer close(j.done)
					j.got, j.err = d.artifactTests(ctx, repo, base, a, &j.turn)
				}()
			}
		}
	}()
	return out
}
