package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	pastFolder = "e2e/history"
	quietRuns  = 20
	mostRows   = "200"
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
		}
	}
	g.put(base+"run/e2e.csv", g.recall(r, "run/e2e", append(slices.Clone(ask), "format", "csv")...))
}

func (g *writer) results(base string, r *simRepo) {
	over := []string{"repo", r.full, "since", window}
	for _, path := range []string{"e2e", "e2e/suites", "e2e/specs", "e2e/errors"} {
		g.json(base+path+".json", g.whole(r, path, over...))
		g.put(base+path+".csv", g.recall(r, path, append(slices.Clone(over), "format", "csv")...))
	}
	var errors model.E2EErrors
	g.read(g.whole(r, "e2e/errors", over...), &errors)
	for i, e := range errors.Errors {
		of := append(slices.Clone(over), "error", e.ID)
		g.json(base+"e2e/errors/"+e.ID+".json", g.whole(r, "e2e/errors/tests", of...))
		if i == len(errors.Errors)-1 {
			g.put(base+"e2e/errors/tests.csv", g.recall(r, "e2e/errors/tests", append(of, "format", "csv")...))
		}
	}
	for _, sort := range []string{e2estats.SortFailing, e2estats.SortFlaky} {
		g.json(base+"e2e/tests-"+sort+".json", g.whole(r, "e2e/tests", append(slices.Clone(over), "sort", sort)...))
	}
	g.put(base+"e2e/tests.csv", g.recall(r, "e2e/tests", append(slices.Clone(over), "format", "csv")...))
	tests := g.everyTest(r, over)
	g.value(base+"e2e/tests.json", tests)
	for _, t := range tests.Tests {
		if t.Framework == model.E2EPlaywright {
			g.value(base+pastFolder+"/"+t.ID+".json", g.history(r, t))
		}
		if t.LastOutcome == model.E2EFailed {
			g.put(base+pastFolder+".csv", g.recall(r, pastFolder, "repo", r.full, "test", t.ID, "format", "csv"))
		}
	}
}

func (g *writer) everyTest(r *simRepo, over []string) model.E2ETests {
	var all model.E2ETests
	for cursor := ""; g.err == nil; {
		var page model.E2ETests
		g.read(g.recall(r, "e2e/tests", append(slices.Clone(over), "limit", mostRows, "cursor", cursor)...), &page)
		page.Tests = append(all.Tests, page.Tests...)
		all, cursor = page, page.Next
		if cursor == "" {
			break
		}
	}
	return all
}

func (g *writer) history(r *simRepo, t model.E2ETestStat) model.E2EHistory {
	var h model.E2EHistory
	g.read(g.recall(r, pastFolder, "repo", r.full, "test", t.ID), &h)
	if t.Failed == 0 && !e2estats.IsFlaky(t) && len(h.Results) > quietRuns {
		h.Results, h.Truncated = h.Results[:quietRuns], true
	}
	return h
}

func (g *writer) read(body []byte, into any) {
	if g.err == nil {
		g.err = json.Unmarshal(body, into)
	}
}

func (g *writer) whole(r *simRepo, path string, params ...string) []byte {
	body := g.recall(r, path, append(slices.Clone(params), "limit", mostRows)...)
	var page struct{ Next string }
	if g.read(body, &page); g.err == nil && page.Next != "" {
		g.err = fmt.Errorf("%s has more than %s rows", path, mostRows)
	}
	return body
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
	memory, err := newPastStore()
	past := &writer{w: g.w, handler: handlerOf(g.w, g.w, memory), err: err}
	for _, s := range r.runs {
		if slices.ContainsFunc(g.w.uploads[s.run.ID], func(u upload) bool { return u.report != nil }) {
			past.get("run/e2e", "repo", r.full, "id", strconv.FormatInt(s.run.ID, 10), "attempt", "1")
		}
	}
	return past
}
