package cost

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestABillIsPricedAsTheJobsItWasMadeFrom(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	job := func(os string, took time.Duration, labels ...string) model.Job {
		from := now.Add(-3 * time.Hour)
		to := from.Add(took)
		return model.Job{OS: os, Labels: labels, StartedAt: &from, CompletedAt: &to, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess}
	}
	skipped := job("", time.Minute, "ubuntu-latest")
	skipped.Conclusion = model.ConclusionSkipped
	run := model.Run{Jobs: []model.Job{
		job("", 61*time.Second, "ubuntu-latest"), job("", 10*time.Second, "ubuntu-latest"), job("", 7*time.Minute, "ubuntu-latest-8-cores"),
		job("macos", 3*time.Minute, "custom"), job("", 3*time.Minute, "custom"), job("", 5*time.Minute, "self-hosted", "gpu"), skipped,
	}}
	bill := BillOf(run.Jobs, now)
	if len(bill) != 5 || bill[0].Minutes != 3 {
		t.Fatalf("bill = %+v", bill)
	}
	raw, err := json.Marshal(bill)
	if err != nil {
		t.Fatal(err)
	}
	var kept []Billed
	if err := json.Unmarshal(raw, &kept); err != nil {
		t.Fatal(err)
	}
	for name, table := range map[string]Table{"the list prices": New(nil), "a price for a label": New(map[string]float64{"gpu": 0.5, "custom": 0.031}), "a price for a system": New(map[string]float64{"linux": 0.0333})} {
		var want float64
		for _, j := range run.Jobs {
			want += table.Job(j, now)
		}
		if got := table.Of(kept); got == nil || *got-want > 0.0005 || want-*got > 0.0005 {
			t.Errorf("%s: %v, want %.4f", name, got, want)
		}
	}
	if got := New(nil).Of(BillOf([]model.Job{skipped, {}}, now)); got != nil {
		t.Errorf("jobs that never started cost %v", *got)
	}
	if got := Fuller(bill[1:], bill); len(got) != len(bill) {
		t.Errorf("the bill of some of the jobs is taken for the one of all: %+v", got)
	}
	if got := Fuller(bill, nil); len(got) != len(bill) {
		t.Errorf("a bill is given away for none: %+v", got)
	}
	if bill := BillOf(nil, now); bill == nil || len(bill) != 0 {
		t.Errorf("a run without jobs has the bill %v, want an empty one", bill)
	}
}
