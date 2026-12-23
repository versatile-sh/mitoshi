package server

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
)

var updateDemo = flag.Bool("update-demo", false, "rewrite the sample results of several stacks in web/public/demo")

const (
	demoRepo  = "versatile-sh/vtc"
	demoOther = "acme/api-gateway"
	demoPull  = 709
)

type demoSource struct{ *fakeBase }

func (demoSource) PullOfRun(context.Context, model.Run) (model.RunPull, bool, error) {
	return model.RunPull{Number: demoPull, Base: "main"}, true, nil
}

func (demoSource) RunsBefore(_ context.Context, run model.Run, _ string) ([]model.Run, error) {
	return []model.Run{demoRun(run.Repo, demoLast-2)}, nil
}

func (demoSource) ChangedFiles(context.Context, string, int) ([]string, bool, error) {
	return []string{"internal/cache/restore.go", "web/src/report/totals.ts"}, true, nil
}

func demoRun(repo string, nth int) model.Run {
	at := time.Date(2026, 12, 5, 8, 10, 0, 0, time.UTC).Add(time.Duration(nth) * 19 * time.Hour)
	run := model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: repo, ID: 50322518471 + int64(nth)*2000, Attempt: 1}, Number: 1081 + 2*nth, Workflow: "ci", Event: "push", Branch: "main",
		Actor: []string{"dev", "maria", "lee", "sam"}[nth%4], Status: model.StatusCompleted, Conclusion: model.ConclusionFailure,
	}
	if repo == demoOther {
		at, run.ID, run.Number, run.Workflow = at.Add(45*time.Minute), run.ID-372, 300+nth, "build"
	}
	if nth%4 == 3 {
		run.Event, run.Branch = "pull_request", "feat/vtc-shards"
	}
	if nth == demoLast {
		at = time.Date(2026, 12, 18, 13, 55, 16, 0, time.UTC)
		if repo == demoRepo {
			run.Number, run.Event, run.Branch, run.Actor = 1116, "pull_request", "feat/vtc-shards", "maria"
		}
	}
	sum := sha1.Sum(fmt.Append(nil, repo, nth))
	if nth == 5 {
		sum = sha1.Sum(fmt.Append(nil, repo, nth+1))
	}
	run.SHA, run.CreatedAt, run.UpdatedAt = hex.EncodeToString(sum[:]), at, at
	if nth == demoLast && repo == demoRepo {
		run.SHA = "1a7e5d3c9b2f4081736ce5da4b90f812c3d7a6e5"
	}
	end := at.Add(4 * time.Minute)
	run.StartedAt, run.CompletedAt = &at, &end
	return run
}

type demoFiles struct {
	t    *testing.T
	root string
}

func (d demoFiles) read(name string, v any) bool {
	raw, err := os.ReadFile(filepath.Join(d.root, filepath.FromSlash(name)))
	if err != nil {
		return false
	}
	if err := json.Unmarshal(raw, v); err != nil {
		d.t.Fatalf("%s: %v", name, err)
	}
	return true
}

func (d demoFiles) write(name string, v any) {
	d.t.Helper()
	want, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		d.t.Fatal(err)
	}
	file := filepath.Join(d.root, filepath.FromSlash(name))
	have, _ := os.ReadFile(file)
	if bytes.Equal(have, want) {
		return
	}
	if !*updateDemo {
		d.t.Errorf("%s is not what the server answers; rerun with -update-demo if intended", name)
		return
	}
	if err := os.WriteFile(file, want, 0o644); err != nil {
		d.t.Fatal(err)
	}
}

