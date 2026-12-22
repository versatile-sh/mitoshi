package report

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	defaultStatusName = "mitoshi / tests"
	statusTextCap     = 140
	statusNameCap     = 100
)

const (
	stateSuccess = "success"
	stateFailure = "failure"
	stateError   = "error"
	statePending = "pending"
)

type verdict struct{ state, text string }

type counts struct {
	tests, passed, failed, skipped, notRun, flaky int

	fresh, known, unknown, aside int
	flakyKnown                   bool
}

func countsOf(c model.E2EComparison) counts {
	n := counts{flakyKnown: true, fresh: pick(c, newFailures).count, known: pick(c, knownFailures).count, unknown: pick(c, unknownFailures).count}
	for _, t := range c.Runs {
		n.tests, n.passed, n.failed, n.skipped = n.tests+t.Totals.Tests, n.passed+t.Totals.Passed, n.failed+t.Totals.Failed, n.skipped+t.Totals.Skipped
		if t.Totals.NotRun != nil {
			n.notRun += *t.Totals.NotRun
		}
		if t.Totals.Flaky != nil {
			n.flaky += *t.Totals.Flaky
		} else {
			n.flakyKnown = false
		}
	}
	n.aside = pick(c, asideFailures).count
	n.failed -= n.aside
	n.flaky -= pick(c, asideFlaky).count
	return n
}

func (n counts) split() string {
	var said []string
	for _, p := range []struct {
		n    int
		what string
	}{{n.fresh, " new"}, {n.known, " known"}, {n.unknown, " with nothing to compare with"}, {n.aside, " more in quarantine"}} {
		if p.n > 0 {
			said = append(said, strconv.Itoa(p.n)+p.what)
		}
	}
	return strings.Join(said, ", ")
}

func (n counts) notKnown() string {
	fresh, unknown := plural(n.fresh, "new failure", "new failures"), n.failed-n.known-n.fresh
	switch {
	case unknown == 0:
		return fresh
	case n.fresh == 0:
		return plural(unknown, "failure", "failures") + " with nothing to compare with"
	}
	return fresh + " and " + strconv.Itoa(unknown) + " with nothing to compare with"
}

func (n counts) over(l config.TestLimits) []string {
	above := func(got int, limit *int) bool { return limit != nil && got > *limit }
	allowed := func(limit *int) string {
		if limit == nil {
			return ""
		}
		return fmt.Sprintf(" (%d allowed)", *limit)
	}
	failed := l.Failed
	if failed == nil && l.NewFailed == nil {
		failed = new(int)
	}
	var out []string
	if above(n.failed, failed) {
		out = append(out, fmt.Sprintf("%d of %s failed%s: %s", n.failed, plural(n.tests, "test", "tests"), allowed(l.Failed), n.split()))
	}
	if above(n.failed-n.known, l.NewFailed) {
		out = append(out, n.notKnown()+allowed(l.NewFailed))
	}
	if above(n.flaky, l.Flaky) {
		out = append(out, plural(n.flaky, "flaky test", "flaky tests")+allowed(l.Flaky))
	}
	return out
}

func (n counts) unproven(l config.TestLimits) []string {
	var out []string
	switch {
	case n.tests == 0:
		out = append(out, "the report holds no test")
	case n.passed+n.failed+n.flaky+n.aside == 0:
		out = append(out, "none of "+plural(n.tests, "test", "tests")+" ran")
	case n.failed == 0 && n.notRun > 0:
		out = append(out, plural(n.notRun, "test", "tests")+" did not run")
	}
	if l.Flaky != nil && !n.flakyKnown {
		out = append(out, "a report does not tell which tests are flaky")
	}
	return out
}

func (n counts) good() string {
	text := fmt.Sprintf("%d of %s passed", n.passed, plural(n.tests, "test", "tests"))
	for _, p := range []struct {
		n    int
		what string
	}{{n.failed, " failed as allowed"}, {n.aside, " failed in quarantine"}, {n.flaky, " flaky"}, {n.skipped, " skipped"}, {n.notRun, " did not run"}} {
		if p.n > 0 {
			text += ", " + strconv.Itoa(p.n) + p.what
		}
	}
	return text
}

func judge(t testResults, l config.TestLimits) verdict {
	if t.err != nil {
		return verdict{stateError, sentence(unreadTests)}
	}
	missing := missingParts(t.E2EComparison)
	if !t.found() && !t.Running {
		return verdict{stateError, sentence(strings.Join(append([]string{"no test report was found"}, missing...), "; "))}
	}
	n := countsOf(t.E2EComparison)
	over := n.over(l)
	if len(missing) == 0 {
		missing = n.unproven(l)
	}
	switch text := sentence(strings.Join(append(over, missing...), "; ")); {
	case len(over) > 0:
		return verdict{stateFailure, text}
	case t.Running:
		return verdict{statePending, "Other jobs of the run are still going"}
	case len(missing) > 0:
		return verdict{stateError, text}
	}
	return verdict{stateSuccess, n.good()}
}

func (o options) validStatus() error {
	if !o.status && o.statusName != defaultStatusName {
		return errors.New("--status-name needs --status")
	}
	if o.statusName == "" || len([]rune(o.statusName)) > statusNameCap || strings.ContainsFunc(o.statusName, unicode.IsControl) {
		return fmt.Errorf("--status-name must hold 1 to %d characters", statusNameCap)
	}
	return nil
}

func postStatus(ctx context.Context, api ghAPI, repo string, run model.Run, name string, v verdict) error {
	if run.SHA == "" {
		return errors.New("--status: the run has no head SHA")
	}
	text := []rune(v.text)
	if len(text) > statusTextCap {
		text = append(text[:statusTextCap-1], '…')
	}
	body := map[string]string{"state": v.state, "context": name, "description": string(text)}
	if run.URL != "" {
		body["target_url"] = run.URL
	}
	if err := api.Send(ctx, "POST", "/repos/"+repo+"/statuses/"+run.SHA, body, nil); err != nil {
		return fmt.Errorf("post the commit status, which needs statuses: write: %w", err)
	}
	return nil
}
