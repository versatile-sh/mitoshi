package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/delivery"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trend"
	"github.com/versatile-sh/mitoshi/internal/tuning"
)

type sampleWhatIf struct {
	tuning.WhatIf
	Recorded []struct {
		Edits       []string        `json:"edits"`
		After       json.RawMessage `json:"after"`
		Assumptions []string        `json:"assumptions"`
	} `json:"recorded"`
}

func shapeOf(name string) any {
	switch {
	case name == "cost/window.json":
		return &cost.Window{}
	case name == "cost/month.json":
		return &cost.MonthReport{}
	case strings.HasPrefix(name, "queue/plan"):
		return &model.QueuePlan{}
	case strings.HasPrefix(name, "trends/fleet"):
		return &trend.Report{}
	case name == "tuning.json":
		return &tuning.Report{}
	case name == "tuning/runners.json":
		return &tuning.RunnerReport{}
	case strings.HasPrefix(name, "tuning/whatif/"):
		return &sampleWhatIf{}
	case strings.HasPrefix(name, "tuning/storage"):
		return &tuning.StorageReport{}
	case strings.HasPrefix(name, "delivery"):
		return &delivery.Fleet{}
	}
	return nil
}

func TestTheSampleDataHasTheShapeOfTheAnswers(t *testing.T) {
	t.Parallel()
	files := os.DirFS("../../web/public/demo")
	seen := map[string]int{}
	err := fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(name) != ".json" {
			return err
		}
		into := shapeOf(name)
		if into == nil {
			return nil
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(into); err != nil {
			t.Errorf("%s: %v; write it again with go run ./tools/demotuning", name, err)
		}
		if w, ok := into.(*sampleWhatIf); ok {
			for _, j := range w.Jobs {
				if j.Guessed {
					t.Errorf("%s: the needs of %s were guessed, although its workflow file is there to be read", name, j.ID)
				}
			}
		}
		seen[strings.SplitN(strings.TrimSuffix(name, ".json"), "/", 2)[0]]++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, area := range []string{"cost", "queue", "trends", "delivery", "tuning"} {
		if seen[area] == 0 {
			t.Errorf("no sample data for %s", area)
		}
	}
}
