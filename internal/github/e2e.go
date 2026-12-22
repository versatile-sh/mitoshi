package github

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxE2EReads   = 64
	maxOtherNames = 20
	e2eReaders    = 4
)

var (
	errArtifactPanic = errors.New("github: reading an artifact failed")
	errTooManyReads  = errors.New("github: too many artifacts")

	e2eSlots = make(chan struct{}, e2eReaders)

	likeReport = regexp.MustCompile(`(?i)e2e|browser|report|result|test|spec`)
)

var _ model.E2ESource = (*DiagSource)(nil)

// E2EReport reads the browser test reports of one run attempt from the artifacts whose names match globs and merges them, with those of earlier attempts
// whose jobs did not run again. What an artifact held is cached by its id, what is left out is a coverage note, and the server reads one large run at a time.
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
	list, left, err := d.listArtifacts(model.WithEnded(ctx, run.CompletedAt), base, run.ID)
	if err != nil {
		return model.E2ERecord{}, err
	}
	skip := func(reason, name string, n int) {
		rec.Coverage = append(rec.Coverage, model.CoverageNote{Reason: reason, Artifact: name, Count: n})
	}
	if left > 0 {
		skip(model.SkipTooManyArtifacts, "", left)
	}
	if left == 0 && run.Status == model.StatusCompleted {
		rec.Coverage = append(rec.Coverage, otherNames(run, list, globs)...)
	}
	matching := slices.DeleteFunc(list, func(a wireRunArtifact) bool { return !MatchArtifact(globs, a.Name) })
	uploads, notes, err := d.uploadsOf(ctx, run, matching)
	if err != nil {
		return model.E2ERecord{}, err
	}
	rec.Coverage = append(rec.Coverage, notes...)
	var wanted []upload
	for _, a := range uploads {
		switch {
		case a.Expired:
			skip(model.SkipExpired, a.Name, 1)
		case a.Size > MaxE2EArtifact:
			skip(model.SkipTooLarge, a.Name, 1)
		default:
			wanted = append(wanted, a)
		}
	}
	large := turn{slots: e2eLarge}
	defer large.free()
	held, notes, err := d.gather(ctx, run.Repo, base, wanted, &large)
	if err != nil {
		return model.E2ERecord{}, err
	}
	rec.Coverage = append(rec.Coverage, notes...)
	runs, notes := e2ereport.Build(run.Repo+"#"+strconv.FormatInt(run.ID, 10)+"#"+strconv.Itoa(run.Attempt), held.Artifacts)
	rec.Runs, rec.Coverage = runs, append(rec.Coverage, notes...)
	return rec, nil
}

func otherNames(run model.Run, list []wireRunArtifact, globs []string) []model.CoverageNote {
	var likely, others []string
	seen := map[string]bool{}
	for _, a := range list {
		switch {
		case MatchArtifact(globs, a.Name):
			return nil
		case seen[a.Name], afterEnd(run, a.CreatedAt), strings.HasPrefix(strings.ToLower(a.Name), samplesArtifact):
			continue
		case likeReport.MatchString(a.Name):
			likely = append(likely, a.Name)
		default:
			others = append(others, a.Name)
		}
		seen[a.Name] = true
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
	a    upload
	got  artifactRead
	err  error
	turn turn
	done chan struct{}
}

func (d *DiagSource) readInOrder(ctx context.Context, repo, base string, wanted []upload) <-chan *e2eRead {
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
					j.got, j.err = d.artifactTests(ctx, repo, base, a.wireRunArtifact, &j.turn)
				}()
			}
		}
	}()
	return out
}
