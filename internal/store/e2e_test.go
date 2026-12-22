package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func e2eRecord(repo string, id int64, sha string, outcome model.E2EOutcome) model.E2ERecord {
	at := base.Add(time.Duration(id) * time.Hour).UTC()
	zero, ten := 0, int64(10)
	test := func(id, title string, o model.E2EOutcome) model.E2ETestRecord {
		media := model.E2EMedia{
			ID: "media-" + id, Kind: model.E2EMediaImage, Name: "shot.png", Available: true,
			Loc: model.E2EMediaLoc{ArtifactID: 9, ArtifactSize: 100, Entry: "report-1.zip", Inner: "resources/" + id + ".png"},
		}
		return model.E2ETestRecord{
			Test: model.E2ETest{ID: id, Spec: "a.spec.ts", Project: "chromium", TitlePath: []string{title}, Outcome: o, DurationMS: &ten, Retries: &zero, MediaCount: 1},
			Attempts: []model.E2EAttempt{{
				Status: model.E2EAttemptFailed, Machine: "blob-1", Errors: []model.E2EError{{Message: "private text"}},
				Steps: []model.E2EStep{}, Media: []model.E2EMedia{media},
			}},
		}
	}
	tests := []model.E2ETestRecord{test("t1", "adds", outcome), test("t2", "removes", model.E2EPassed)}
	run := model.E2ERun{
		Framework: model.E2EPlaywright, Source: model.E2ESourcePlaywrightBlob, Unavailable: []string{}, Totals: model.E2ETotals{Tests: 2, Passed: 1, Failed: 1, Flaky: &zero},
		Projects: []model.E2EProject{{Name: "chromium"}},
		Specs:    []model.E2ESpec{{Path: "a.spec.ts", Project: "chromium", Runs: []model.E2ESpecRun{{Machine: "blob-1", Shard: 1, StartedAt: at, DurationMS: 5, Failed: true}}}},
		Tests:    []model.E2ETest{tests[0].Test, tests[1].Test}, FailureGroups: []model.E2EFailureGroup{},
	}
	spec := model.E2EMedia{ID: "video", Kind: model.E2EMediaVideo, Name: "video", Available: true, Loc: model.E2EMediaLoc{ArtifactID: 9, Entry: "video.webm"}}
	return model.E2ERecord{
		Ref: model.RunRef{Provider: "github", Repo: repo, ID: id, Attempt: 1}, RunNumber: int(id), Workflow: "E2E", Branch: "main", SHA: sha, RefClass: "default", At: at,
		Runs: []model.E2ERunRecord{{
			Run: run, Tests: tests, SpecMedia: map[string][]model.E2EMedia{"chromium\x00a.spec.ts": {spec}},
		}},
		Coverage: []model.CoverageNote{{Reason: model.SkipExpired, Artifact: "old"}},
	}
}

func eachStore(t *testing.T, run func(t *testing.T, st model.Store)) {
	t.Helper()
	for name, dsn := range map[string]string{"memory": "memory", "file": "file:" + t.TempDir()} {
		t.Run(name, func(t *testing.T) { run(t, mustOpen(t, dsn)) })
	}
	t.Run("postgres", func(t *testing.T) { run(t, openAppRoleStore(t)) })
}