func (d demoFiles) browser(run model.Run, base bool) model.E2ERunRecord {
	var rep model.E2ERunReport
	d.read("run/e2e.json", &rep)
	out := model.E2ERunRecord{Run: rep.Runs[0]}
	out.Run.Tests = slices.Clone(out.Run.Tests)
	for i, x := range out.Run.Tests {
		var detail model.E2ETestDetail
		d.read("run/e2e/test/"+x.ID+".json", &detail)
		if base {
			detail.Attempts = nil
			if x.Failure != model.E2EFailureKnown && x.Outcome != model.E2ESkipped {
				x.Outcome = model.E2EPassed
			}
		}
		x.Failure, x.Broken, x.FlakyReasons = "", false, []string{}
		out.Run.Tests[i], out.Tests = x, append(out.Tests, model.E2ETestRecord{Test: x, Attempts: detail.Attempts})
	}
	if start := run.CreatedAt.Add(time.Minute); out.Run.StartedAt != nil {
		moved := start.Sub(*out.Run.StartedAt)
		out.Run.StartedAt = &start
		for _, x := range out.Tests {
			for i := range x.Attempts {
				if at := x.Attempts[i].StartedAt; at != nil {
					x.Attempts[i].StartedAt = new(at.Add(moved))
				}
			}
		}
	}
	return out
}

func (d demoFiles) store() model.Store {
	st, _ := withMemory(d.t)
	put := func(rec model.E2ERecord) {
		if err := st.(model.E2EStore).PutE2E(context.Background(), rec); err != nil {
			d.t.Fatal(err)
		}
	}
	for nth := range demoLast + 1 {
		run := demoRun(demoRepo, nth)
		at := run.CreatedAt.Add(time.Minute)
		rec := demoRecord(run, demoGoReport(d.t, at, nth), demoVitestReport(d.t, at.Add(20*time.Second), nth), demoPytestReport(d.t, at.Add(35*time.Second), nth))
		if nth >= demoLast-2 && nth != demoLast-1 {
			rec.Runs = append([]model.E2ERunRecord{d.browser(run, nth != demoLast)}, rec.Runs...)
		}
		put(rec)
		if nth%2 == 0 {
			other := demoRun(demoOther, nth)
			put(demoRecord(other, demoJavaReport(d.t, other.CreatedAt.Add(time.Minute), nth)))
		}
	}
	until := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	ended := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	for _, q := range []model.QuarantineEntry{
		{Suite: demoModule + "internal/net", Name: "TestRetryBackoff", Stack: model.StackGo, Reason: "Tracked in an issue; the timer is not injectable yet", Actor: "ana", At: time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC), Until: &until},
		{Suite: "tests/test_merge.py", Name: "TestMerge > test_reads_a_cut_file", Stack: model.StackPytest, Reason: "The sample file is being replaced", Actor: "lee", At: time.Date(2026, 12, 12, 9, 30, 0, 0, time.UTC), Until: &ended},
	} {
		q.Repo = demoRepo
		if _, err := st.(model.QuarantineStore).PutQuarantine(context.Background(), q); err != nil {
			d.t.Fatal(err)
		}
	}
	return st
}

func (d demoFiles) server(st model.Store, repo string) http.Handler {
	hub := newFakeHub()
	hub.view = model.RunView{Run: demoRun(repo, demoLast)}
	s := newTestServer(d.t, hub, st, Options{Mode: core.ModeLocal, Repos: []string{demoRepo, demoOther}})
	s.deps.Now = func() time.Time { return time.Date(2026, 12, 18, 16, 0, 0, 0, time.UTC) }
	s.now, s.deps.Source, s.deps.Branches = s.deps.Now, demoSource{&fakeBase{fakeBrowser: newBrowserFake(d.t)}}, &model.BranchBook{}
	s.resyncAPI()
	return s.Handler()
}

func demoSeverity(t *model.E2ETestStat) {
	signs := t.MixedCommits
	if t.Flaky != nil {
		signs += *t.Flaky
	}
	switch share := float64(signs) / float64(max(t.Runs, 1)); {
	case signs == 0:
		t.Severity = ""
	case share >= 0.2:
		t.Severity = model.E2EFlakyOften
	case share >= 0.05:
		t.Severity = model.E2EFlakySometimes
	default:
		t.Severity = model.E2EFlakyRarely
	}
}

func browserStack(framework string) bool { return model.StackOf(framework).Browser }

