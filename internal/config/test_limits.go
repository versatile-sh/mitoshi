package config

// TestLimits are how many browser tests may fail, fail anew or be flaky while the commit status stays green; nil sets no limit.
type TestLimits struct {
	Failed    *int
	NewFailed *int
	Flaky     *int
}

// TestLimits returns the limits of the commit status of browser tests; a nil receiver has none.
func (c *Config) TestLimits() TestLimits {
	if c == nil {
		return TestLimits{}
	}
	return c.Tests.Limits
}

func (d *decoder) testLimits(p pair, c *Config) {
	f := d.fields(p.val, "tests.limits", "failed", "new_failed", "flaky")
	for _, l := range []struct {
		key  string
		into **int
	}{{"failed", &c.Tests.Limits.Failed}, {"new_failed", &c.Tests.Limits.NewFailed}, {"flaky", &c.Tests.Limits.Flaky}} {
		lp, ok := f[l.key]
		if !ok {
			continue
		}
		n, ok := d.integer(lp, "tests.limits."+l.key)
		if !ok {
			continue
		}
		if n < 0 {
			d.fail(lp.line, "tests.limits.%s must be 0 or more", l.key)
			continue
		}
		*l.into = &n
	}
}
