package config_test

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/engine"
)

func TestCostPricesAreParsedAndConfigureTheEngine(t *testing.T) {
	t.Parallel()
	src := "cost:\n  prices:\n    ubuntu-latest: 0.01\n    my-runner: 0.5\n"
	c, err := config.Parse("mitoshi.yaml", []byte(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.CostPrices["ubuntu-latest"] != 0.01 || c.CostPrices["my-runner"] != 0.5 {
		t.Fatalf("prices = %v", c.CostPrices)
	}
	e := engine.New(nil, nil)
	if err := c.Configure(e, nil); err != nil {
		t.Fatal(err)
	}
}

func TestCostPricesRejectNegativeAndUnknownKeys(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"cost:\n  prices:\n    ubuntu-latest: -1\n":  "must be >= 0",
		"cost:\n  prices:\n    ubuntu-latest: abc\n": "must be a number",
		"cost:\n  currency: eur\n":                   "unknown key",
	}
	for src, want := range cases {
		_, err := config.Parse("mitoshi.yaml", []byte(src), nil)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%q: err = %v, want %q", src, err, want)
		}
	}
}
