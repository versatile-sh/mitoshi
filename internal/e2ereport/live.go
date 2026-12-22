package e2ereport

import (
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

// SpecPath cleans the path of a spec that came live the way the readers of the reports do, so that both carry the same one.
func SpecPath(p string) string { return slashed(p) }

// Titles cleans the titles that lead to a test; see SpecPath.
func Titles(in []string) []string { return titlesOf(in) }

// Project cleans the name of a project or browser; see SpecPath.
func Project(s string) string { return line(s) }

// SuiteOutcome returns the outcome that s names, false for any other text.
func SuiteOutcome(s string) (model.E2EOutcome, bool) {
	switch o := model.E2EOutcome(s); o {
	case model.E2EPassed, model.E2EFailed, model.E2EFlaky, model.E2ESkipped, model.E2ENotRun:
		return o, true
	}
	return "", false
}

// SuiteStatus returns the final status of a suite that s names, empty for any other text.
func SuiteStatus(s string) string {
	if s == model.E2EAttemptTimedOut {
		return s
	}
	return runStatus(s)
}

// SuiteShards returns a shard, counted from 1, and how many there are; what is out of range is zero.
func SuiteShards(shard, shards int) (int, int) {
	if shard < 1 || shard > model.MaxSuiteShards {
		return 0, 0
	}
	if shards < shard || shards > model.MaxSuiteShards {
		return shard, 0
	}
	return shard, shards
}

// LiveName is a test as the lists of plain results show it: its project in brackets, then its titles.
func LiveName(project string, titles []string) string {
	name := strings.Join(titles, titleSep)
	if project != "" {
		name = "[" + project + "] " + name
	}
	return textx.Clip(name, model.MaxTestNameLen)
}

// Nth tells the nth test of a spec with one name apart from the first.
func Nth(n int) string { return " #" + strconv.Itoa(n) }

func suiteCount(n int) int { return min(max(n, 0), model.MaxSuiteCount) }

func suiteCountPtr(n *int) *int {
	if n == nil {
		return new(int)
	}
	return ptr(suiteCount(*n))
}

// CleanSuite returns the state of a suite as a server may keep it: sizes and numbers inside their limits, names cleaned like those of a report.
func CleanSuite(s model.SuiteState) model.SuiteState {
	s.Shard, s.Shards = SuiteShards(s.Shard, s.Shards)
	s.Status = SuiteStatus(s.Status)
	s.NotRun, s.Carried, s.Specs, s.SpecsOnly = suiteCount(s.NotRun), suiteCount(s.Carried), suiteCount(s.Specs), suiteCount(s.SpecsOnly)
	t := &s.Tests
	t.Passed, t.Failed, t.Skipped = suiteCount(t.Passed), suiteCount(t.Failed), suiteCount(t.Skipped)
	t.Flaky, t.NotRun = suiteCountPtr(t.Flaky), suiteCountPtr(t.NotRun)
	t.Tests = t.Passed + t.Failed + *t.Flaky + t.Skipped + *t.NotRun
	list := s.Trouble[:min(len(s.Trouble), model.MaxSuiteTrouble)]
	s.TroubleMore = suiteCount(suiteCount(s.TroubleMore) + len(s.Trouble) - len(list))
	s.Trouble = make([]model.SuiteTest, 0, len(list))
	for _, x := range list {
		if x.Spec = slashed(x.Spec); x.Spec == "" || (x.Outcome != model.E2EFailed && x.Outcome != model.E2EFlaky) {
			continue
		}
		x.Title, x.Project, x.FromAttempt = titlesOf(x.Title), line(x.Project), suiteCount(x.FromAttempt)
		if x.DurationMS != nil {
			x.DurationMS = ptr(millis(float64(*x.DurationMS)))
		}
		if x.Retries != nil {
			x.Retries = suiteCountPtr(x.Retries)
		}
		s.Trouble = append(s.Trouble, x)
	}
	running, ended := s.Running[:min(len(s.Running), model.MaxLiveRunning)], s.Finished[max(len(s.Finished)-model.MaxSuiteEnded, 0):]
	s.Running, s.Finished = nil, nil
	for _, r := range running {
		if name := slashed(r.Name); name != "" {
			s.Running = append(s.Running, model.LiveTest{Name: name, ElapsedS: max(r.ElapsedS, 0)})
		}
	}
	for _, r := range ended {
		if name := slashed(r.Pkg); name != "" && r.Seq > 0 && (r.Outcome == model.OutcomePass || r.Outcome == model.OutcomeFail || r.Outcome == model.OutcomeSkip) {
			s.Finished = append(s.Finished, model.TestResult{
				Seq: r.Seq, Pkg: name, Outcome: r.Outcome, DurationS: max(r.DurationS, 0), At: r.At, FromAttempt: suiteCount(r.FromAttempt),
			})
		}
	}
	return s
}
