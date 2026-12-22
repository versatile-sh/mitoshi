package model

import (
	"testing"
	"time"
)

func TestAQuarantineFindsTheTestInEveryFormat(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	q := NewQuarantine([]QuarantineEntry{
		{Suite: "tests/cart.spec.ts", Name: "shop › adds"},
		{Suite: "tests.test_cart.TestCart", Name: "test_total"},
		{Suite: "github.com/acme/shop", Name: "TestPay"},
		{Suite: "cart", Name: "is empty", File: "test/cart.test.js"},
	}, now)
	for name, c := range map[string]struct {
		spec   string
		titles []string
		want   string
	}{
		"the same names":               {"tests/cart.spec.ts", []string{"shop", "adds"}, "shop › adds"},
		"a class of a file":            {"tests/test_cart.py", []string{"TestCart", "test_total"}, "test_total"},
		"a subtest":                    {"github.com/acme/shop", []string{"TestPay", "with a card"}, "TestPay"},
		"a subtest in one text":        {"github.com/acme/shop", []string{"TestPay/with_a_card/twice"}, "TestPay"},
		"a file the ranking knows":     {"test/cart.test.js", []string{"cart", "is empty"}, "is empty"},
		"another test of the file":     {"tests/cart.spec.ts", []string{"shop", "adds two"}, ""},
		"a test with a longer name":    {"github.com/acme/shop", []string{"TestPayment"}, ""},
		"the same name, other file":    {"tests/basket.spec.ts", []string{"shop", "adds"}, ""},
		"only a group of titles above": {"tests/cart.spec.ts", []string{"shop"}, ""},
	} {
		got := ""
		if e := q.Of(c.spec, c.titles); e != nil {
			got = e.Name
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	if (Quarantine{}).Find("a", "b") != nil {
		t.Error("no quarantine finds nothing")
	}
}

func TestAQuarantineEnds(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	entry := func(name string, until time.Duration) QuarantineEntry {
		e := QuarantineEntry{Suite: "pkg", Name: name}
		if until != 0 {
			e.Until = new(now.Add(until))
		}
		return e
	}
	list := []QuarantineEntry{entry("TestForGood", 0), entry("TestSoon", time.Second), entry("TestNow", -1), entry("TestLongAgo", -time.Hour)}
	q := NewQuarantine(list, now)
	for name, holds := range map[string]bool{"TestForGood": true, "TestSoon": true, "TestNow": false, "TestLongAgo": false} {
		e := q.Find("pkg", name)
		if e == nil || e.Holds() != holds || e.Expired == holds {
			t.Errorf("%s = %+v, holds should be %v", name, e, holds)
		}
	}
	if active := ActiveQuarantine(list, now); len(active) != 2 || active[0].Name != "TestForGood" || active[1].Name != "TestSoon" {
		t.Errorf("active = %+v", active)
	}
	renewed := NewQuarantine([]QuarantineEntry{{Suite: "pkg", Name: "TestA/sub", Until: new(now.Add(-1))}, {Suite: "pkg", Name: "TestA › sub"}}, now)
	if !renewed.Find("pkg", "TestA/sub").Holds() {
		t.Error("an entry that holds comes before one that ended")
	}
	if (*QuarantineEntry)(nil).Holds() {
		t.Error("a test without an entry is in no quarantine")
	}
}
