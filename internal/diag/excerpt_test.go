package diag

import (
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func inLog(lines ...string) model.JobLog {
	return model.JobLog{Text: "2026-12-18T09:00:03.0000000Z " + strings.Join(lines, "\n2026-12-18T09:00:03.0000000Z ") + "\n"}
}

func brokenAt(name string) model.Job {
	at := testJob().StartedAt
	return model.Job{
		ID: 1, Name: "check", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, StartedAt: at, CompletedAt: at,
		Steps: []model.Step{{Number: 1, Name: name, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, StartedAt: at, CompletedAt: at}},
	}
}

func TestAnExcerptKeepsItsColumns(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		step      string
		log, want []string
	}{
		"TypeScript, the mark stands under the name": {
			"Run pnpm tsc",
			[]string{
				"##[group]Run pnpm tsc", "pnpm tsc", "##[endgroup]",
				"src/pay.ts:12:18 - error TS2551: Property 'totl' does not exist on type 'Cart'.", "",
				"12     total: cart.totl,",
				"                   ~~~~", "",
				"Found 1 error in src/pay.ts:12",
				"##[error]Process completed with exit code 2.",
			},
			[]string{
				"src/pay.ts:12:18 - error TS2551: Property 'totl' does not exist on type 'Cart'.", "",
				"12     total: cart.totl,",
				"                   ~~~~",
			},
		},
		"Go, a table of tabs under the line of the test": {
			"Run go test ./...",
			[]string{
				"##[group]Run go test ./...", "go test ./...", "##[endgroup]",
				"--- FAIL: TestPay (0.01s)",
				"    pay_test.go:31: ",
				"        \tError Trace:\t/shop/pay_test.go:31",
				"        \tError:      \tNot equal: ",
				"        \t            \texpected: 4",
				"        \t            \tactual  : 3",
				"FAIL", "FAIL\texample.com/shop\t0.012s", "FAIL",
				"##[error]Process completed with exit code 1.",
			},
			[]string{
				"pay_test.go:31:",
				"        Error Trace:    /shop/pay_test.go:31",
				"        Error:          Not equal:",
				"                        expected: 4",
				"                        actual  : 3",
			},
		},
	} {
		got := Diagnose(Input{Job: brokenAt(tc.step), Log: inLog(tc.log...)})
		if len(got) != 1 || !slices.Equal(got[0].Excerpt, tc.want) {
			t.Errorf("%s: failures = %+v\nwant the excerpt\n%s", name, got, strings.Join(tc.want, "\n"))
		}
	}
}

func TestAnExcerptLosesOnlyTheSharedIndent(t *testing.T) {
	t.Parallel()
	got := cleanExcerpt([]string{"", "      > 41 |   await pay()", "           |         ^", "", "\t\tat checkout.spec.ts:41", " "})
	if want := []string{"> 41 |   await pay()", "     |         ^", "", "  at checkout.spec.ts:41"}; !slices.Equal(got, want) {
		t.Errorf("excerpt = %q, want %q", got, want)
	}
	long := cleanExcerpt([]string{strings.Repeat(" ", 900) + "a", strings.Repeat(" ", 898) + "b"})
	if want := []string{"  a", "b"}; !slices.Equal(long, want) {
		t.Errorf("a wide excerpt = %q, want %q", long, want)
	}
}
