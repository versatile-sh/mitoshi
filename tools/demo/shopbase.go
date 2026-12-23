package main

import (
	"context"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func (w *world) upload(dir string) error {
	w.uploads = map[int64][]upload{}
	told := w.runs[savedCardRun].run
	before, _ := w.RunsBefore(context.Background(), told, "main")
	green := slices.IndexFunc(before, func(r model.Run) bool { return r.Conclusion == model.ConclusionSuccess })
	for _, run := range append([]model.Run{told}, before[green]) {
		held, err := shopUploads(run, dir)
		if err != nil {
			return err
		}
		w.uploads[run.ID] = held
	}
	return nil
}

func (w *world) PullOfRun(_ context.Context, run model.Run) (model.RunPull, bool, error) {
	if r := w.repo(run.Repo); r != nil {
		for _, p := range r.pulls() {
			if p.branch == run.Branch {
				return model.RunPull{Number: p.number, Base: "main"}, true, nil
			}
		}
	}
	return model.RunPull{}, false, nil
}

func (w *world) RunsBefore(_ context.Context, run model.Run, branch string) ([]model.Run, error) {
	return w.runsThat(run.Repo, func(r model.Run) bool {
		return r.Workflow == run.Workflow && r.Branch == branch && r.Status == model.StatusCompleted && r.CreatedAt.Before(run.CreatedAt)
	}), nil
}

func (w *world) RunsOf(_ context.Context, repo, sha string) ([]model.Run, error) {
	return w.runsThat(repo, func(r model.Run) bool { return r.SHA == sha }), nil
}

func (w *world) ChangedFiles(ctx context.Context, repo string, pull int) ([]string, bool, error) {
	files, err := w.PullRequestFiles(ctx, repo, pull, "")
	paths := make([]string, 0, len(files.Files))
	for _, f := range files.Files {
		paths = append(paths, f.Filename)
	}
	return paths, err == nil, err
}

func (w *world) runsThat(repo string, fits func(model.Run) bool) []model.Run {
	var out []model.Run
	if r := w.repo(repo); r != nil {
		for _, s := range r.runs {
			if fits(s.run) {
				out = append(out, s.run)
			}
		}
	}
	return out
}
