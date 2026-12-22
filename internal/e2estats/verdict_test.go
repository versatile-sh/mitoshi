package e2estats

import (
	"slices"
	"strconv"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func toolRun(tool, results string, tweak ...func(*model.E2ERun)) model.E2ERun {
	outcomes := map[byte]model.E2EOutcome{'P': model.E2EPassed, 'F': model.E2EFailed, 'K': model.E2EFlaky, 'S': model.E2ESkipped, 'N': model.E2ENotRun}
	run := model.E2ERun{Framework: tool, Status: model.E2EAttemptPassed}
	for i := range results {
		if o, listed := outcomes[results[i]]; listed {
			run.Tests = append(run.Tests, model.E2ETest{ID: tool + strconv.Itoa(i), Outcome: o})
		}
	}
	for _, f := range tweak {
		f(&run)
	}
	return run
}

func judge(attempts []model.E2ERunReport) Verdict {
	var j Judge
	for _, a := range attempts {
		j.Add(a)
	}
	return j.Verdict()
}

func reportOf(runs ...model.E2ERun) model.E2ERunReport { return model.E2ERunReport{Runs: runs} }

func status(s string) func(*model.E2ERun) { return func(r *model.E2ERun) { r.Status = s } }

func shards(missing ...int) func(*model.E2ERun) {
	return func(r *model.E2ERun) {
		r.Shards = &model.E2EShards{Total: 4, Missing: missing}
		if len(missing) > 0 {
			r.Status = ""
		}
	}
}

func noted(reason string, runs ...model.E2ERun) model.E2ERunReport {
	return model.E2ERunReport{Runs: runs, Coverage: []model.CoverageNote{{Reason: reason, Count: 1}}}
}

func TestAVerdictIsPassedOnlyWhenEveryPlannedTestIsKnownToPass(t *testing.T) {
	t.Parallel()
	passed, unknown := Verdict{Passed: true}, Verdict{}
	pw := func(results string, tweak ...func(*model.E2ERun)) model.E2ERun {
		return toolRun(model.E2EPlaywright, results, tweak...)
	}
	errors := func(r *model.E2ERun) { r.Errors = 2 }
	for name, c := range map[string]struct {
		attempts []model.E2ERunReport
		want     Verdict
	}{
		"every test passed":                       {[]model.E2ERunReport{reportOf(pw("PPP"))}, passed},
		"a flaky test passed in the end":          {[]model.E2ERunReport{reportOf(pw("PKS"))}, passed},
		"a report without a status":               {[]model.E2ERunReport{reportOf(pw("PP", status("")))}, passed},
		"every shard reported":                    {[]model.E2ERunReport{reportOf(pw("PP", shards()))}, passed},
		"both tools passed":                       {[]model.E2ERunReport{reportOf(pw("PP"), toolRun(model.E2ECypress, "P"))}, passed},
		"the failed tests of both tools":          {[]model.E2ERunReport{reportOf(pw("PFF"), toolRun(model.E2ECypress, "FP"))}, Verdict{Failed: 3}},
		"a failure in a run that was interrupted": {[]model.E2ERunReport{reportOf(pw("PFN", status(model.E2EAttemptInterrupted)))}, Verdict{Failed: 1}},
		"a failure beside a missing shard":        {[]model.E2ERunReport{reportOf(pw("PF", shards(2)))}, Verdict{Failed: 1}},

		"no run":                      {nil, unknown},
		"no tool":                     {[]model.E2ERunReport{reportOf()}, unknown},
		"no test":                     {[]model.E2ERunReport{reportOf(pw(""))}, unknown},
		"every test skipped":          {[]model.E2ERunReport{reportOf(pw("SS"))}, unknown},
		"a planned test never ran":    {[]model.E2ERunReport{reportOf(pw("PPN"))}, unknown},
		"the tool says it failed":     {[]model.E2ERunReport{reportOf(pw("PK", status(model.E2EAttemptFailed)))}, unknown},
		"the tool ran out of time":    {[]model.E2ERunReport{reportOf(pw("PP", status(model.E2EAttemptTimedOut)))}, unknown},
		"the tool was interrupted":    {[]model.E2ERunReport{reportOf(pw("PP", status(model.E2EAttemptInterrupted)))}, unknown},
		"an error outside the tests":  {[]model.E2ERunReport{reportOf(pw("PP", errors))}, unknown},
		"a missing shard":             {[]model.E2ERunReport{reportOf(pw("PP", shards(3)))}, unknown},
		"one tool of two is in doubt": {[]model.E2ERunReport{reportOf(pw("PP"), toolRun(model.E2ECypress, "PN"))}, unknown},
	} {
		if got := judge(c.attempts); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
	lost := []string{model.SkipTooLarge, model.SkipTooManyEntries, model.SkipTooManyArtifacts, model.SkipExpired, model.SkipUnknownVersion, model.SkipFailed,
		model.SkipRanAgain, model.SkipMaybeRanAgain, model.SkipNeverStarted}
	for _, reason := range slices.Concat(lost, []string{model.SkipOtherAttempt, model.SkipDuplicateTest, model.SkipJUnitOnly, model.SkipTruncated, model.SkipUnknownFormat}) {
		if got := judge([]model.E2ERunReport{noted(reason, pw("PP"))}); got.Passed == slices.Contains(lost, reason) {
			t.Errorf("a report left out as %s: %+v", reason, got)
		}
	}
	if got := judge([]model.E2ERunReport{noted(model.SkipTruncated, pw("PP", status("")))}); got != unknown {
		t.Errorf("a report that was cut and does not say how it ended: %+v", got)
	}
}

func TestAVerdictJoinsTheAttemptsOfARun(t *testing.T) {
	t.Parallel()
	passed, unknown := Verdict{Passed: true}, Verdict{}
	pw := func(results string, tweak ...func(*model.E2ERun)) model.E2ERun {
		return toolRun(model.E2EPlaywright, results, tweak...)
	}
	red := status(model.E2EAttemptFailed)
	for name, c := range map[string]struct {
		attempts []model.E2ERunReport
		want     Verdict
	}{
		"the whole suite ran again and passed":         {[]model.E2ERunReport{reportOf(pw("PPP")), reportOf(pw("PFF", red))}, passed},
		"the whole suite ran again and failed":         {[]model.E2ERunReport{reportOf(pw("FPP", red)), reportOf(pw("PFF", red))}, Verdict{Failed: 1}},
		"only the failed test ran again and passed":    {[]model.E2ERunReport{reportOf(pw(".P.")), reportOf(pw("PFP", red))}, passed},
		"another test than the failed one ran again":   {[]model.E2ERunReport{reportOf(pw("P..")), reportOf(pw("PFP", red))}, Verdict{Failed: 1}},
		"a crash before the tests, then a whole rerun": {[]model.E2ERunReport{reportOf(pw("PP")), reportOf(pw("", red, func(r *model.E2ERun) { r.Errors = 1 }))}, passed},
		"the failed shard ran again and passed":        {[]model.E2ERunReport{reportOf(pw(".P.", shards(1, 3, 4))), reportOf(pw("PFP", shards(), red))}, passed},
		"the lost shard ran again and reported":        {[]model.E2ERunReport{reportOf(pw(".P.", shards(1, 3, 4))), reportOf(pw("P.P", shards(2)))}, passed},
		"an earlier attempt that names no shard":       {[]model.E2ERunReport{reportOf(pw("PP", shards(2))), reportOf(pw("PF", red))}, unknown},
		"one of two lost shards ran again":             {[]model.E2ERunReport{reportOf(pw(".P.", shards(1, 3, 4))), reportOf(pw("P..", shards(2, 3)))}, unknown},
		"the other tool failed and did not run again":  {[]model.E2ERunReport{reportOf(pw("PP")), reportOf(pw("FP", red), toolRun(model.E2ECypress, "F"))}, Verdict{Failed: 1}},
		"the other tool passed and did not run again":  {[]model.E2ERunReport{reportOf(pw("PP")), reportOf(pw("FP", red), toolRun(model.E2ECypress, "P"))}, passed},
		"a test that never ran, then ran":              {[]model.E2ERunReport{reportOf(pw("PP")), reportOf(pw("FN", red))}, passed},
		"three attempts, the newest result of each":    {[]model.E2ERunReport{reportOf(pw("..P")), reportOf(pw(".PF", red)), reportOf(pw("PFF", red))}, passed},
		"a report the newest attempt left out":         {[]model.E2ERunReport{noted(model.SkipFailed, pw("PP")), reportOf(pw("FP", red))}, unknown},
		"a report that was not read before":            {[]model.E2ERunReport{reportOf(pw("PP")), noted(model.SkipFailed, pw("P.", red))}, passed},
		"a job that ran again and left no report":      {[]model.E2ERunReport{noted(model.SkipRanAgain, pw("P.")), reportOf(pw("PP"))}, unknown},
		"a rerun of which no report could be read":     {[]model.E2ERunReport{noted(model.SkipTooLarge), reportOf(pw("PP"))}, unknown},
	} {
		if got := judge(c.attempts); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
	kept := reportOf(pw("PF", red))
	kept.Runs[0].Tests[1].FromAttempt = 1
	if got := judge([]model.E2ERunReport{kept}); got != (Verdict{Failed: 1}) {
		t.Errorf("a failure kept from an attempt that is not here: %+v", got)
	}
	first := reportOf(pw("PF", shards(2, 3), red))
	judge([]model.E2ERunReport{first, reportOf(pw("PP", shards(3)))})
	if !slices.Equal(first.Runs[0].Shards.Missing, []int{2, 3}) {
		t.Errorf("the report was changed: %v", first.Runs[0].Shards.Missing)
	}
}

func TestATestInQuarantineDoesNotDecideAVerdict(t *testing.T) {
	t.Parallel()
	aside := func(places string, expired bool) func(*model.E2ERun) {
		return func(r *model.E2ERun) {
			for i := range r.Tests {
				if i < len(places) && places[i] == 'q' {
					r.Tests[i].Quarantine = &model.QuarantineEntry{Expired: expired}
				}
			}
		}
	}
	failed := status(model.E2EAttemptFailed)
	for name, c := range map[string]struct {
		run  model.E2ERun
		want Verdict
	}{
		"its failure":                {toolRun("go", "PFP", failed, aside(".q.", false)), Verdict{Passed: true}},
		"beside another failure":     {toolRun("go", "PFF", failed, aside(".q.", false)), Verdict{Failed: 1}},
		"it never ran":               {toolRun("go", "PNP", aside(".q.", false)), Verdict{Passed: true}},
		"its quarantine is over":     {toolRun("go", "PFP", failed, aside(".q.", true)), Verdict{Failed: 1}},
		"nothing else ran":           {toolRun("go", "F", failed, aside("q", false)), Verdict{}},
		"failed without a failure":   {toolRun("go", "PP", failed, aside(".q", false)), Verdict{}},
		"the tool was stopped":       {toolRun("go", "PF", status(model.E2EAttemptTimedOut), aside(".q", false)), Verdict{}},
		"an error outside the tests": {toolRun("go", "PF", failed, aside(".q", false), func(r *model.E2ERun) { r.Errors = 1 }), Verdict{}},
	} {
		if got := judge([]model.E2ERunReport{reportOf(c.run)}); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}
