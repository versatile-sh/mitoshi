package junit

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const twoBrowsers = `<testsuites id="" name="" tests="2" failures="1" skipped="0" errors="0" time="2.1">
<testsuite name="cart.spec.ts" timestamp="2026-12-18T10:00:00.000Z" hostname="chromium" tests="1" failures="1" skipped="0" time="1" errors="0">
<testcase name="Cart › adds a product" classname="cart.spec.ts" time="1"><failure message="cart.spec.ts:9:5 adds a product" type="FAILURE">boom</failure></testcase>
</testsuite>
<testsuite name="cart.spec.ts" timestamp="2026-12-18T10:00:00.000Z" hostname="firefox" tests="1" failures="0" skipped="0" time="1.1" errors="0">
<testcase name="Cart › adds a product" classname="cart.spec.ts" time="1.1"></testcase>
</testsuite>
</testsuites>`

func TestParseKeepsBrowserProjectsApart(t *testing.T) {
	t.Parallel()
	got, err := Parse(strings.NewReader(twoBrowsers))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d cases, want one per project: %+v", len(got), got)
	}
	for _, c := range got {
		if c.Flaky {
			t.Errorf("a failure in one browser and a pass in another is not flaky: %+v", c)
		}
	}
	if got[0].Status != model.TestFailed || got[1].Status != model.TestPassed {
		t.Errorf("statuses = %s, %s", got[0].Status, got[1].Status)
	}
}