func TestE2EStoreRoundTrip(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, es, repo := context.Background(), st.(model.E2EStore), freshOwner()+"/App"
		one, two := e2eRecord(repo, 1, "aaa", model.E2EFailed), e2eRecord(repo, 2, "bbb", model.E2EPassed)
		must(t, es.PutE2E(ctx, one))
		must(t, es.PutE2E(ctx, two))
		must(t, es.PutE2E(ctx, one))
		report, ok, err := es.E2ERun(ctx, one.Ref)
		must(t, err)
		if want := one.Report(); !ok || !reflect.DeepEqual(report, want) {
			t.Errorf("report = %+v\nwant     %+v", report, want)
		}
		if _, ok, err := es.E2ERun(ctx, model.RunRef{Provider: "github", Repo: repo, ID: 77, Attempt: 1}); ok || err != nil {
			t.Errorf("unknown run: %v %v", ok, err)
		}
		detail, ok, err := es.E2ETest(ctx, one.Ref, "t1")
		must(t, err)
		if !ok || len(detail.Attempts) != 1 || detail.Attempts[0].Errors[0].Message != "private text" || len(detail.SpecMedia) != 1 || detail.Source != model.E2ESourcePlaywrightBlob {
			t.Errorf("detail = %+v", detail)
		}
		if _, ok, _ := es.E2ETest(ctx, one.Ref, "nope"); ok {
			t.Error("an unknown test was found")
		}
		all, err := es.E2EAttempts(ctx, one.Ref)
		must(t, err)
		if len(all) != 2 || all[0].Attempts[0].Machine != "blob-1" {
			t.Errorf("tests with attempts = %+v", all)
		}
		for id, entry := range map[string]string{"media-t1": "resources/t1.png", "video": ""} {
			m, ok, err := es.E2EMedia(ctx, one.Ref, id)
			must(t, err)
			if !ok || m.Loc.ArtifactID != 9 || m.Loc.Inner != entry {
				t.Errorf("%s = %+v, %v", id, m, ok)
			}
		}
		if _, ok, _ := es.E2EMedia(ctx, model.RunRef{Provider: "github", Repo: repo, ID: 77, Attempt: 1}, "video"); ok {
			t.Error("media of one run was served for another")
		}
	})
}

func TestAnEmptyRecordTakesTheResultsOfItsRunAway(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, es, repo := context.Background(), st.(model.E2EStore), freshOwner()+"/app"
		one, two := e2eRecord(repo, 1, "aaa", model.E2EFailed), e2eRecord(repo, 2, "bbb", model.E2EFailed)
		must(t, es.PutE2E(ctx, one))
		must(t, es.PutE2E(ctx, two))
		one.Runs, one.Coverage = []model.E2ERunRecord{}, []model.CoverageNote{}
		must(t, es.PutE2E(ctx, one))
		report, _, err := es.E2ERun(ctx, one.Ref)
		must(t, err)
		runs, _, err := es.E2ERuns(ctx, repo, model.E2EWindow{})
		must(t, err)
		facts, _, err := es.E2EFacts(ctx, repo, model.E2EWindow{})
		must(t, err)
		if len(report.Runs) != 0 || len(runs) != 1 || runs[0].RunID != 2 || slices.ContainsFunc(facts, func(f model.E2ETestFact) bool { return f.Result.RunID != 2 }) {
			t.Errorf("left: report %+v, runs %+v, facts %+v", report.Runs, runs, facts)
		}
	})
}

func TestE2EStoreOrdersTools(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, es, repo := context.Background(), st.(model.E2EStore), freshOwner()+"/app"
		rec := e2eRecord(repo, 1, "aaa", model.E2EPassed)
		other := rec.Runs[0]
		other.Run.Framework, other.Run.Source = model.E2ECypress, model.E2ESourceCypress
		other.Tests = []model.E2ETestRecord{other.Tests[0]}
		other.Tests[0].Test.ID, other.SpecMedia = "c1", nil
		other.Run.Tests = []model.E2ETest{other.Tests[0].Test}
		rec.Runs = []model.E2ERunRecord{other, rec.Runs[0]}
		must(t, es.PutE2E(ctx, rec))
		report, ok, err := es.E2ERun(ctx, rec.Ref)
		must(t, err)
		if !ok || len(report.Runs) != 2 || report.Runs[0].Framework != model.E2ECypress {
			t.Fatalf("report = %+v", report.Runs)
		}
		list, _, err := es.E2ERuns(ctx, repo, model.E2EWindow{})
		must(t, err)
		if len(list) != 2 || list[0].Framework != model.E2ECypress {
			t.Errorf("runs = %+v", list)
		}
	})
}

