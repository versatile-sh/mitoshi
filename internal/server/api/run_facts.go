package api

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxFailedJobs   = 25
	maxRunCauses    = 12
	maxCauseMessage = 200
	outdatedTTL     = 5 * time.Minute
)

var errNotHeld = errors.New("nobody read this run yet")

type foundCause struct {
	model.FailureCause
	jobs  []string
	lines []int
	flaky bool
}

type runFacts struct {
	run      model.Run
	analysed bool
	config   string
	asked    string
	findings []model.Finding
	jobs     []model.FailedJob
	causes   []foundCause
}

type heldReader interface {
	Held(repo string, id int64, attempt int) (model.RunView, bool)
}

func (f runFacts) current() bool { return f.analysed && f.config == f.asked }

func factsTTL(f runFacts) time.Duration {
	switch {
	case !f.analysed:
		return loaderFailTTL
	case !f.current():
		return outdatedTTL
	}
	return 0
}

func (s *Handlers) readFacts(ctx context.Context, ref scanRef) (runFacts, error) {
	digest := s.analysisDigest()
	if hub, ok := s.deps.Hub.(heldReader); ok {
		if v, held := hub.Held(ref.repo, ref.rs.ID, ref.rs.Attempt); held && !v.Analysis.Unread() {
			return factsOf(v, digest), nil
		}
	}
	if e, ok := s.loader.result(ctx, refKey(ref)); ok && e.err == nil {
		return runFacts{run: e.val.Run, asked: digest, jobs: failedJobsOf(e.val.Run)}, nil
	}
	return runFacts{}, errNotHeld
}

func (s *Handlers) heldFacts(ctx context.Context, refs []scanRef) []outcome[runFacts] {
	digest := s.forgetOutdated()
	for _, ref := range refs {
		key := refKey(ref)
		if known, ok := s.facts.result(ctx, key); ok && known.val.current() {
			continue
		}
		if e, ok := s.viewLoader.result(ctx, key); ok && e.err == nil && !e.val.Analysis.Unread() && e.val.Analysis.Config == digest {
			s.facts.keep(key, factsOf(e.val, digest), e.made)
		}
	}
	return s.facts.each(ctx, refs, s.lightWait)
}

func factsOf(v model.RunView, digest string) runFacts {
	f := runFacts{run: v.Run, analysed: true, config: v.Analysis.Config, asked: digest, findings: v.Analysis.Findings}
	f.run.Jobs = nil
	if isFailure(v.Run.Conclusion) {
		f.jobs = brokenJobsOf(v)
		f.causes = causesOf(v)
	}
	return f
}

func failedJobsOf(run model.Run) []model.FailedJob {
	var out []model.FailedJob
	for _, j := range run.Jobs {
		if !isFailure(j.Conclusion) || len(out) == maxFailedJobs {
			continue
		}
		job := model.FailedJob{Name: j.Name, TimedOut: j.Conclusion == model.ConclusionTimedOut}
		for _, st := range j.Steps {
			if isFailure(st.Conclusion) {
				job.Step = st.Name
				break
			}
		}
		out = append(out, job)
	}
	return out
}

func brokenJobsOf(v model.RunView) []model.FailedJob {
	failed := failedJobsOf(v.Run)
	if v.Diagnosis == nil {
		return failed
	}
	names, reporting := jobNames(v.Run), map[string]bool{}
	for _, f := range v.Diagnosis.Failures {
		if f.Kind != model.FailGate {
			continue
		}
		for _, id := range jobsHit(f) {
			reporting[names[id]] = true
		}
	}
	broken := slices.DeleteFunc(slices.Clone(failed), func(j model.FailedJob) bool { return reporting[j.Name] })
	if len(broken) == 0 {
		return failed
	}
	return broken
}

func jobsHit(f model.Failure) []int64 {
	if len(f.JobIDs) > 0 {
		return f.JobIDs
	}
	return []int64{f.JobID}
}

func jobNames(run model.Run) map[int64]string {
	names := make(map[int64]string, len(run.Jobs))
	for _, j := range run.Jobs {
		names[j.ID] = j.Name
	}
	return names
}

func causesOf(v model.RunView) []foundCause {
	var out []foundCause
	if v.Diagnosis != nil {
		out = diagnosedCauses(v.Run, v.Diagnosis.Failures)
	} else {
		out = findingCauses(v.Run, v.Analysis.Findings)
	}
	out = append(out, unexplainedJobs(v.Run, out)...)
	return firstCauses(mergeCauses(out))
}

