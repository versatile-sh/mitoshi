package report

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/uicover"
)

var errInterface = errors.New("a limit for the interface is not met")

type interfaceViewer interface {
	Interface(ctx context.Context, run model.Run, failed int) (interfaceTests, error)
}

type interfaceTests struct {
	cover  model.UIRunCoverage
	access model.A11yRun
	branch string
	err    error
}

func (t interfaceTests) found() bool { return t.cover.Total != nil || t.access.Total != nil }

func (b testReader) Interface(ctx context.Context, run model.Run, failed int) (interfaceTests, error) {
	ctx, cancel := context.WithTimeout(ctx, testsWait)
	defer cancel()
	t, err := b.compareInterface(ctx, settled(run, b.here), failed)
	if err != nil {
		err = fmt.Errorf("read the files about the interface: %w", err)
		b.log.Warn("the interface and its accessibility are not available", "err", err.Error())
	}
	return t, err
}

func (b testReader) compareInterface(ctx context.Context, run model.Run, failed int) (interfaceTests, error) {
	rep, err := b.reports.UIReport(ctx, run, b.globs)
	if err != nil || rep.Empty() {
		return interfaceTests{cover: uicover.Coverage(run, rep, uicover.Base{}, true), access: uicover.Access(run, rep, uicover.Base{}, true)}, err
	}
	rep.Failed = failed
	held := map[model.RunRef]*model.UIReport{}
	f := uicover.Finder{Source: b.reports, Artifacts: b.reports, Read: func(ctx context.Context, r model.Run) (*model.UIReport, error) {
		if got := held[r.RunRef]; got != nil {
			return got, nil
		}
		got, err := b.reports.UIReport(ctx, r, b.globs)
		if err != nil {
			return nil, err
		}
		held[r.RunRef] = &got
		return &got, nil
	}}
	def, err := b.reports.DefaultBranch(ctx, run.Repo)
	if err != nil {
		b.log.Warn("the default branch is not known, so there is nothing to compare the interface with", "err", err.Error())
	}
	to, err := f.Target(ctx, run, def)
	if err != nil {
		b.log.Warn("the pull request of the run is not known, comparing the interface with the default branch", "err", err.Error())
	}
	bases, err := f.Find(ctx, run, to, &rep)
	if err != nil {
		return interfaceTests{}, err
	}
	return interfaceTests{
		cover:  uicover.Coverage(run, rep, uicover.BaseOf(ctx, bases.Controls, f.Read), true),
		access: uicover.Access(run, rep, uicover.BaseOf(ctx, bases.Access, f.Read), true),
		branch: to.Branch,
	}, nil
}

func (o options) interfaceTests(ctx context.Context, v viewer, run model.Run, tests *testResults) interfaceTests {
	iv, ok := v.(interfaceViewer)
	if !ok || (o.format != "md" && !o.summary && !o.comment && o.minCoverage == nil && o.maxNewA11y == nil) {
		return interfaceTests{}
	}
	t, err := iv.Interface(ctx, run, failedOnPages(tests))
	t.err = err
	return t
}

func failedOnPages(tests *testResults) (n int) {
	if tests == nil {
		return 0
	}
	for _, t := range tests.Runs {
		if uicover.OpensPages(t.Framework) {
			n += t.Totals.Failed
		}
	}
	return n
}

func (o *options) interfaceFlags(flag func(name, usage string, set func(string) error)) {
	flag("min-interface-coverage", "exit 3 when the browser tests used less than this `percent` of the controls of the interface, or when the run does not tell (off by default)", func(v string) error {
		n, err := strconv.ParseFloat(strings.TrimSuffix(v, "%"), 64)
		if err != nil || math.IsNaN(n) || n < 0 || n > 100 {
			return errors.New("give a percentage from 0 to 100")
		}
		o.minCoverage = &n
		return nil
	})
	flag("max-new-a11y", "exit 3 when the run has more new accessibility problems than this `number`, or when it does not tell (off by default)", func(v string) error {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return errors.New("give a whole number of 0 or more")
		}
		o.maxNewA11y = &n
		return nil
	})
}

func percent(c model.UICount) float64 {
	if c.Controls == 0 {
		return 0
	}
	return 100 * float64(c.Used) / float64(c.Controls)
}

