package uicover

import (
	"context"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/e2ebase"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	partControls = "interface"
	partAccess   = "accessibility"
	maxBaseReads = 4
)

// Bases are the runs that a report is compared with: one for its interface files, one for its accessibility results.
type Bases struct{ Controls, Access e2ebase.Base }

// Finder searches the bases of a report. Read returns what a run left. The rest may be nil: Known returns what costs no request, Artifacts names the
// artifacts of a run, so that one without a familiar name is not read, and Stored lists the runs that were read before.
type Finder struct {
	Source    model.E2EBaseSource
	Artifacts model.ArtifactSource
	Known     func(ctx context.Context, run model.Run) (*model.UIReport, bool, error)
	Read      func(ctx context.Context, run model.Run) (*model.UIReport, error)
	Stored    func(ctx context.Context, w model.E2EWindow) ([]model.UIRunSummary, error)
}

type fewRuns struct{ model.E2EBaseSource }

func (f fewRuns) RunsBefore(ctx context.Context, run model.Run, branch string) ([]model.Run, error) {
	runs, err := f.E2EBaseSource.RunsBefore(ctx, run, branch)
	return runs[:min(len(runs), maxBaseReads)], err
}

func partsOf(r *model.UIReport) []model.E2ERun {
	var out []model.E2ERun
	if r.Coverage != nil {
		out = append(out, model.E2ERun{Framework: partControls})
	}
	if r.Access != nil {
		out = append(out, model.E2ERun{Framework: partAccess})
	}
	return out
}

func (f Finder) read(ctx context.Context, run model.Run, from []string) (*model.UIReport, error) {
	if f.Known != nil {
		if rep, ok, err := f.Known(ctx, run); ok || err != nil {
			return rep, err
		}
	}
	if f.Artifacts != nil {
		list, more, err := f.Artifacts.RunArtifacts(ctx, run.Repo, run.ID)
		if err != nil {
			return nil, err
		}
		if !more && !slices.ContainsFunc(list, func(a model.Artifact) bool { return slices.Contains(from, a.Name) }) {
			return &model.UIReport{}, nil
		}
	}
	return f.Read(ctx, run)
}

func (f Finder) search(from []string) e2ebase.Finder {
	out := e2ebase.Finder{Read: func(ctx context.Context, run model.Run) (model.E2ERunReport, error) {
		rep, err := f.read(ctx, run, from)
		if err != nil {
			return model.E2ERunReport{}, err
		}
		return model.E2ERunReport{Runs: partsOf(rep), Coverage: rep.Notes}, nil
	}}
	if f.Source != nil {
		out.Source = fewRuns{f.Source}
	}
	if f.Stored != nil {
		out.Stored = f.stored
	}
	return out
}

func (f Finder) stored(ctx context.Context, w model.E2EWindow) ([]model.E2ERunSummary, error) {
	runs, err := f.Stored(ctx, w)
	var out []model.E2ERunSummary
	for _, r := range runs {
		one := model.E2ERunSummary{RunID: r.RunID, RunAttempt: r.RunAttempt, RunNumber: r.RunNumber, Workflow: r.Workflow, Branch: r.Branch, SHA: r.SHA, At: r.At}
		if r.Total != nil {
			one.Framework = partControls
			out = append(out, one)
		}
		if r.Problems != nil {
			one.Framework = partAccess
			out = append(out, one)
		}
	}
	return out, err
}

// Target returns the branch that run is compared with, the default branch also when its pull request is not known, which the error then says.
func (f Finder) Target(ctx context.Context, run model.Run, defaultBranch string) (e2ebase.Target, error) {
	return f.search(nil).Target(ctx, run, defaultBranch)
}

// Find returns the bases of rep, the report of run: for each part the newest earlier run of the workflow on the branch that has it.
func (f Finder) Find(ctx context.Context, run model.Run, to e2ebase.Target, rep *model.UIReport) (Bases, error) {
	found, err := f.search(rep.Sources).Find(ctx, run, to, partsOf(rep))
	return Bases{Controls: found[partControls], Access: found[partAccess]}, err
}

// BaseOf returns the base with what its run left, or the reason why there is none.
func BaseOf(ctx context.Context, b e2ebase.Base, read func(ctx context.Context, run model.Run) (*model.UIReport, error)) Base {
	if b.Why != "" || b.Run.ID == 0 {
		return Base{Why: b.Why}
	}
	rep, err := read(ctx, b.Run)
	if err != nil {
		return Base{Why: model.E2ENoBaseUnread}
	}
	return Base{Run: b.Run, Report: *rep}
}