func TestE2EStoreWindows(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, es, repo := context.Background(), st.(model.E2EStore), freshOwner()+"/app"
		for id, sha := range []string{"", "aaa", "aaa", "bbb"} {
			if id > 0 {
				must(t, es.PutE2E(ctx, e2eRecord(repo, int64(id), sha, model.E2EFailed)))
			}
		}
		for name, c := range map[string]struct {
			w    model.E2EWindow
			ids  []int64
			more bool
		}{
			"all":         {model.E2EWindow{}, []int64{3, 2, 1}, false},
			"capped":      {model.E2EWindow{Runs: 2}, []int64{3, 2}, true},
			"sha":         {model.E2EWindow{SHA: "aaa"}, []int64{2, 1}, false},
			"since":       {model.E2EWindow{Since: base.Add(2 * time.Hour)}, []int64{3, 2}, false},
			"until":       {model.E2EWindow{Until: base.Add(2 * time.Hour)}, []int64{1}, false},
			"workflow":    {model.E2EWindow{Workflow: "e2e"}, []int64{3, 2, 1}, false},
			"no workflow": {model.E2EWindow{Workflow: "lint"}, nil, false},
			"ref":         {model.E2EWindow{RefClass: "pr"}, nil, false},
			"branch":      {model.E2EWindow{Branch: "main"}, []int64{3, 2, 1}, false},
			"no branch":   {model.E2EWindow{Branch: "release"}, nil, false},
		} {
			runs, more, err := es.E2ERuns(ctx, strings.ToUpper(repo[:1])+repo[1:], c.w)
			must(t, err)
			var ids []int64
			for _, r := range runs {
				ids = append(ids, r.RunID)
			}
			if !reflect.DeepEqual(ids, c.ids) || more != c.more {
				t.Errorf("%s: runs %v more %v", name, ids, more)
			}
			facts, _, err := es.E2EFacts(ctx, repo, c.w)
			must(t, err)
			if len(facts) != 2*len(c.ids) || (len(facts) > 0 && facts[0].Result.RunID != c.ids[0]) {
				t.Errorf("%s: %d facts", name, len(facts))
			}
		}
		facts, _, err := es.E2EFacts(ctx, repo, model.E2EWindow{Tests: []string{"t2"}})
		must(t, err)
		if len(facts) != 3 || facts[0].Test.ID != "t2" || facts[0].RefClass != "default" || facts[0].Result.SHA != "bbb" {
			t.Errorf("facts = %+v", facts)
		}
	})
}

func TestAResultCountsOnceOverTheAttemptsOfARun(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, es, repo := context.Background(), st.(model.E2EStore), freshOwner()+"/app"
		took, once := int64(7), 1
		attempt := func(n int, ran *model.E2ETotals, tests ...model.E2ETest) {
			rec := e2eRecord(repo, 5, "aaa", model.E2EPassed)
			rec.Ref.Attempt, rec.At = n, rec.At.Add(time.Duration(n)*time.Minute)
			r := &rec.Runs[0]
			r.Run.Tests, r.Tests, r.Run.Totals, r.Run.Ran = tests, nil, model.E2ETotals{Tests: len(tests), Passed: len(tests)}, ran
			for _, x := range tests {
				r.Tests = append(r.Tests, model.E2ETestRecord{Test: x})
			}
			must(t, es.PutE2E(ctx, rec))
		}
		test := func(id string, o model.E2EOutcome, from int, ran *model.E2ERan) model.E2ETest {
			return model.E2ETest{ID: id, Spec: id + ".spec.ts", Project: "chromium", TitlePath: []string{id}, Outcome: o, FromAttempt: from, Ran: ran}
		}
		attempt(1, nil, test("again", model.E2EFailed, 0, nil), test("kept", model.E2EPassed, 0, nil), test("one machine", model.E2EFailed, 0, nil))
		attempt(2, &model.E2ETotals{Tests: 2, Passed: 2}, test("again", model.E2EPassed, 0, nil), test("kept", model.E2EPassed, 1, nil),
			test("one machine", model.E2EFailed, 0, &model.E2ERan{Outcome: model.E2EPassed, DurationMS: &took, Retries: &once}))
		attempt(3, &model.E2ETotals{}, test("again", model.E2EPassed, 2, nil), test("kept", model.E2EPassed, 1, nil), test("one machine", model.E2EFailed, 2, nil))

		facts, more, err := es.E2EFacts(ctx, repo, model.E2EWindow{SHA: "aaa"})
		must(t, err)
		got, keptFailures := map[string]model.E2EResult{}, []string{}
		for _, f := range facts {
			key := strconv.Itoa(f.Result.RunAttempt) + " " + f.Test.ID
			if got[key] = f.Result; f.KeptFailure {
				keptFailures = append(keptFailures, key)
			}
		}
		want := map[string]model.E2EOutcome{
			"1 again": model.E2EFailed, "1 kept": model.E2EPassed, "1 one machine": model.E2EFailed, "2 again": model.E2EPassed, "2 one machine": model.E2EPassed,
		}
		if more || len(facts) != len(want) {
			t.Errorf("%d facts, more %v, want %d: %+v", len(facts), more, len(want), got)
		}
		for key, outcome := range want {
			if got[key].Outcome != outcome {
				t.Errorf("%s = %+v, want %s", key, got[key], outcome)
			}
		}
		if r := got["2 one machine"]; r.DurationMS == nil || *r.DurationMS != took || r.Retries == nil || *r.Retries != once {
			t.Errorf("the result of the machine that ran again = %+v", r)
		}
		if !slices.Equal(keptFailures, []string{"2 one machine"}) {
			t.Errorf("failures of machines that did not run again = %v", keptFailures)
		}

		runs, more, err := es.E2ERuns(ctx, repo, model.E2EWindow{})
		must(t, err)
		if more || len(runs) != 2 || runs[0].RunAttempt != 2 || runs[0].Totals.Tests != 2 || runs[0].Carried != 1 || runs[1].RunAttempt != 1 || runs[1].Totals.Tests != 3 || runs[1].Carried != 0 {
			t.Errorf("runs = %+v, more %v", runs, more)
		}
		if runs, more, err = es.E2ERuns(ctx, repo, model.E2EWindow{Runs: 2}); err != nil || !more || len(runs) != 1 {
			t.Errorf("two attempts = %+v, more %v, %v", runs, more, err)
		}
		whole, ok, err := es.E2ERun(ctx, model.RunRef{Provider: "github", Repo: repo, ID: 5, Attempt: 3})
		if err != nil || !ok || len(whole.Runs[0].Tests) != 3 || whole.Runs[0].Totals.Tests != 3 {
			t.Errorf("the page of the third attempt = %+v, %v, %v", whole, ok, err)
		}
	})
}

