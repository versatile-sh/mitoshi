package cost

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var billT0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func billJob(os string, labels []string, secs float64) model.Job {
	start := billT0
	end := billT0.Add(time.Duration(secs * float64(time.Second)))
	return model.Job{Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, OS: os, Labels: labels, StartedAt: &start, CompletedAt: &end}
}

func TestChargeRoundsEachJobUpToAWholeMinute(t *testing.T) {
	p := DefaultPrices()
	cases := []struct {
		name     string
		j        model.Job
		minutes  int
		billable int
		cost     int64
	}{
		{"60s is one minute", billJob("linux", nil, 60), 1, 1, 6000},
		{"61s is two minutes", billJob("linux", nil, 61), 2, 2, 12000},
		{"zero seconds still bills one minute", billJob("linux", nil, 0), 1, 1, 6000},
		{"windows 61s weighs four billable minutes", billJob("windows", nil, 61), 2, 4, 20000},
		{"macos is weighed ten times", billJob("macos", nil, 30), 1, 10, 62000},
		{"larger linux runner bills at its size rate", billJob("linux", []string{"ubuntu-latest-8-cores"}, 90), 2, 2, 44000},
	}
	for _, c := range cases {
		got := p.Charge(c.j, billT0.Add(time.Hour))
		if got.Minutes != c.minutes || got.Billable != c.billable || got.CostMicros != c.cost || got.SelfHosted {
			t.Errorf("%s: got %+v, want minutes %d billable %d cost %d", c.name, got, c.minutes, c.billable, c.cost)
		}
	}
}

func TestChargeSkippedAndUnstartedJobsBillNothing(t *testing.T) {
	p := DefaultPrices()
	skipped := billJob("linux", nil, 120)
	skipped.Conclusion = model.ConclusionSkipped
	if got := p.Charge(skipped, billT0); got.Minutes != 0 || got.CostMicros != 0 || got.Billable != 0 {
		t.Errorf("skipped job billed %+v", got)
	}
	if got := p.Charge(model.Job{Status: model.StatusQueued}, billT0); got.Minutes != 0 || got.CostMicros != 0 {
		t.Errorf("unstarted job billed %+v", got)
	}
}

func TestChargeKeepsSelfHostedMinutesApart(t *testing.T) {
	p := DefaultPrices()
	j := billJob("linux", []string{"self-hosted", "linux"}, 125)
	got := p.Charge(j, billT0.Add(time.Hour))
	if !got.SelfHosted || got.Minutes != 3 || got.Billable != 0 || got.CostMicros != 0 {
		t.Errorf("free self-hosted job: %+v", got)
	}
	p.SelfHostedRateMicros = 1500
	got = p.Charge(j, billT0.Add(time.Hour))
	if !got.SelfHosted || got.Billable != 0 || got.CostMicros != 4500 {
		t.Errorf("priced self-hosted job: %+v", got)
	}
}

func TestRateOfFallsBackThroughSuffixFamilyAndLinux(t *testing.T) {
	p := DefaultPrices()
	if got := p.RateOf("linux-2-cores"); got != p.Classes["linux"] {
		t.Errorf("two-core suffix: %+v", got)
	}
	if got := p.RateOf("windows-12-cores"); got != p.Classes["windows"] {
		t.Errorf("unknown windows size: %+v", got)
	}
	if got := p.RateOf("freebsd"); got != p.Classes["linux"] {
		t.Errorf("unknown family: %+v", got)
	}
}

func TestEditedRateChangesTheCharge(t *testing.T) {
	p := DefaultPrices()
	p.Classes["linux"] = Rate{Multiplier: 3, RateMicros: 7000}
	got := p.Charge(billJob("linux", nil, 61), billT0.Add(time.Hour))
	if got.Billable != 6 || got.CostMicros != 14000 {
		t.Errorf("edited linux rate: %+v", got)
	}
}

func TestValidateRejectsBadTables(t *testing.T) {
	bad := map[string]func(*Prices){
		"currency":        func(p *Prices) { p.Currency = "EUR" },
		"missing linux":   func(p *Prices) { delete(p.Classes, "linux") },
		"zero multiplier": func(p *Prices) { p.Classes["linux"] = Rate{0, 6000} },
		"big multiplier":  func(p *Prices) { p.Classes["linux"] = Rate{101, 6000} },
		"negative rate":   func(p *Prices) { p.Classes["linux"] = Rate{1, -1} },
		"huge rate":       func(p *Prices) { p.Classes["linux"] = Rate{1, 10_000_001} },
		"unknown key":     func(p *Prices) { p.Classes["Linux Big!"] = Rate{1, 1} },
		"negative self":   func(p *Prices) { p.SelfHostedRateMicros = -5 },
	}
	for name, edit := range bad {
		p := DefaultPrices()
		edit(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := DefaultPrices().Validate(); err != nil {
		t.Errorf("defaults rejected: %v", err)
	}
}

func TestDecodeRefusesUnknownFieldsAndTrailingJSON(t *testing.T) {
	for _, body := range []string{`{"currency":"USD","classes":{},"extra":1}`, `{"currency":"USD"} {}`, `[]`} {
		if _, err := Decode([]byte(body)); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
}

func TestDefaultsMatchTheListPricesOfTheDefaultTable(t *testing.T) {
	list := New(nil)
	p := DefaultPrices()
	cases := []model.Job{
		billJob("linux", nil, 60), billJob("windows", nil, 60), billJob("macos", nil, 60),
		billJob("linux", []string{"ubuntu-24.04-arm"}, 60),
		billJob("linux", []string{"ubuntu-latest-16-cores"}, 60),
		billJob("windows", []string{"windows-latest-32-cores"}, 60),
		billJob("macos", []string{"macos-latest-large"}, 60),
		billJob("macos", []string{"macos-latest-xlarge"}, 60),
	}
	for _, j := range cases {
		want := int64(list.Job(j, billT0.Add(time.Hour))*MicrosPerUnit + 0.5)
		if got := p.Charge(j, billT0.Add(time.Hour)).CostMicros; got != want {
			t.Errorf("%v: defaults price %d, list table %d", j.Labels, got, want)
		}
	}
}
