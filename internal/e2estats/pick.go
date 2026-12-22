package e2estats

import (
	"cmp"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// The orders of the tests of one run besides SortSlowest: that of the reports themselves, and the worst result first and then the slowest.
const (
	SortReport = "report"
	SortWorst  = "worst"
)

var worstFirst = []model.E2EOutcome{model.E2EFailed, model.E2EFlaky, model.E2ENotRun, model.E2ESkipped, model.E2EPassed}

// RunFilter picks tests of one run; empty fields do not filter, one value of a list is enough, and Text is looked for in the file and the title,
// whatever its case.
type RunFilter struct {
	Framework, Text, Sort       string
	Outcome, Project, Spec, Tag []string
}

func among(want []string, has ...string) bool {
	return len(want) == 0 || slices.ContainsFunc(has, func(v string) bool { return slices.Contains(want, v) })
}

func (f RunFilter) takes(t model.E2ETest) bool {
	return among(f.Outcome, string(t.Outcome)) && among(f.Project, t.Project) && among(f.Spec, t.Spec) && among(f.Tag, t.Tags...) &&
		(f.Text == "" || strings.Contains(strings.ToLower(t.Spec+" "+strings.Join(t.TitlePath, " ")), f.Text))
}

// Pick returns the tests of a run that the filter takes, over every tool.
func Pick(runs []model.E2ERun, f RunFilter) []model.E2ERunTest {
	f.Text = strings.ToLower(f.Text)
	out := []model.E2ERunTest{}
	for _, r := range runs {
		if f.Framework != "" && r.Framework != f.Framework {
			continue
		}
		for _, t := range r.Tests {
			if f.takes(t) {
				out = append(out, model.E2ERunTest{Framework: r.Framework, E2ETest: t})
			}
		}
	}
	if f.Sort == SortSlowest || f.Sort == SortWorst {
		slices.SortStableFunc(out, func(a, b model.E2ERunTest) int {
			slower := cmp.Compare(orZero(b.DurationMS), orZero(a.DurationMS))
			if f.Sort == SortSlowest {
				return slower
			}
			return cmp.Or(cmp.Compare(slices.Index(worstFirst, a.Outcome), slices.Index(worstFirst, b.Outcome)), slower)
		})
	}
	return out
}

func weight(o model.E2EOutcome, signs int) int {
	switch {
	case o == model.E2EFailed:
		return 3
	case o == model.E2EFlaky || signs > 0:
		return 2
	case o == model.E2ENotRun:
		return 1
	}
	return 0
}

type ranked struct {
	run, index, weight int
	took               int64
}

func keepMost(all []ranked, most, runs int) []map[int]bool {
	if len(all) <= most {
		return nil
	}
	slices.SortStableFunc(all, func(a, b ranked) int { return cmp.Or(cmp.Compare(b.weight, a.weight), cmp.Compare(b.took, a.took)) })
	keep := make([]map[int]bool, runs)
	for i := range keep {
		keep[i] = map[int]bool{}
	}
	for _, p := range all[:most] {
		keep[p.run][p.index] = true
	}
	return keep
}

func only[T any](list []T, keep map[int]bool) ([]T, int) {
	out := make([]T, 0, len(keep))
	for i, v := range list {
		if keep[i] {
			out = append(out, v)
		}
	}
	return out, len(list) - len(out)
}

// Shorten keeps the most telling tests and files over all tools, at most that many of each: failed, flaky and not executed ones, then the slowest.
// Their order stays, and TestsCut and SpecsCut say how many each tool has besides.
func Shorten(runs []model.E2ERun, most int) {
	var tests, specs []ranked
	for i, r := range runs {
		for j, t := range r.Tests {
			tests = append(tests, ranked{i, j, weight(t.Outcome, len(t.FlakyReasons)), orZero(t.DurationMS)})
		}
		for j, s := range r.Specs {
			w := 0
			switch {
			case s.Totals.Failed > 0:
				w = 3
			case orZero(s.Totals.Flaky) > 0:
				w = 2
			case s.NotRunReason != "" || orZero(s.Totals.NotRun) > 0:
				w = 1
			}
			specs = append(specs, ranked{i, j, w, s.DurationMS})
		}
	}
	keepTests, keepSpecs := keepMost(tests, most, len(runs)), keepMost(specs, most, len(runs))
	for i := range runs {
		if keepTests != nil {
			runs[i].Tests, runs[i].TestsCut = only(runs[i].Tests, keepTests[i])
		}
		if keepSpecs != nil {
			runs[i].Specs, runs[i].SpecsCut = only(runs[i].Specs, keepSpecs[i])
		}
	}
}
