package store

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func manyTools(repo string, id int64, tools ...string) model.E2ERecord {
	rec := e2eRecord(repo, id, fmt.Sprint("sha", id), model.E2EFailed)
	one := rec.Runs[0]
	rec.Runs = nil
	for _, tool := range tools {
		run := one
		run.Run.Framework, run.SpecMedia, run.Tests, run.Run.Tests = tool, nil, nil, nil
		for i, t := range one.Tests {
			t.Test.ID, t.Attempts = tool+t.Test.ID, nil
			if i == 0 {
				t.Test.Tags = []string{"smoke"}
			}
			run.Tests, run.Run.Tests = append(run.Tests, t), append(run.Run.Tests, t.Test)
		}
		run.Run.FailureGroups = []model.E2EFailureGroup{{ID: "g" + tool, Count: 1, Message: "m", Tests: []string{tool + "t1"}}}
		rec.Runs = append(rec.Runs, run)
	}
	return rec
}

func TestTheRunsOfAWindowCountOnceHoweverManyToolsTheyHave(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, es, repo := context.Background(), st.(model.E2EStore), freshOwner()+"/app"
		for id := range int64(4) {
			must(t, es.PutE2E(ctx, manyTools(repo, id+1, "bats", "go", "jest", "pytest", "rust")))
		}
		runs, more, err := es.E2ERuns(ctx, repo, model.E2EWindow{Runs: 3})
		must(t, err)
		facts, moreFacts, err := es.E2EFacts(ctx, repo, model.E2EWindow{Runs: 3})
		must(t, err)
		if len(runs) != 15 || !more || runs[0].RunID != 4 || runs[14].RunID != 2 || len(facts) != 30 || !moreFacts {
			t.Errorf("%d rows, more %v, %d facts, more %v", len(runs), more, len(facts), moreFacts)
		}
		if runs, more, err = es.E2ERuns(ctx, repo, model.E2EWindow{Runs: 4}); err != nil || more || len(runs) != 20 {
			t.Errorf("%d rows, more %v, %v", len(runs), more, err)
		}
	})
}

func TestE2EStoreFiltersByToolPersonSystemProjectAndTag(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, es, repo := context.Background(), st.(model.E2EStore), freshOwner()+"/app"
		one, two, three := manyTools(repo, 1, "go", "playwright"), manyTools(repo, 2, "go"), e2eRecord(repo, 3, "ccc", model.E2EFailed)
		one.Actor, one.OS = "Ada", []string{"linux", "windows"}
		two.Actor, two.OS = "bot", []string{"linux"}
		for i := range one.Runs[1].Tests {
			one.Runs[1].Tests[i].Test.Project, one.Runs[1].Run.Tests[i].Project = "firefox", "firefox"
		}
		one.Runs[1].Run.Projects = []model.E2EProject{{Name: "firefox"}}
		for _, rec := range []model.E2ERecord{one, two, three} {
			must(t, es.PutE2E(ctx, rec))
		}
		for name, c := range map[string]struct {
			w      model.E2EWindow
			rows   []string
			facts  int
			causes int
		}{
			"everything":        {model.E2EWindow{}, []string{"3 playwright", "2 go", "1 go", "1 playwright"}, 8, 3},
			"tool":              {model.E2EWindow{Framework: "go"}, []string{"2 go", "1 go"}, 4, 2},
			"person":            {model.E2EWindow{Actor: "ada"}, []string{"1 go", "1 playwright"}, 4, 2},
			"system":            {model.E2EWindow{OS: "windows"}, []string{"1 go", "1 playwright"}, 4, 2},
			"project":           {model.E2EWindow{Project: "firefox"}, []string{"1 playwright"}, 2, 1},
			"tag":               {model.E2EWindow{Tag: "smoke"}, []string{"2 go", "1 go", "1 playwright"}, 3, 3},
			"tool and person":   {model.E2EWindow{Framework: "playwright", Actor: "bot"}, nil, 0, 0},
			"newest run of one": {model.E2EWindow{Framework: "go", Runs: 1}, []string{"2 go"}, 2, 1},
		} {
			runs, _, err := es.E2ERuns(ctx, repo, c.w)
			must(t, err)
			var rows []string
			for _, r := range runs {
				rows = append(rows, fmt.Sprint(r.RunID, " ", r.Framework))
			}
			facts, _, err := es.E2EFacts(ctx, repo, c.w)
			must(t, err)
			failures, _, err := es.E2EFailures(ctx, repo, c.w)
			must(t, err)
			causes := 0
			for _, f := range failures {
				causes += len(f.Groups)
			}
			if !slices.Equal(rows, c.rows) || len(facts) != c.facts || causes != c.causes || len(failures) != len(c.rows) {
				t.Errorf("%s: %q, %d facts, %d causes of %d runs", name, rows, len(facts), causes, len(failures))
			}
		}
		runs, _, err := es.E2ERuns(ctx, repo, model.E2EWindow{Actor: "ada", Framework: "go"})
		must(t, err)
		if r := runs[0]; r.Actor != "Ada" || !slices.Equal(r.OS, []string{"linux", "windows"}) || !slices.Equal(r.Tags, []string{"smoke"}) {
			t.Errorf("row = %+v", r)
		}
		facts, _, err := es.E2EFacts(ctx, repo, model.E2EWindow{Tag: "smoke", Runs: 1})
		must(t, err)
		if len(facts) != 1 || !slices.Equal(facts[0].Test.Tags, []string{"smoke"}) {
			t.Errorf("facts = %+v", facts)
		}
	})
}
