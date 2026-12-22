package cost

import (
	"strings"
	"testing"
)

func TestABudgetIsCheckedAndKeptWithThePrices(t *testing.T) {
	t.Parallel()
	body := func(budget string) []byte {
		return []byte(`{"currency":"USD","classes":{"linux":{"multiplier":1,"rate_micros":6000},"windows":{"multiplier":2,"rate_micros":10000},"macos":{"multiplier":10,"rate_micros":62000}},"self_hosted_rate_micros":0` + budget + `}`)
	}
	p, err := Decode(body(`,"budget":{"monthly_micros":250000000,"repositories":{"o/r":50000000}}`))
	if err != nil || p.Budget.Of("") != 250_000_000 || p.Budget.Of("o/r") != 50_000_000 || p.Budget.Of("o/x") != 0 {
		t.Errorf("budget = %+v, %v", p.Budget, err)
	}
	if p, err := Decode(body("")); err != nil || p.Budget != nil || p.Budget.Of("") != 0 {
		t.Errorf("a table without a budget: %+v, %v", p.Budget, err)
	}
	for name, bad := range map[string]string{
		"negative":        `,"budget":{"monthly_micros":-1}`,
		"too large":       `,"budget":{"monthly_micros":99999999999999999}`,
		"a bad name":      `,"budget":{"monthly_micros":1,"repositories":{"not a repo\n":5}}`,
		"a negative part": `,"budget":{"monthly_micros":1,"repositories":{"o/r":-5}}`,
		"unknown field":   `,"budget":{"monthly_micros":1,"yearly":5}`,
	} {
		if _, err := Decode(body(bad)); err == nil || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
