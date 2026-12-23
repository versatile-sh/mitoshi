package main

import (
	"cmp"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/uicover"
)

var notInName = regexp.MustCompile(`[^A-Za-z0-9]+`)

func (g *writer) told(name string) []byte {
	body, err := os.ReadFile(filepath.Join(g.dir, filepath.FromSlash(name)))
	if err != nil && g.err == nil {
		g.err = err
	}
	return body
}

func (g *writer) testLists(r *simRepo) {
	file := "/" + r.spec.name + ".json"
	var everywhere model.UIFleet
	g.read(g.told("interface.json"), &everywhere)
	g.value("interface"+file, interfaceOf(everywhere, r.full))
	if r.spec.name == rootRepo {
		g.json("tests/profile"+file, g.told("tests/profile.json"))
		return
	}
	g.json("tests/profile"+file, g.get("tests/profile", "repo", r.full))
	var flaky model.FlakyReport
	g.read(g.get("flaky", "repo", r.full, "since", window), &flaky)
	g.value("flaky"+file, flaky)
	for _, t := range flaky.Tests {
		name := strings.Trim(notInName.ReplaceAllString(t.Name, "-"), "-")
		g.json("flaky/history/"+name+".json", g.get("flaky/history", "repo", r.full, "suite", t.Suite, "name", t.Name, "since", window))
	}
}

func (g *writer) flakyOfAll() {
	all := model.FlakyReport{Tests: []model.FlakyTest{}, Quarantined: []model.FlakyTest{}}
	for _, r := range g.w.repos {
		var own model.FlakyReport
		g.read(g.told("flaky/"+r.spec.name+".json"), &own)
		all.Tests, all.Quarantined = append(all.Tests, own.Tests...), append(all.Quarantined, own.Quarantined...)
		all.Coverage = bothRead(all.Coverage, own.Coverage)
	}
	slices.SortStableFunc(all.Tests, func(a, b model.FlakyTest) int {
		return cmp.Or(cmp.Compare(b.Flips, a.Flips), cmp.Compare(b.FlipRate, a.FlipRate), b.LastFlip.Compare(a.LastFlip))
	})
	g.value("flaky.json", all)
}

func bothRead(a, b model.TestsCoverage) model.TestsCoverage {
	return model.TestsCoverage{
		RunsConsidered:     a.RunsConsidered + b.RunsConsidered,
		RunsScanned:        a.RunsScanned + b.RunsScanned,
		RunsWithReports:    a.RunsWithReports + b.RunsWithReports,
		RunsWithoutReports: a.RunsWithoutReports + b.RunsWithoutReports,
		RunsFailed:         a.RunsFailed + b.RunsFailed,
		Cases:              a.Cases + b.Cases,
		Truncated:          a.Truncated || b.Truncated,
		Globs:              b.Globs,
	}
}

func interfaceOf(all model.UIFleet, repo string) model.UIFleet {
	own := model.UIFleet{
		Repos: sift(all.Repos, func(x model.UIFleetRepo) bool { return x.Repo == repo }),
		Trend: sift(all.Trend, func(x model.UITrendPoint) bool { return x.Repo == repo }),
		Views: sift(all.Views, func(x model.UIViewStat) bool { return x.Repo == repo }),
		Rules: sift(all.Rules, func(x model.A11yRuleStat) bool { return x.Repo == repo }),
	}
	own.Coverage.Runs = len(own.Trend)
	own.Coverage.Partial = len(sift(own.Trend, func(x model.UITrendPoint) bool { return x.Partial }))
	return uicover.Together([]model.UIFleet{own}, model.UIFleetNote{Repos: 1, RunsPerRepo: all.Coverage.RunsPerRepo, StoredHistory: all.Coverage.StoredHistory})
}

func sift[T any](rows []T, fits func(T) bool) []T {
	var out []T
	for _, x := range rows {
		if fits(x) {
			out = append(out, x)
		}
	}
	return out
}
