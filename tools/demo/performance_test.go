package main

import (
	"bytes"
	"encoding/json"
	"math"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/delivery"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trend"
	"github.com/versatile-sh/mitoshi/internal/tuning"
)

type whatIfPage struct {
	tuning.WhatIf
	Recorded []tried `json:"recorded"`
}

func shapeOf(name string) any {
	switch {
	case strings.HasPrefix(name, "cost/window"):
		return &cost.Window{}
	case strings.HasPrefix(name, "cost/month"):
		return &cost.MonthReport{}
	case strings.HasPrefix(name, "queue/plan"):
		return &model.QueuePlan{}
	case strings.HasPrefix(name, "queue"):
		return &model.QueueReport{}
	case strings.HasPrefix(name, "trends/fleet"):
		return &trend.Report{}
	case name == "tuning.json":
		return &tuning.Report{}
	case name == "tuning/runners.json":
		return &tuning.RunnerReport{}
	case strings.HasPrefix(name, "tuning/whatif/"):
		return &whatIfPage{}
	case strings.HasPrefix(name, "tuning/storage"):
		return &tuning.StorageReport{}
	case strings.HasPrefix(name, "delivery"):
		return &delivery.Fleet{}
	}
	return nil
}

func kept(t *testing.T) map[string][]byte {
	t.Helper()
	files, err := filesUnder(committed)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestThePagesOfPerformanceHaveTheShapeOfTheAnswers(t *testing.T) {
	t.Parallel()
	seen := map[string]int{}
	for name, data := range kept(t) {
		into := shapeOf(name)
		if path.Ext(name) != ".json" || into == nil {
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(into); err != nil {
			t.Errorf("%s: %v; write it again with go run ./tools/demo", name, err)
		}
		if w, ok := into.(*whatIfPage); ok {
			for _, j := range w.Jobs {
				if j.Guessed {
					t.Errorf("%s: the needs of %s were guessed, although its workflow file is there to be read", name, j.ID)
				}
			}
		}
		seen[strings.SplitN(strings.TrimSuffix(name, ".json"), "/", 2)[0]]++
	}
	for _, area := range []string{"cost", "queue", "trends", "delivery", "tuning"} {
		if seen[area] == 0 {
			t.Errorf("no sample data for %s", area)
		}
	}
}

func readFile[T any](t *testing.T, files map[string][]byte, name string) (out T) {
	t.Helper()
	if err := json.Unmarshal(files[name], &out); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return out
}

type spent struct {
	Repo   string `json:"repo"`
	Micros int64  `json:"cost_micros"`
}

func TestHomeAndPerformanceCountTheSameMoney(t *testing.T) {
	t.Parallel()
	files := kept(t)
	home := readFile[struct {
		Summary struct {
			CostUSD  float64 `json:"cost_usd"`
			CostRuns int     `json:"cost_runs"`
		} `json:"summary"`
	}](t, files, "overview.json").Summary
	fleet := readFile[struct {
		Totals       spent   `json:"totals"`
		Repositories []spent `json:"repositories"`
	}](t, files, "cost.json")
	window := readFile[cost.Window](t, files, "cost/window.json")
	if window.EstimatedRuns != 0 || window.Coverage.Pending != 0 {
		t.Errorf("%d runs are estimated: the server of the sample reads every one, so nothing explains a difference", window.EstimatedRuns)
	}
	if window.Runs != home.CostRuns || window.TotalMicros != fleet.Totals.Micros || window.TotalMicros != int64(math.Round(home.CostUSD*1e6)) {
		t.Errorf("Cost counts %d micros in %d runs, Home %d in %d and $%v", window.TotalMicros, window.Runs, fleet.Totals.Micros, home.CostRuns, home.CostUSD)
	}
	ranked := map[string]int64{}
	for _, r := range window.Tables.Repositories {
		ranked[r.Repo] = r.Micros
	}
	for _, r := range fleet.Repositories {
		name := strings.TrimPrefix(r.Repo, owner)
		alone := readFile[cost.Window](t, files, "cost/window/"+name+"-all-all.json")
		if ranked[r.Repo] != r.Micros || alone.TotalMicros != r.Micros {
			t.Errorf("%s costs %d micros on Home, %d in the list of Cost and %d on Cost alone", name, r.Micros, ranked[r.Repo], alone.TotalMicros)
		}
	}
	if len(ranked) != len(fleet.Repositories) || len(ranked) == 0 {
		t.Errorf("%d repositories on Cost, %d on Home", len(ranked), len(fleet.Repositories))
	}
}

func TestTheOlderWeeksGiveEveryPageSomethingToTell(t *testing.T) {
	t.Parallel()
	files := kept(t)
	if changes := readFile[trend.Report](t, files, "trends/fleet.json").Changes; len(changes) == 0 {
		t.Error("no workflow became slower or faster")
	}
	pays := readFile[tuning.StorageReport](t, files, "tuning/storage/mitoshi.json").Pays
	if len(pays) == 0 || pays[0].NetS == nil || *pays[0].NetS >= 0 {
		t.Errorf("no cache costs more than it saves: %+v", pays)
	}
	if again := readFile[cost.Window](t, files, "cost/window.json").Lost.Reruns; again.Runs == 0 || again.Micros == 0 {
		t.Errorf("no run was started again: %+v", again)
	}
}

var looksAhead = map[string]bool{"until": true, "expires_at": true, "reset": true, "next_check_at": true}

func laterThanTheSample(key string, v any, see func(string, time.Time)) {
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			laterThanTheSample(k, x, see)
		}
	case []any:
		for _, x := range v {
			laterThanTheSample(key, x, see)
		}
	case string:
		if at, err := time.Parse(time.RFC3339, v); err == nil && at.After(now) && !looksAhead[key] {
			see(key, at)
		}
	}
}

func TestNothingOfTheSampleHappensAfterItsOwnMoment(t *testing.T) {
	t.Parallel()
	files, err := written()
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if path.Ext(name) == ".txt" {
			for line := range strings.SplitSeq(string(data), "\n") {
				stamp, _, _ := strings.Cut(line, " ")
				if at, err := time.Parse(time.RFC3339Nano, stamp); err == nil && at.After(now) {
					t.Errorf("%s was written at %s, after the moment of the sample", name, stamp)
					break
				}
			}
			continue
		}
		var body any
		if path.Ext(name) != ".json" || json.Unmarshal(data, &body) != nil {
			continue
		}
		laterThanTheSample("", body, func(key string, at time.Time) {
			t.Errorf("%s: %s is %s, after the moment of the sample", name, key, at.Format(time.RFC3339))
		})
	}
}
