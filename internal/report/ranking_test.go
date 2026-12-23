package report

import (
	"fmt"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func ranked(t *testing.T, rep model.TestsReport) string {
	t.Helper()
	var out strings.Builder
	if err := WriteTests(&out, "acme/shop", "7d", rep, cli.Screen{Width: 80}); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestTheTestsOfARepositoryAreALineEachWithTheirNumbers(t *testing.T) {
	t.Parallel()
	slow := make([]model.TestStat, 7)
	for i := range slow {
		slow[i] = model.TestStat{Name: fmt.Sprintf("Test%d", i), Suite: "acme.com/shop", Runs: 3, P50S: 41, P95S: 72}
	}
	slow[1].P95S = 41
	got := ranked(t, model.TestsReport{
		Failing:     []model.TestStat{{Name: "pays\n\x1b[31mtwice", File: "cart.spec.ts", Suite: "cart", Project: "firefox", Runs: 1, Failed: 1}},
		Slowest:     slow,
		Quarantined: []model.TestStat{{Name: "TestOld", Runs: 9, Failed: 4}},
		Coverage:    model.TestsCoverage{RunsWithReports: 1, Cases: 12, Pending: 2},
	})
	want := `acme/shop, the last 7 days
12 results of tests in 1 run

Fail most
  pays [31mtwice
    failed 1 of 1 time, cart.spec.ts, firefox

Slowest
  Test0
    usually 41s, sometimes 1m 12s, acme.com/shop
  Test1
    41s, acme.com/shop
  Test2
    usually 41s, sometimes 1m 12s, acme.com/shop
  Test3
    usually 41s, sometimes 1m 12s, acme.com/shop
  Test4
    usually 41s, sometimes 1m 12s, acme.com/shop
  And 2 more. --format json has them all.

Set aside (quarantine)
  TestOld
    failed 4 of 9 times

The reports of 2 more runs are still being read. Ask again in a minute.
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestAShortListOfTestsSaysWhy(t *testing.T) {
	t.Parallel()
	for want, c := range map[string]model.TestsCoverage{
		"12 results of tests in 2 runs\nNo test failed.\n":                                                                                   {RunsConsidered: 3, RunsWithReports: 2, Cases: 12},
		"\nNo run ended in this time. --since 30d looks further back.\n":                                                                     {},
		"\nThe test reports of the runs could not be read. Ask again, and see mitoshi\ndoctor.\n":                                            {RunsConsidered: 3, RunsFailed: 3},
		"\nNone of 3 runs kept a test report. Upload one with actions/upload-artifact under\na name that matches *junit*, *test-results*.\n": {RunsConsidered: 3, Globs: []string{"*junit*", "*test-results*"}},
	} {
		if got := ranked(t, model.TestsReport{Coverage: c}); got != "acme/shop, the last 7 days\n"+want {
			t.Errorf("%+v:\n%s\nwant\n%s", c, got, want)
		}
	}
}
