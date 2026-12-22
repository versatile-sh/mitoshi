package detect

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"testing"
)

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

func TestEveryDetectorAndNumberIsSaidInWords(t *testing.T) {
	t.Parallel()
	categories := []string{CategoryDuration, CategorySharding, CategoryCache, CategoryResources, CategoryFailures, CategoryOps}
	for _, d := range Catalog() {
		if _, ok := abouts[d.ID()]; !ok {
			t.Errorf("detector %s has no words", d.ID())
		}
	}
	for _, d := range Describe() {
		if d.Name == d.ID || d.Summary == "" || !slices.Contains(categories, d.Category) {
			t.Errorf("detector %s has an incomplete entry: %+v", d.ID, d)
		}
		keys := []string{}
		for _, th := range d.Thresholds {
			keys = append(keys, th.Key)
			if th.Label == "" || th.Label == th.Key || th.Help == "" || !slices.Contains([]string{"x", "s", "share", "jobs", "%", "cores", "runs", "usd"}, th.Unit) {
				t.Errorf("%s.%s has no words: %+v", d.ID, th.Key, th)
			}
			if th.Low < th.Min || th.High > th.Max || th.MinOpen && th.Low == th.Min || th.Default < th.Low || th.Default > th.High || th.Step <= 0 {
				t.Errorf("%s.%s: the range %v to %v by %v does not hold %v, or leaves %v to %v", d.ID, th.Key, th.Low, th.High, th.Step, th.Default, th.Min, th.Max)
			}
		}
		slices.Sort(keys)
		if want := append([]string{MinSavingKey}, Tunables()[d.ID]...); !slices.Equal(keys, slices.Sorted(slices.Values(want))) {
			t.Errorf("%s has the numbers %v, want %v", d.ID, keys, want)
		}
		if n := len(abouts[d.ID].scales); n != len(d.Thresholds)-1 {
			t.Errorf("%s has words for %d numbers, want %d", d.ID, n, len(d.Thresholds)-1)
		}
	}
}

func TestTheSchemaOfTheFileKnowsEveryNumber(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../docs/config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	type number struct {
		Type             string   `json:"type"`
		Minimum          *float64 `json:"minimum"`
		ExclusiveMinimum *float64 `json:"exclusiveMinimum"`
		Maximum          *float64 `json:"maximum"`
		Default          *float64 `json:"default"`
	}
	var schema struct {
		Properties struct {
			Thresholds struct {
				Properties map[string]struct {
					Properties map[string]number `json:"properties"`
				} `json:"properties"`
				PatternProperties map[string]any `json:"patternProperties"`
			} `json:"thresholds"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	var others []*regexp.Regexp
	for pattern := range schema.Properties.Thresholds.PatternProperties {
		others = append(others, regexp.MustCompile(pattern))
	}
	for _, d := range Describe() {
		_, named := schema.Properties.Thresholds.Properties[d.ID]
		if alike := slices.ContainsFunc(others, func(re *regexp.Regexp) bool { return re.MatchString(d.ID) }); named == alike {
			t.Errorf("the schema knows %s by its name: %v, by a pattern: %v", d.ID, named, alike)
		}
		for _, th := range d.Thresholds {
			if th.Key == MinSavingKey {
				continue
			}
			n, ok := schema.Properties.Thresholds.Properties[d.ID].Properties[th.Key]
			low := n.Minimum
			if th.MinOpen {
				low = n.ExclusiveMinimum
			}
			switch {
			case !ok:
				t.Errorf("the schema does not know %s.%s", d.ID, th.Key)
			case low == nil || *low != th.Min || n.Maximum == nil || *n.Maximum != th.Max || n.Default == nil || *n.Default != th.Default || (n.Type == "integer") != th.Integer:
				t.Errorf("the schema has another range for %s.%s: %+v, want %+v", d.ID, th.Key, n, th)
			}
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