func TestE2EStoreForgets(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, es, er := context.Background(), st.(model.E2EStore), st.(Eraser)
		tenant, foreign := freshOwner(), freshOwner()
		put := func(repo string, id int64) model.RunRef {
			rec := e2eRecord(repo, id, "aaa", model.E2EFailed)
			must(t, es.PutE2E(ctx, rec))
			return rec.Ref
		}
		has := func(ref model.RunRef) bool {
			_, run, err := es.E2ERun(ctx, ref)
			must(t, err)
			_, media, err := es.E2EMedia(ctx, ref, "media-t1")
			must(t, err)
			if run != media {
				t.Errorf("run %v but media %v", run, media)
			}
			return run
		}
		old, a, b, f := put(tenant+"/a", 1), put(tenant+"/a", 40), put(tenant+"/b", 40), put(foreign+"/a", 40)
		n, err := es.PruneE2E(ctx, base.Add(20*time.Hour))
		must(t, err)
		if n == 0 || has(old) || !has(a) {
			t.Error("retention must remove old runs only")
		}
		_, err = er.EraseRepo(ctx, a.Repo, true)
		must(t, err)
		if !has(a) {
			t.Error("a dry run deleted browser results")
		}
		_, err = er.EraseRepo(ctx, a.Repo, false)
		must(t, err)
		if has(a) || !has(b) || !has(f) {
			t.Error("erasing a repository must remove its browser results only")
		}
		_, err = er.EraseTenant(ctx, tenant, false)
		must(t, err)
		if has(b) || !has(f) {
			t.Error("erasing a tenant must remove its browser results only")
		}
	})
}

