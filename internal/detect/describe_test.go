package detect

import "testing"

func TestDescribeCoversEveryCatalogDetector(t *testing.T) {
	t.Parallel()
	got := map[string]DetectorInfo{}
	for _, d := range Describe() {
		got[d.ID] = d
	}
	for _, d := range Catalog() {
		info, ok := got[d.ID()]
		if !ok {
			t.Fatalf("detector %s missing", d.ID())
		}
		if info.Name == "" || info.Thresholds[0].Key != MinSavingKey {
			t.Fatalf("detector %s: bad info %+v", d.ID(), info)
		}
	}
}

func TestDescribeDefaultsPassTheirOwnValidation(t *testing.T) {
	t.Parallel()
	for _, d := range Describe() {
		for _, th := range d.Thresholds {
			if th.Key == MinSavingKey {
				continue
			}
			if th.Default == 0 && th.Key != "budget_usd" {
				t.Fatalf("%s.%s has no default", d.ID, th.Key)
			}
			if err := CheckThreshold(d.ID, th.Key, th.Default); err != nil && !(th.Key == "budget_usd") {
				t.Fatalf("%s.%s default %v rejected: %v", d.ID, th.Key, th.Default, err)
			}
		}
	}
}

func TestDescribeDefaultsMatchDefaultConfig(t *testing.T) {
	t.Parallel()
	d := DefaultConfig()
	want := map[string]float64{"PAR001.ratio": d.ShardRatio, "REG001.history_runs": float64(d.HistoryRuns), "REL003.ratio": d.TimeoutRatio}
	for _, info := range Describe() {
		for _, th := range info.Thresholds {
			if w, ok := want[info.ID+"."+th.Key]; ok && w != th.Default {
				t.Fatalf("%s.%s default %v, want %v", info.ID, th.Key, th.Default, w)
			}
		}
	}
}