func keepBrowser[T any](kept, fresh []T, framework func(T) string) []T {
	out := slices.DeleteFunc(slices.Clone(kept), func(x T) bool { return !browserStack(framework(x)) })
	return append(out, slices.DeleteFunc(slices.Clone(fresh), func(x T) bool { return browserStack(framework(x)) })...)
}

func (d demoFiles) lists(h http.Handler) {
	const window = "since=2026-12-01T00:00:00Z&until=2026-12-19T00:00:00Z&limit=200"
	var fleet model.E2EFleet
	d.read("e2e.json", &fleet)
	fresh := browserJSON[model.E2EFleet](d.t, h, "/api/e2e?"+window)
	mine := map[string]bool{}
	for _, r := range fresh.Runs {
		mine[fmt.Sprint(r.Repo, r.RunID)] = true
	}
	runs := fresh.Runs
	for _, r := range fleet.Runs {
		if mine[fmt.Sprint(r.Repo, r.RunID)] {
			continue
		}
		r.OS = []string{"linux"}
		if r.Actor == "" {
			r.Actor = []string{"dev", "maria", "sam"}[r.RunNumber%3]
		}
		if r.Framework == "playwright" {
			r.Tags = []string{"@checkout", "@smoke"}
		}
		if r.RunNumber%5 == 4 {
			r.OS = []string{"linux", "windows"}
		}
		runs = append(runs, r)
	}
	cover := e2estats.Cover(3, runs, false, fresh.Coverage.RunsPerRepo, true)
	fleet = e2estats.Fleet(runs, e2estats.Daily)
	fleet.Facets, fleet.Coverage = e2estats.Facets(runs), cover
	d.write("e2e.json", fleet)

	suites := e2estats.Suites(runs)
	e2estats.SortSuites(suites, e2estats.SortFailing)
	d.write("e2e/suites.json", model.E2ESuites{Suites: suites, Total: len(suites), Coverage: cover})

	var specs model.E2ESpecs
	d.read("e2e/specs.json", &specs)
	specs.Specs = keepBrowser(specs.Specs, browserJSON[model.E2ESpecs](d.t, h, "/api/e2e/specs?"+window).Specs, func(s model.E2ESpecStat) string { return s.Framework })
	e2estats.SortSpecs(specs.Specs, e2estats.SortSlowest)
	specs.Total, specs.Coverage = len(specs.Specs), cover
	d.write("e2e/specs.json", specs)

	for _, list := range []struct{ sort, file, kept string }{
		{e2estats.SortAll, "tests", "tests"}, {e2estats.SortFailing, "tests-failing", "tests"},
		{e2estats.SortFlaky, "tests-flaky", "tests-flaky"}, {e2estats.SortSlowest, "tests-slowest", "tests"},
	} {
		var tests model.E2ETests
		sort := list.sort
		d.read("e2e/"+list.kept+".json", &tests)
		found := browserJSON[model.E2ETests](d.t, h, "/api/e2e/tests?sort="+sort+"&"+window).Tests
		tests.Tests = slices.DeleteFunc(keepBrowser(tests.Tests, found, func(x model.E2ETestStat) string { return x.Framework }), func(x model.E2ETestStat) bool { return !e2estats.Ranks(x, sort) })
		for i := range tests.Tests {
			demoSeverity(&tests.Tests[i])
		}
		e2estats.SortTests(tests.Tests, sort)
		tests.Total, tests.Coverage, tests.Sort = len(tests.Tests), cover, sort
		switch sort {
		case e2estats.SortFlaky:
			tests.Severity = e2estats.Severity(tests.Tests)
		case e2estats.SortFailing:
			tests.Failing = e2estats.Failing(tests.Tests)
		}
		d.write("e2e/"+list.file+".json", tests)
	}
	d.errors(h, window, cover)
}