func TestE2EStepSeesEveryEarlierWrite(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, steps, repo := context.Background(), st.(model.E2EStepper), freshOwner()+"/App"
		const writers = 12
		var mu sync.Mutex
		seen := map[int]int{}
		var wg sync.WaitGroup
		for id := range writers {
			wg.Go(func() {
				err := steps.E2EStep(ctx, repo, func(ctx context.Context, tx model.E2ETx) error {
					runs, _, err := tx.E2ERuns(ctx, repo, model.E2EWindow{RefClass: "default"})
					if err != nil {
						return err
					}
					facts, _, err := tx.E2EFacts(ctx, repo, model.E2EWindow{RefClass: "default", Tests: []string{"t1"}})
					if err != nil {
						return err
					}
					if len(facts) != len(runs) {
						t.Errorf("%d results of one test in %d runs", len(facts), len(runs))
					}
					mu.Lock()
					seen[len(runs)]++
					mu.Unlock()
					return tx.PutE2E(ctx, e2eRecord(repo, int64(id+1), "aaa", model.E2EFailed))
				})
				if err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		for n := range writers {
			if seen[n] != 1 {
				t.Errorf("%d steps saw %d runs before their own: two steps ran at once", seen[n], n)
			}
		}
		stop := errors.New("stop")
		if err := steps.E2EStep(ctx, repo, func(context.Context, model.E2ETx) error { return stop }); !errors.Is(err, stop) {
			t.Errorf("a failed step returned %v", err)
		}
		runs, _, err := st.(model.E2EStore).E2ERuns(ctx, repo, model.E2EWindow{})
		must(t, err)
		if len(runs) != writers {
			t.Errorf("%d runs stored", len(runs))
		}
	})
}

func largeE2E(repo string, id int64, tests int, text string) model.E2ERecord {
	rec := e2eRecord(repo, id, "aaa", model.E2EFailed)
	run := &rec.Runs[0]
	one := run.Tests[0]
	one.Attempts = []model.E2EAttempt{{Status: model.E2EAttemptFailed, Errors: []model.E2EError{{Message: text}}, Steps: []model.E2EStep{}, Media: []model.E2EMedia{}}}
	run.Tests, run.Run.Tests = nil, nil
	for i := range tests {
		one.Test.ID = "t" + strconv.Itoa(i)
		run.Tests, run.Run.Tests = append(run.Tests, one), append(run.Run.Tests, one.Test)
	}
	return rec
}

func TestStoringALargeRunTakesLittleMemoryAndSpace(t *testing.T) {
	const tests, size = 2000, 8000
	eachStore(t, func(t *testing.T, st model.Store) {
		rec := largeE2E(freshOwner()+"/App", 1, tests, strings.Repeat("<", size))
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		must(t, st.(model.E2EStore).PutE2E(t.Context(), rec))
		runtime.ReadMemStats(&after)
		if used := after.TotalAlloc - before.TotalAlloc; used > 12*tests*size {
			t.Errorf("%d MB allocated to store %d MB of text", used>>20, tests*size>>20)
		}
		if f, ok := st.(*fileStore); ok {
			path, err := f.e2ePath(rec.Ref, e2eRest)
			must(t, err)
			info, err := os.Stat(path)
			must(t, err)
			if info.Size() > 2*tests*size {
				t.Errorf("%d MB on disk for %d MB of text", info.Size()>>20, tests*size>>20)
			}
		}
	})
}

func TestAHistoryStopsAtARunBeforeItFillsTheMemory(t *testing.T) {
	const tests, runs = 100, 4
	title := strings.Repeat("n", 30_000)
	eachStore(t, func(t *testing.T, st model.Store) {
		es, owner := st.(model.E2EStore), freshOwner()
		for id := range int64(runs) {
			for repo, prefix := range map[string]string{"/new-names": strconv.FormatInt(id+1, 10) + "-", "/same-names": ""} {
				rec := largeE2E(owner+repo, id+1, tests, "")
				run := &rec.Runs[0]
				for i := range run.Tests {
					run.Tests[i].Test.ID, run.Tests[i].Test.TitlePath = prefix+strconv.Itoa(i), []string{title}
					run.Run.Tests[i] = run.Tests[i].Test
				}
				must(t, es.PutE2E(t.Context(), rec))
			}
		}
		for name, c := range map[string]struct {
			repo  string
			tests []string
			perID map[int64]int
			more  bool
		}{
			"new names in each run": {"/new-names", nil, map[int64]int{4: tests, 3: tests, 2: tests}, true},
			"the same names":        {"/same-names", nil, map[int64]int{4: tests, 3: tests, 2: tests, 1: tests}, false},
			"one test":              {"/same-names", []string{"7"}, map[int64]int{4: 1, 3: 1, 2: 1, 1: 1}, false},
			"one old test":          {"/new-names", []string{"1-7"}, map[int64]int{1: 1}, false},
		} {
			facts, more, err := es.E2EFacts(t.Context(), owner+c.repo, model.E2EWindow{Tests: c.tests})
			must(t, err)
			must(t, st.(model.E2EStepper).E2EStep(t.Context(), owner+c.repo, func(ctx context.Context, tx model.E2ETx) error {
				list, cut, err := tx.E2EFacts(ctx, owner+c.repo, model.E2EWindow{Tests: c.tests})
				if len(list) != len(facts) || cut != more {
					t.Errorf("%s: a step read %d results, more %v; outside of one %d, more %v", name, len(list), cut, len(facts), more)
				}
				return err
			}))
			perID, names := map[int64]int{}, map[string]*model.E2ETestName{}
			for i, f := range facts {
				perID[f.Result.RunID]++
				if i > 0 && facts[i-1].Result.RunID < f.Result.RunID {
					t.Errorf("%s: run %d after run %d", name, f.Result.RunID, facts[i-1].Result.RunID)
				}
				if seen := names[f.Test.ID]; seen != nil && seen != f.Test {
					t.Fatalf("%s: the names of test %s are held twice", name, f.Test.ID)
				}
				names[f.Test.ID] = f.Test
			}
			if !reflect.DeepEqual(perID, c.perID) || more != c.more {
				t.Errorf("%s: results by run = %v, more %v", name, perID, more)
			}
		}
	})
}

func TestAHistoryStopsWhenItReadTheSameNamesTooOften(t *testing.T) {
	var facts e2eFacts
	one := model.E2ETest{ID: "a", TitlePath: []string{strings.Repeat("n", 1<<20)}}
	for !facts.full() {
		facts.add(model.E2ERecord{}, model.E2EPlaywright, one)
	}
	if n := len(facts.list); n != maxE2ERead>>20 || len(facts.tests) != 1 {
		t.Errorf("stopped after %d MB of names", n)
	}
}

func TestAListOfRunsHoldsNoSpecsAndFewProjects(t *testing.T) {
	const lots, size = 1000, 2000
	rec := e2eRecord("o/r", 1, "aaa", model.E2EPassed)
	run := &rec.Runs[0].Run
	run.Specs, run.Projects = nil, nil
	for i := range lots {
		n := strconv.Itoa(i)
		run.Specs = append(run.Specs, model.E2ESpec{Path: strings.Repeat("s", size) + n})
		run.Projects = append(run.Projects, model.E2EProject{Name: n})
	}
	raw, err := json.Marshal(run)
	must(t, err)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	listed, err := listedE2E(raw)
	runtime.ReadMemStats(&after)
	must(t, err)
	if used := after.TotalAlloc - before.TotalAlloc; used > lots*size/2 {
		t.Errorf("%d KB allocated to list a run with %d KB of specs", used>>10, lots*size>>10)
	}
	if listed.Totals.Tests != 2 || listed.Framework != model.E2EPlaywright || len(listed.Projects) != lots || listed.Specs != nil || listed.Tests != nil {
		t.Errorf("listed = %+v, %d projects", listed.Totals, len(listed.Projects))
	}
	eachStore(t, func(t *testing.T, st model.Store) {
		es := st.(model.E2EStore)
		rec.Ref.Repo = freshOwner() + "/App"
		must(t, es.PutE2E(t.Context(), rec))
		list, more, err := es.E2ERuns(t.Context(), rec.Ref.Repo, model.E2EWindow{})
		must(t, err)
		if len(list) != 1 || more || len(list[0].Projects) != model.MaxListedProjects || list[0].Totals.Tests != 2 || list[0].Framework != model.E2EPlaywright {
			t.Errorf("runs = %+v, more %v", list, more)
		}
	})
}

func TestTheMemoryStoreKeepsTheNewestRunsThatFit(t *testing.T) {
	es := mustOpen(t, "memory").(model.E2EStore)
	text := strings.Repeat("e", 1<<20)
	put := func(id int64) { must(t, es.PutE2E(t.Context(), largeE2E("acme/app", id, 20, text))) }
	kept := func() (ids []int64) {
		runs, _, err := es.E2ERuns(t.Context(), "acme/app", model.E2EWindow{})
		must(t, err)
		for _, r := range runs {
			ids = append(ids, r.RunID)
		}
		return ids
	}
	for id := range int64(5) {
		put(id + 2)
	}
	if got := kept(); !reflect.DeepEqual(got, []int64{6, 5, 4}) {
		t.Errorf("kept %v of five runs of 20 MB", got)
	}
	put(1)
	if got := kept(); !reflect.DeepEqual(got, []int64{6, 5, 1}) {
		t.Errorf("kept %v after an old run was read", got)
	}
}