func firstCauses(merged []foundCause) []foundCause {
	kept := map[string]bool{}
	return slices.DeleteFunc(merged, func(c foundCause) bool {
		key := causeKey(c.FailureCause)
		if c.Rule != "" {
			key = strings.Join([]string{c.Kind, c.Tool, c.Rule}, "\x00")
		}
		if !kept[key] && len(kept) == maxRunCauses {
			return true
		}
		kept[key] = true
		return false
	})
}

func diagnosedCauses(run model.Run, failures []model.Failure) []foundCause {
	names := jobNames(run)
	var real, echoes []foundCause
	for _, f := range failures {
		c := foundCause{
			FailureCause: model.FailureCause{Kind: f.Kind, Tool: f.Tool, Rule: f.Rule, Title: f.Title, Test: f.Test, File: f.File, Message: f.Message, Hint: f.Hint},
			flaky:        f.Flaky || f.Quarantined,
		}
		if f.Line > 0 {
			c.lines = []int{f.Line}
		}
		for _, id := range jobsHit(f) {
			if name := names[id]; name != "" {
				c.jobs = append(c.jobs, name)
			}
		}
		if f.Kind == model.FailGate || f.Kind == model.FailCancelled {
			echoes = append(echoes, c)
		} else {
			real = append(real, c)
		}
	}
	if len(real) == 0 {
		return echoes
	}
	return real
}

var findingKinds = map[string]string{
	"FAIL001": model.FailTest, "FAIL002": model.FailLint, "FAIL003": model.FailBuild, "FAIL004": model.FailInfra,
	"FAIL005": model.FailDependency, "FAIL006": model.FailPermission, "FAIL007": model.FailTest,
}

const flakyDetector = "FAIL007"

func findingCauses(run model.Run, findings []model.Finding) []foundCause {
	names := jobNames(run)
	var out []foundCause
	for _, f := range findings {
		kind, ok := findingKinds[f.Detector]
		if !ok {
			continue
		}
		c := foundCause{
			FailureCause: model.FailureCause{Kind: kind, Title: f.Title, Test: f.Untrusted["test"], File: f.Untrusted["file"], Message: f.Untrusted["message"], Hint: f.Action.Text},
			flaky:        f.Detector == flakyDetector,
		}
		c.Tool, _ = f.Action.Params["tool"].(string)
		if name := cmp.Or(names[f.JobID], f.Untrusted["job"]); name != "" {
			c.jobs = []string{name}
		}
		out = append(out, c)
	}
	return out
}

func unexplainedJobs(run model.Run, known []foundCause) []foundCause {
	var out []foundCause
	for _, j := range failedJobsOf(run) {
		explained := slices.ContainsFunc(known, func(c foundCause) bool { return slices.Contains(c.jobs, j.Name) })
		switch {
		case explained:
		case j.TimedOut:
			out = append(out, foundCause{FailureCause: model.FailureCause{Kind: model.FailTimeout, Title: "Job timed out"}, jobs: []string{j.Name}})
		case len(known) == 0 && j.Step != "":
			out = append(out, foundCause{FailureCause: model.FailureCause{Kind: model.FailUnknown, Title: "Step \"" + j.Step + "\" failed"}, jobs: []string{j.Name}})
		case len(known) == 0:
			out = append(out, foundCause{FailureCause: model.FailureCause{Kind: model.FailUnknown, Title: "Job " + j.Name + " failed"}, jobs: []string{j.Name}})
		}
	}
	return out
}

func mergeCauses(found []foundCause) []foundCause {
	at := map[string]int{}
	var out []foundCause
	for _, c := range found {
		c.Message = clipText(c.Message, maxCauseMessage)
		key := causeKey(c.FailureCause)
		i, seen := at[key]
		if !seen {
			at[key] = len(out)
			out = append(out, c)
			continue
		}
		out[i].jobs = withNew(out[i].jobs, c.jobs)
		out[i].lines = withNew(out[i].lines, c.lines)
		out[i].flaky = out[i].flaky && c.flaky
	}
	return out
}

func withNew[T comparable](have, more []T) []T {
	for _, v := range more {
		if !slices.Contains(have, v) {
			have = append(have, v)
		}
	}
	return have
}

func causeKey(c model.FailureCause) string {
	return strings.Join([]string{c.Kind, c.Repo, c.Tool, cmp.Or(c.Test, c.File), c.Title}, "\x00")
}

func sharedCause(kind string) bool {
	switch kind {
	case model.FailInfra, model.FailDependency, model.FailPermission, model.FailTimeout:
		return true
	}
	return false
}

func clipText(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return strings.TrimSpace(s[:cut]) + "…"
}