func (d demoFiles) errors(h http.Handler, window string, cover model.E2ECoverage) {
	var kept model.E2EErrors
	d.read("e2e/errors.json", &kept)
	first := func(e model.E2EErrorStat) string { return e.Frameworks[0] }
	fresh := browserJSON[model.E2EErrors](d.t, h, "/api/e2e/errors?"+window)
	for _, e := range fresh.Errors {
		if !browserStack(first(e)) {
			d.write("e2e/errors/"+e.ID+".json", browserJSON[model.E2EErrorTests](d.t, h, "/api/e2e/errors/tests?repo="+e.Repo+"&error="+e.ID+"&"+window))
		}
	}
	kept.Errors = keepBrowser(kept.Errors, fresh.Errors, first)
	e2estats.SortErrors(kept.Errors)
	kept.Total, kept.Failures, kept.Coverage = len(kept.Errors), 0, cover
	for _, e := range kept.Errors {
		kept.Failures += e.Count
	}
	d.write("e2e/errors.json", kept)
}

func (d demoFiles) run(h http.Handler, repo, sample string) model.E2EComparison {
	q := fmt.Sprintf("?repo=%s&id=%d&attempt=1", repo, demoRun(repo, demoLast).ID)
	rep := browserJSON[model.E2ERunReport](d.t, h, "/api/run/e2e"+q)
	compared := browserJSON[model.E2EComparison](d.t, h, "/api/run/e2e/compare"+q)
	d.write("run/e2e-"+sample+".json", rep)
	d.write("run/e2e/compare-"+sample+".json", compared)
	d.write("run/e2e/timeline-"+sample+".json", browserJSON[model.E2ETimeline](d.t, h, "/api/run/e2e/timeline"+q))
	d.write("run/e2e/causes-"+sample+".json", browserJSON[model.E2ECauses](d.t, h, "/api/run/e2e/causes"+q))
	for _, r := range rep.Runs {
		for _, x := range r.Tests {
			if !browserStack(r.Framework) {
				d.write("run/e2e/test/"+x.ID+".json", browserJSON[model.E2ETestDetail](d.t, h, "/api/run/e2e/test"+q+"&test="+x.ID))
				d.write("e2e/history/"+x.ID+".json", browserJSON[model.E2EHistory](d.t, h, "/api/e2e/history?repo="+repo+"&test="+x.ID))
			}
		}
	}
	return compared
}

func (d demoFiles) causes() {
	files, _ := filepath.Glob(filepath.Join(d.root, "run", "e2e*.json"))
	for _, f := range files {
		sample := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "e2e"), ".json")
		if sample == "-stacks" || sample == "-java" {
			continue
		}
		var rep model.E2ERunReport
		d.read("run/e2e"+sample+".json", &rep)
		var details []model.E2ETestDetail
		for _, r := range rep.Runs {
			for _, x := range r.Tests {
				var one model.E2ETestDetail
				if d.read("run/e2e/test/"+x.ID+".json", &one) {
					details = append(details, one)
				}
			}
		}
		d.write("run/e2e/causes"+sample+".json", e2estats.Causes(rep, details))
	}
}

func TestTheDemoShowsWhatTheServerSaysOfEveryStack(t *testing.T) {
	t.Parallel()
	d := demoFiles{t: t, root: filepath.Join("..", "..", "web", "public", "demo")}
	st := d.store()
	h := d.server(st, demoRepo)
	d.lists(h)
	compared := d.run(h, demoRepo, "stacks")
	d.run(d.server(st, demoOther), demoOther, "java")
	d.causes()
	var pull model.E2EPullReport
	name := fmt.Sprintf("pr/e2e-%d.json", demoPull)
	d.read(name, &pull)
	tools := map[string]model.E2EToolComparison{}
	for _, c := range compared.Runs {
		tools[c.Framework] = c
	}
	delete(tools, "playwright")
	pull.Runs[0].RunNumber, pull.Runs[0].Runs = demoRun(demoRepo, demoLast).Number, pull.Runs[0].Runs[:1]
	for _, tool := range slices.Sorted(maps.Keys(tools)) {
		pull.Runs[0].Runs = append(pull.Runs[0].Runs, tools[tool])
	}
	d.write(name, pull)
}
