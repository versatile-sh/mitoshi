package detect_test

import (
	"strings"
	"testing"

	"github.com/versatile-sh/versatile-actions/internal/detect"
	"github.com/versatile-sh/versatile-actions/internal/model"
)

type fakeDetector struct {
	id string
	fs []model.Finding
}

func (f fakeDetector) ID() string                         { return f.id }
func (f fakeDetector) Needs() []string                    { return []string{"jobs"} }
func (f fakeDetector) Detect(model.Input) []model.Finding { return f.fs }

func ids(ds []model.Detector) map[string]bool {
	m := map[string]bool{}
	for _, d := range ds {
		m[d.ID()] = true
	}
	return m
}

func TestRegisterAddsToCatalogAndRejectsDuplicates(t *testing.T) {
	t.Parallel()
	if !ids(detect.Catalog())["REGTEST1"] {
		detect.Register(fakeDetector{id: "REGTEST1"})
	}
	if !ids(detect.Catalog())["REGTEST1"] {
		t.Fatal("registered detector missing from the catalog")
	}
	for _, id := range []string{"REGTEST1", "PAR001", ""} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Register(%q) must panic", id)
				}
			}()
			detect.Register(fakeDetector{id: id})
		}()
	}
}

func TestBuildDisableExtraAndUnknown(t *testing.T) {
	t.Parallel()
	extra := fakeDetector{id: "BUILDX1"}
	ds, err := detect.Build(detect.BuildSpec{Disable: []string{"PAR004"}, Extra: []model.Detector{extra}})
	if err != nil {
		t.Fatal(err)
	}
	got := ids(ds)
	if got["PAR004"] || !got["PAR001"] || !got["BUILDX1"] {
		t.Fatalf("ids = %v", got)
	}
	if _, err := detect.Build(detect.BuildSpec{Disable: []string{"NOPE001"}}); err == nil {
		t.Error("disabling an unknown detector must fail")
	}
	if _, err := detect.Build(detect.BuildSpec{Extra: []model.Detector{fakeDetector{id: "PAR001"}}}); err == nil {
		t.Error("an Extra detector with a taken id must fail")
	}
}

func TestBuildMinSavingDropsSmallFindings(t *testing.T) {
	t.Parallel()
	small, big := 5.0, 50.0
	d := fakeDetector{id: "BUILDX2", fs: []model.Finding{
		{ID: "a", Savings: model.Savings{Seconds: &small}},
		{ID: "b", Savings: model.Savings{Seconds: &big}},
		{ID: "c"},
	}}
	ds, err := detect.Build(detect.BuildSpec{Extra: []model.Detector{d}})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range ds {
		if x.ID() == "BUILDX2" && len(x.Detect(model.Input{})) != 3 {
			t.Fatal("without a floor every finding stays")
		}
	}
	th := map[string]map[string]float64{"BUILDX2": {detect.MinSavingKey: 10}}
	ds, err = detect.Build(detect.BuildSpec{Extra: []model.Detector{d}, Thresholds: th})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range ds {
		if x.ID() != "BUILDX2" {
			continue
		}
		got := x.Detect(model.Input{})
		if len(got) != 2 || got[0].ID != "b" || got[1].ID != "c" {
			t.Fatalf("with a 10 s floor: %+v", got)
		}
	}
}

func TestThresholdOverrideChangesPAR001Outcome(t *testing.T) {
	t.Parallel()
	r := loadRun(t)
	count := func(cfg model.Config) int {
		a := detect.Analyze(model.Input{Run: r, Now: r.ObservedAt, Config: cfg}, detect.All())
		return len(byDetector(a, "PAR001"))
	}
	if got := count(model.Config{}); got != 2 {
		t.Fatalf("defaults: PAR001 = %d, want 2", got)
	}
	strict, err := detect.ApplyThresholds(detect.DefaultConfig(), map[string]map[string]float64{"PAR001": {"ratio": 2.5}})
	if err != nil {
		t.Fatal(err)
	}
	if got := count(strict); got != 1 {
		t.Errorf("ratio 2.5: PAR001 = %d, want 1 (only the 2.70 group)", got)
	}
	huge, err := detect.ApplyThresholds(detect.DefaultConfig(), map[string]map[string]float64{"PAR001": {"gap_s": 5000}})
	if err != nil {
		t.Fatal(err)
	}
	if got := count(huge); got != 0 {
		t.Errorf("gap_s 5000: PAR001 = %d, want 0", got)
	}
}

func TestApplyThresholdsKeepsDefaultsAndValidates(t *testing.T) {
	t.Parallel()
	base := detect.DefaultConfig()
	out, err := detect.ApplyThresholds(base, nil)
	if err != nil || out.ShardRatio != base.ShardRatio || out.Thresholds != nil {
		t.Fatalf("no thresholds must change nothing: %+v %v", out, err)
	}
	out, err = detect.ApplyThresholds(base, map[string]map[string]float64{"PAR004": {"min_s": 10}, "REG001": {"history_runs": 20}})
	if err != nil {
		t.Fatal(err)
	}
	if detect.Param(out, "PAR004", "min_s", 120) != 10 || out.HistoryRuns != 20 || base.HistoryRuns != 10 {
		t.Errorf("out = %+v base = %+v", out, base)
	}
	bad := []struct {
		id, key string
		v       float64
		want    string
	}{
		{"NOPE001", "ratio", 1, "unknown detector"},
		{"PAR001", "typo", 1, "no threshold"},
		{"PAR001", "ratio", 0.5, ">= 1"},
		{"PAR001", "gap_s", 0, "> 0"},
		{"REG001", "history_runs", 2.5, "whole"},
		{"REL003", "ratio", 1.5, "<= 1"},
		{"PAR002", "ratio", 1, "no threshold"},
	}
	for _, tc := range bad {
		err := detect.CheckThreshold(tc.id, tc.key, tc.v)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s.%s=%v: err = %v, want %q", tc.id, tc.key, tc.v, err, tc.want)
		}
	}
	if err := detect.CheckThreshold("PAR002", detect.MinSavingKey, 30); err != nil {
		t.Errorf("min_saving_s applies to every detector: %v", err)
	}
}

func TestDefaultsUnchangedWithoutThresholds(t *testing.T) {
	t.Parallel()
	r := loadRun(t)
	a := detect.Analyze(model.Input{Run: r, Now: r.ObservedAt}, detect.All())
	b := detect.Analyze(model.Input{Run: r, Now: r.ObservedAt, Config: detect.DefaultConfig()}, detect.All())
	if len(a.Findings) != len(b.Findings) {
		t.Fatalf("findings differ: %d vs %d", len(a.Findings), len(b.Findings))
	}
}
