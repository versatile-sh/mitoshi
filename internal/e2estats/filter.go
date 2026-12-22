package e2estats

import (
	"cmp"
	"maps"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxFacet = 200

type facet map[string]int

func (f facet) add(values ...string) {
	for _, v := range values {
		if v != "" {
			f[v]++
		}
	}
}

func (f facet) list() []string {
	names := slices.SortedFunc(maps.Keys(f), func(a, b string) int { return cmp.Or(cmp.Compare(f[b], f[a]), cmp.Compare(a, b)) })
	names = names[:min(len(names), maxFacet)]
	slices.Sort(names)
	return append([]string{}, names...)
}

// Facets lists what the runs can be filtered by; of a list with more than 200 values it keeps those of most runs.
func Facets(runs []model.E2ERunSummary) model.E2EFacets {
	frameworks, workflows, branches, projects, tags, systems, actors := facet{}, facet{}, facet{}, facet{}, facet{}, facet{}, facet{}
	for _, r := range runs {
		frameworks.add(r.Framework)
		workflows.add(r.Workflow)
		branches.add(r.Branch)
		projects.add(r.Projects...)
		tags.add(r.Tags...)
		systems.add(r.OS...)
		actors.add(r.Actor)
	}
	return model.E2EFacets{
		Frameworks: frameworks.list(), Workflows: workflows.list(), Branches: branches.list(), Projects: projects.list(), Tags: tags.list(), OS: systems.list(), Actors: actors.list(),
	}
}

// Narrow counts in each run only the given results, for a filter that takes part of a suite; how long that part took is not known.
func Narrow(runs []model.E2ERunSummary, facts []model.E2ETestFact) []model.E2ERunSummary {
	type tool struct {
		run       runKey
		framework string
	}
	type part struct {
		totals model.E2ETotals
		files  map[string]bool
	}
	parts := map[tool]*part{}
	for _, f := range facts {
		k := tool{keyOf(f), f.Framework}
		p := parts[k]
		if p == nil {
			p = &part{totals: model.E2ETotals{Flaky: new(int), NotRun: new(int)}, files: map[string]bool{}}
			parts[k] = p
		}
		p.files[f.Test.Spec] = true
		p.totals.Tests++
		switch f.Result.Outcome {
		case model.E2EFailed:
			p.totals.Failed++
		case model.E2EFlaky:
			*p.totals.Flaky++
		case model.E2ESkipped:
			p.totals.Skipped++
		case model.E2ENotRun:
			*p.totals.NotRun++
		default:
			p.totals.Passed++
		}
	}
	out := []model.E2ERunSummary{}
	for _, r := range runs {
		p := parts[tool{runKey{r.RunID, r.RunAttempt}, r.Framework}]
		if p == nil {
			continue
		}
		if r.Totals.Flaky == nil {
			p.totals.Flaky = nil
		}
		if r.Totals.NotRun == nil {
			p.totals.NotRun = nil
		}
		r.Totals, r.Specs, r.DurationMS, r.Carried = p.totals, len(p.files), nil, 0
		out = append(out, r)
	}
	return out
}

// NarrowFailures keeps the causes that hit a test with the project and the tag of the window, and names only these tests under them.
func NarrowFailures(list []model.E2ERunFailures, w model.E2EWindow) []model.E2ERunFailures {
	if w.Project+w.Tag == "" {
		return list
	}
	out := make([]model.E2ERunFailures, 0, len(list))
	for _, f := range list {
		in := map[string]bool{}
		for _, t := range f.Tests {
			in[t.ID] = w.OfTest(t.Project, t.Tags)
		}
		groups := []model.E2EFailureGroup{}
		for _, g := range f.Groups {
			g.Tests = slices.DeleteFunc(slices.Clone(g.Tests), func(id string) bool { return !in[id] })
			if len(g.Tests) > 0 {
				groups = append(groups, g)
			}
		}
		f.Groups = groups
		out = append(out, f)
	}
	return out
}

const (
	oftenShare     = 0.2
	sometimesShare = 0.05
)

func severity(signs, runs int) string {
	switch share := rate(signs, runs); {
	case signs == 0:
		return ""
	case share >= oftenShare:
		return model.E2EFlakyOften
	case share >= sometimesShare:
		return model.E2EFlakySometimes
	}
	return model.E2EFlakyRarely
}

// ValidSeverity reports whether s names a band of flaky tests.
func ValidSeverity(s string) bool {
	return s == model.E2EFlakyOften || s == model.E2EFlakySometimes || s == model.E2EFlakyRarely
}

// Severity counts the flaky tests of each band.
func Severity(tests []model.E2ETestStat) *model.E2ESeverity {
	out := &model.E2ESeverity{}
	for _, t := range tests {
		switch t.Severity {
		case model.E2EFlakyOften:
			out.Often++
		case model.E2EFlakySometimes:
			out.Sometimes++
		case model.E2EFlakyRarely:
			out.Rarely++
		}
	}
	return out
}