func rounded(p float64) float64 { return math.Round(p*10) / 10 }

func percentText(p float64) string { return strconv.FormatFloat(p, 'f', -1, 64) + "%" }

func (t interfaceTests) missing() []string {
	var out []string
	for _, gap := range t.cover.Gaps {
		switch gap {
		case model.UIGapRunning, model.UIGapFailed:
			continue
		case model.SkipMissingShard:
			var notes []model.CoverageNote
			if s := t.cover.Shards; s != nil {
				for _, n := range s.Missing {
					notes = append(notes, model.CoverageNote{Reason: gap, Shard: n})
				}
			}
			out = append(out, shardText(notes, ""))
		default:
			out = append(out, gapText(gap, nil, ""))
		}
	}
	return slices.Compact(out)
}

func (t interfaceTests) noBase(why string) string {
	if t.branch == "" {
		return "the base branch is not known"
	}
	on := code(t.branch, nameCap)
	switch why {
	case model.E2ENoBaseRun:
		return on + " has no earlier run of this workflow"
	case model.E2ENoBaseReport:
		return "no such file in the earlier runs of this workflow on " + on
	case model.E2ENoBaseUnread:
		return "the files of the earlier runs on " + on + " could not be read"
	}
	return "the earlier runs on " + on + " could not be listed"
}

func (t interfaceTests) newProblems() int {
	n := 0
	for _, p := range t.access.Problems {
		if !p.Review && p.State != model.UIKnown && p.Severity != model.A11yWarning && p.Severity != model.A11yNotice {
			n++
		}
	}
	return n
}

func (t interfaceTests) coverageLimit(least float64) (problem, said string) {
	total := t.cover.Total
	if total == nil || total.Controls == 0 {
		return "no interface file was found in the artifacts of the run", ""
	}
	used := percent(*total)
	shown := percentText(rounded(used))
	if used < least && rounded(used) >= least {
		shown = "a little less than " + percentText(least)
	}
	text := fmt.Sprintf("the browser tests used %s of %s, %s is the least", shown, plural(total.Controls, "control", "controls"), percentText(least))
	if used < least {
		return text, ""
	}
	if parts := t.missing(); len(parts) > 0 {
		return "it is not certain that the browser tests used " + percentText(least) + " of the controls: " + strings.Join(parts, "; "), ""
	}
	return "", text
}

func (t interfaceTests) problemLimit(most int) (problem, said string) {
	if t.access.Total == nil {
		return "no accessibility result was found in the artifacts of the run", ""
	}
	if t.access.Change == nil {
		text := "nothing to compare the accessibility problems with: " + t.noBase(t.access.NoBase)
		if t.access.NoBase == model.E2ENoBaseRun || t.access.NoBase == model.E2ENoBaseReport {
			return "", text + ", so --max-new-a11y does not count"
		}
		return text, ""
	}
	n := t.newProblems()
	text := fmt.Sprintf("%s, %d allowed", plural(n, "new accessibility problem", "new accessibility problems"), most)
	if n > most {
		return text, ""
	}
	if parts := t.missing(); len(parts) > 0 {
		return "it is not certain which accessibility problems are new: " + strings.Join(parts, "; "), ""
	}
	return "", text
}

func (o options) judgeInterface(t interfaceTests) error {
	if o.minCoverage == nil && o.maxNewA11y == nil {
		return nil
	}
	if t.err != nil {
		return fmt.Errorf("%w: %w", errInterface, t.err)
	}
	var problems []string
	note := func(problem, said string) {
		if problem != "" {
			problems = append(problems, problem)
		}
		if said != "" && o.say != nil {
			o.say(said)
		}
	}
	if slices.Contains(t.cover.Gaps, model.UIGapRunning) {
		note("", "other jobs of the run are still going, so the limits look at the files that are there")
	}
	if o.minCoverage != nil {
		note(t.coverageLimit(*o.minCoverage))
	}
	if o.maxNewA11y != nil {
		note(t.problemLimit(*o.maxNewA11y))
	}
	if len(problems) > 0 {
		return fmt.Errorf("%w: %s", errInterface, strings.Join(problems, "; "))
	}
	return nil
}
