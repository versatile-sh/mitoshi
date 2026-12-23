package main

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	pastFolder = "e2e/history"
	pastRuns   = 20
)

func (g *writer) tests(base string, r *simRepo, s *simRun, ask []string) {
	rec, err := g.w.E2EReport(context.Background(), s.run, nil)
	if err != nil && g.err == nil {
		g.err = err
	}
	for _, x := range rec.Runs {
		if x.Run.Framework != model.E2EPlaywright {
			continue
		}
		for _, t := range x.Tests {
			g.json(base+"run/e2e/test/"+t.Test.ID+".json", g.recall(r, "run/e2e/test", append(slices.Clone(ask), "test", t.Test.ID)...))
			g.json(pastFolder+"/"+t.Test.ID+".json", g.recall(r, pastFolder, "repo", r.full, "test", t.Test.ID))
		}
	}
	g.forget(r.full)
}

func (g *writer) recall(r *simRepo, path string, params ...string) []byte {
	if r.spec.name != shopName {
		return g.get(path, params...)
	}
	if g.past == nil {
		g.past = g.remembering(r)
	}
	body := g.past.get(path, params...)
	if g.err == nil {
		g.err = g.past.err
	}
	return body
}

func (g *writer) remembering(r *simRepo) *writer {
	memory, err := store.OpenWith("memory", store.Options{})
	past := &writer{w: g.w, handler: handlerOf(g.w, memory), err: err}
	left := pastRuns
	for _, s := range r.runs {
		tested := slices.ContainsFunc(g.w.uploads[s.run.ID], func(u upload) bool { return u.Name == "browser-tests" })
		if tested && left > 0 {
			past.get("run/e2e", "repo", r.full, "id", strconv.FormatInt(s.run.ID, 10), "attempt", "1")
			left--
		}
	}
	return past
}

func (g *writer) forget(repo string) {
	files, err := filepath.Glob(filepath.Join(g.dir, filepath.FromSlash(pastFolder), "*.json"))
	if err != nil && g.err == nil {
		g.err = err
	}
	for _, file := range files {
		var kept struct{ Repo string }
		if g.err != nil || g.names[path.Join(pastFolder, filepath.Base(file))] {
			continue
		}
		if g.err = readJSON(file, &kept); g.err == nil && kept.Repo == repo {
			g.err = os.Remove(file)
		}
	}
}
