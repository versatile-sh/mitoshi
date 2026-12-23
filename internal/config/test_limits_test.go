package config_test

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/config"
)

func TestTestLimitsAreOptionalOneByOne(t *testing.T) {
	t.Parallel()
	if got := (*config.Config)(nil).TestLimits(); got != (config.TestLimits{}) {
		t.Errorf("no file = %+v", got)
	}
	c, err := config.Parse("x.yaml", []byte("tests:\n  limits:\n    new_failed: 0\n    flaky: 5\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := c.TestLimits()
	if got.Failed != nil || got.NewFailed == nil || *got.NewFailed != 0 || got.Flaky == nil || *got.Flaky != 5 {
		t.Errorf("limits = %+v", got)
	}
	if c, err = config.Parse("x.json", []byte(`{"tests":{"limits":{"failed":2}}}`), nil); err != nil || *c.TestLimits().Failed != 2 {
		t.Errorf("json = %+v, %v", c, err)
	}
}

func TestTestLimitsRefuseWhatIsNotACount(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]string{
		"{failed: -1}": "tests.limits.failed must be 0 or more", "{new_failed: 1.5}": "tests.limits.new_failed must be a whole number",
		"{flaky: many}": "tests.limits.flaky must be a number", "{flaky: null}": "tests.limits.flaky must be a number",
		"{known: 1}": `unknown key "known" in tests.limits`, "3": `tests.limits must hold its settings (failed, new_failed, flaky), got "3"`,
	} {
		if _, err := config.Parse("x.yaml", []byte("tests:\n  limits: "+body+"\n"), nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("limits %s: %v, want %q", body, err, want)
		}
	}
}
