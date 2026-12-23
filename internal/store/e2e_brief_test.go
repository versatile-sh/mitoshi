package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func failingRecord(repo string, id int64, causes ...string) model.E2ERecord {
	rec := e2eRecord(repo, id, "aaa", model.E2EFailed)
	for i, cause := range causes {
		rec.Runs[0].Run.FailureGroups = append(rec.Runs[0].Run.FailureGroups, model.E2EFailureGroup{ID: cause, Rule: 2, Message: "text of " + cause, Count: i + 1, Tests: []string{"t1"}})
	}
	return rec
}

func runIDs(list []model.E2ERunFailures) (ids []int64) {
	for _, r := range list {
		ids = append(ids, r.Run.RunID)
	}
	return ids
}

func TestE2EStoreListsTheCausesOfEachRun(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, es, repo := context.Background(), st.(model.E2EStore), freshOwner()+"/App"
		one, two, clean := failingRecord(repo, 1, "x"), failingRecord(repo, 2, "x", "y"), failingRecord(repo, 3)
		other := two.Runs[0]
		other.Run.Framework, other.Run.FailureGroups = model.E2ECypress, []model.E2EFailureGroup{{ID: "z", Rule: 2, Count: 9, Tests: []string{"c1", "c2"}}}
		other.Tests, other.Run.Tests, other.SpecMedia = nil, nil, nil
		two.Runs = []model.E2ERunRecord{other, two.Runs[0]}
		for _, rec := range []model.E2ERecord{two, one, clean} {
			must(t, es.PutE2E(ctx, rec))
		}
		list, more, err := es.E2EFailures(ctx, repo, model.E2EWindow{})
		must(t, err)
		if want := []int64{3, 2, 2, 1}; more || !reflect.DeepEqual(runIDs(list), want) {
			t.Fatalf("runs = %v more %v, want %v", runIDs(list), more, want)
		}
		name := []model.E2ETestName{{ID: "t1", Spec: "a.spec.ts", Project: "chromium", TitlePath: []string{"adds"}}}
		for i, want := range []model.E2ERunFailures{
			{Run: clean.Summary(clean.Runs[0].Run), Groups: clean.Runs[0].Run.FailureGroups, Tests: []model.E2ETestName{}},
			{Run: two.Summary(two.Runs[0].Run), Groups: two.Runs[0].Run.FailureGroups, Tests: []model.E2ETestName{}},
			{Run: two.Summary(two.Runs[1].Run), Groups: two.Runs[1].Run.FailureGroups, Tests: name},
			{Run: one.Summary(one.Runs[0].Run), Groups: one.Runs[0].Run.FailureGroups, Tests: name},
		} {
			if !reflect.DeepEqual(list[i], want) {
				t.Errorf("%d = %+v\nwant %+v", i, list[i], want)
			}
		}
		if list, more, _ = es.E2EFailures(ctx, repo, model.E2EWindow{Runs: 2}); !more || !reflect.DeepEqual(runIDs(list), []int64{3, 2, 2}) {
			t.Errorf("two run attempts = %v more %v", runIDs(list), more)
		}
		if list, _, _ = es.E2EFailures(ctx, repo, model.E2EWindow{Until: base.Add(2 * time.Hour)}); !reflect.DeepEqual(runIDs(list), []int64{1}) {
			t.Errorf("before the second run = %v", runIDs(list))
		}
		runs, _, err := es.E2ERuns(ctx, repo, model.E2EWindow{SHA: "aaa", Workflow: "e2e", RefClass: "default"})
		must(t, err)
		if len(runs) != 4 || !reflect.DeepEqual(runs[3], one.Summary(one.Runs[0].Run)) {
			t.Errorf("summaries = %+v", runs)
		}
		if list, _, err = es.E2EFailures(ctx, freshOwner()+"/app", model.E2EWindow{}); err != nil || len(list) != 0 {
			t.Errorf("another repository = %v %v", list, err)
		}
	})
}

func TestTheCausesOfManyRunsComeInOrder(t *testing.T) {
	const runs = 150
	eachStore(t, func(t *testing.T, st model.Store) {
		es, repo := st.(model.E2EStore), freshOwner()+"/App"
		want := map[int64]int{}
		for id := int64(1); id <= runs; id++ {
			rec := failingRecord(repo, id)
			if id%3 != 0 {
				rec = failingRecord(repo, id, "x", "run "+strconv.FormatInt(id, 10))
			}
			want[id] = len(rec.Runs[0].Run.FailureGroups)
			must(t, es.PutE2E(t.Context(), rec))
		}
		list, more, err := es.E2EFailures(t.Context(), repo, model.E2EWindow{})
		must(t, err)
		if len(list) != runs || more {
			t.Fatalf("%d runs, more %v", len(list), more)
		}
		for i, r := range list {
			id := int64(runs - i)
			if r.Run.RunID != id || len(r.Groups) != want[id] {
				t.Fatalf("place %d holds run %d with %d causes, want run %d with %d", i, r.Run.RunID, len(r.Groups), id, want[id])
			}
			if len(r.Groups) == 2 && r.Groups[1].ID != "run "+strconv.FormatInt(id, 10) {
				t.Errorf("run %d has the causes %+v", id, r.Groups)
			}
		}
	})
}

func hugeFailures(repo string, id int64, tests int, prefix, title string) model.E2ERecord {
	rec := largeE2E(repo, id, tests, "")
	run := &rec.Runs[0]
	group := model.E2EFailureGroup{ID: "x", Rule: 2, Message: "text", Count: tests}
	for i := range run.Tests {
		run.Tests[i].Test.ID, run.Tests[i].Test.TitlePath = prefix+strconv.Itoa(i), []string{title}
		run.Run.Tests[i] = run.Tests[i].Test
		group.Tests = append(group.Tests, run.Tests[i].Test.ID)
	}
	run.Run.FailureGroups = []model.E2EFailureGroup{group}
	return rec
}

func TestAListOfCausesStopsAtARunBeforeItFillsTheMemory(t *testing.T) {
	const runs = 12
	title := strings.Repeat("n", 30_000)
	for name, c := range map[string]struct {
		sameNames          bool
		tests, named, read int
	}{
		"new names in each run":         {false, 34, 34, 9},
		"the same names":                {true, 34, 34, runs},
		"more names than one run keeps": {true, 50, 34, runs},
	} {
		t.Run(name, func(t *testing.T) {
			eachStore(t, func(t *testing.T, st model.Store) {
				es, repo := st.(model.E2EStore), freshOwner()+"/app"
				var want []int64
				for id := int64(1); id <= runs; id++ {
					prefix := ""
					if !c.sameNames {
						prefix = strconv.FormatInt(id, 10) + "-"
					}
					must(t, es.PutE2E(t.Context(), hugeFailures(repo, id, c.tests, prefix, title)))
					if id > int64(runs-c.read) {
						want = append([]int64{id}, want...)
					}
				}
				list, more, err := es.E2EFailures(t.Context(), repo, model.E2EWindow{})
				must(t, err)
				if !reflect.DeepEqual(runIDs(list), want) || more != (c.read < runs) {
					t.Errorf("runs %v, more %v", runIDs(list), more)
				}
				for _, r := range list {
					if len(r.Tests) != c.named || len(r.Groups) != 1 || len(r.Groups[0].Tests) != c.tests {
						t.Errorf("run %d came with %d names and %d causes", r.Run.RunID, len(r.Tests), len(r.Groups))
					}
				}
				summaries, more, err := es.E2ERuns(t.Context(), repo, model.E2EWindow{})
				must(t, err)
				if len(summaries) != runs || more {
					t.Errorf("the list of runs has %d of them, more %v", len(summaries), more)
				}
			})
		})
	}
}

func TestAListOfCausesStopsWhenItReadTheSameTextTooOften(t *testing.T) {
	var names, texts, hits e2eCauseList
	name := e2eCauses{Tests: []model.E2ETestName{{ID: "a", TitlePath: []string{strings.Repeat("n", 1<<20)}}}}
	for !names.full() {
		names.add(model.E2ERunSummary{}, name)
	}
	message := strings.Repeat("m", 1<<20)
	for !texts.full() {
		texts.add(model.E2ERunSummary{}, e2eCauses{Groups: []model.E2EFailureGroup{{Message: message}}})
	}
	for !hits.full() {
		hits.add(model.E2ERunSummary{}, e2eCauses{Groups: []model.E2EFailureGroup{{Tests: make([]string, 10_000)}}})
	}
	if len(names.out) != maxE2ERead>>20 || len(texts.out) != maxE2ERead>>20+1 || len(hits.out) != maxE2EFacts/10_000+1 {
		t.Errorf("stopped after %d MB of names, %d MB of messages and %d hits", len(names.out), len(texts.out), 10_000*len(hits.out))
	}
	if len(names.tests) != 1 || len(texts.texts) != 1 {
		t.Errorf("%d names and %d texts are held", len(names.tests), len(texts.texts))
	}
}

func TestManyCausesOfOneRunShareTheirRoom(t *testing.T) {
	const causes = 3000
	text := strings.Repeat("é", 250)
	eachStore(t, func(t *testing.T, st model.Store) {
		es, rec := st.(model.E2EStore), failingRecord(freshOwner()+"/app", 1)
		for i := range causes {
			rec.Runs[0].Run.FailureGroups = append(rec.Runs[0].Run.FailureGroups, model.E2EFailureGroup{ID: strconv.Itoa(i), Rule: 3, Message: text, Others: map[string]string{"t1": text}, Count: 1, Tests: []string{"t1"}})
		}
		must(t, es.PutE2E(t.Context(), rec))
		list, _, err := es.E2EFailures(t.Context(), rec.Ref.Repo, model.E2EWindow{})
		must(t, err)
		if len(list) != 1 || len(list[0].Groups) != causes {
			t.Fatalf("%d runs", len(list))
		}
		for _, g := range list[0].Groups {
			if len(g.Message) != 348 || !strings.HasPrefix(text, g.Message) || g.Others != nil {
				t.Fatalf("cause %s keeps %d bytes: %q", g.ID, len(g.Message), g.Message)
			}
		}
		report, _, err := es.E2ERun(t.Context(), rec.Ref)
		must(t, err)
		if got := report.Runs[0].FailureGroups[causes-1]; got.Message != text || got.Others["t1"] != text {
			t.Errorf("the report of the run keeps %d and %d bytes of the texts", len(got.Message), len(got.Others["t1"]))
		}
	})
}

func TestAStoredHeadIsNotHeldWholeWhileItIsRead(t *testing.T) {
	const size = 8 << 20
	raw := strings.NewReader(`{"Unknown":[` + strings.Repeat("1,", size/2) + `1],"SHA":"aaa"}`)
	var before, after runtime.MemStats
	var rec model.E2ERecord
	runtime.ReadMemStats(&before)
	err := readE2EHead(raw, &rec)
	runtime.ReadMemStats(&after)
	must(t, err)
	if used := after.TotalAlloc - before.TotalAlloc; rec.SHA != "aaa" || used > size/8 {
		t.Errorf("%d KB allocated to read %q past %d KB", used>>10, rec.SHA, size>>10)
	}
}

func headFile(t *testing.T, dir string, id string) string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, "*", "*", e2eDir, "github-"+id+"-1"+e2eHead))
	must(t, err)
	if len(found) != 1 {
		t.Fatalf("head files of run %s: %v", id, found)
	}
	return found[0]
}

func TestListsOfTheFileStoreReadOnlyWhatTheyShow(t *testing.T) {
	t.Parallel()
	ctx, dir, repo := context.Background(), t.TempDir(), "acme/app"
	es := mustOpen(t, "file:"+dir).(model.E2EStore)
	must(t, es.PutE2E(ctx, failingRecord(repo, 1, "x")))
	path := headFile(t, dir, "1")
	raw, err := os.ReadFile(path)
	must(t, err)
	parts := bytes.SplitAfter(raw, []byte("\n"))
	for _, c := range []struct{ kept, runs, causes int }{{4, 1, 1}, {3, 1, 1}, {2, 1, 0}, {1, 0, 0}} {
		must(t, os.WriteFile(path, append(bytes.Join(parts[:c.kept], nil), "not json\n"...), 0o600))
		runs, _, err := es.E2ERuns(ctx, repo, model.E2EWindow{})
		must(t, err)
		list, _, err := es.E2EFailures(ctx, repo, model.E2EWindow{})
		must(t, err)
		if len(runs) != c.runs || len(list) != c.causes {
			t.Errorf("%d parts kept: %d runs and %d lists of causes, want %d and %d", c.kept, len(runs), len(list), c.runs, c.causes)
		}
	}
}

func TestTheFileStoreReadsResultsWithoutAShortRecord(t *testing.T) {
	t.Parallel()
	ctx, dir, repo := context.Background(), t.TempDir(), "acme/app"
	es := mustOpen(t, "file:"+dir).(model.E2EStore)
	one, two, newer, bad := failingRecord(repo, 1, "x"), failingRecord(repo, 2, "y"), failingRecord(repo, 3, "v"), failingRecord(repo, 4, "z")
	for _, rec := range []model.E2ERecord{one, two, newer, bad} {
		must(t, es.PutE2E(ctx, rec))
	}
	head := func(id string) []byte {
		raw, err := os.ReadFile(headFile(t, dir, id))
		must(t, err)
		return bytes.SplitN(raw, []byte("\n"), 4)[3]
	}
	for id, raw := range map[string][]byte{"1": head("1"), "2": head("2"), "3": append([]byte("99\n\"other\"\n{}\n"), head("3")...), "4": []byte("{")} {
		must(t, os.WriteFile(headFile(t, dir, id), raw, 0o600))
	}
	list, _, err := es.E2EFailures(ctx, repo, model.E2EWindow{})
	must(t, err)
	if !reflect.DeepEqual(runIDs(list), []int64{3, 2, 1}) || !reflect.DeepEqual(list[2], one.Failures(one.Runs[0])) || !reflect.DeepEqual(list[0], newer.Failures(newer.Runs[0])) {
		t.Errorf("list = %+v", list)
	}
	for _, rec := range []model.E2ERecord{one, newer} {
		report, ok, err := es.E2ERun(ctx, rec.Ref)
		must(t, err)
		if !ok || len(report.Runs[0].Tests) != 2 {
			t.Errorf("report of run %d = %+v", rec.Ref.ID, report)
		}
	}
	n, err := es.PruneE2E(ctx, two.At)
	must(t, err)
	if _, kept, _ := es.E2ERun(ctx, two.Ref); n != 2 || !kept {
		t.Errorf("retention removed %d runs, the newer one kept %v", n, kept)
	}
}

func TestPostgresListsRunsStoredWithoutAShortRecord(t *testing.T) {
	p, ctx, tenant := openAppRoleStore(t), context.Background(), freshOwner()
	repo := tenant + "/app"
	one, two := failingRecord(repo, 1, "x"), failingRecord(repo, 2, "y")
	one.Coverage = []model.CoverageNote{{Reason: model.SkipOnlyFailures}}
	must(t, p.PutE2E(ctx, one))
	must(t, p.PutE2E(ctx, two))
	must(t, p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE e2e_runs SET summary = NULL, failures = NULL WHERE repo = $1 AND run_id = 1", repo)
		return err
	}))
	list, _, err := p.E2EFailures(ctx, repo, model.E2EWindow{})
	must(t, err)
	if !reflect.DeepEqual(runIDs(list), []int64{2, 1}) || !reflect.DeepEqual(list[1], one.Failures(one.Runs[0])) {
		t.Errorf("list = %+v", list)
	}
	runs, _, err := p.E2ERuns(ctx, repo, model.E2EWindow{})
	must(t, err)
	if want := one.Summary(one.Runs[0].Run); len(runs) != 2 || !runs[1].Partial || !reflect.DeepEqual(runs[1], want) {
		t.Errorf("runs = %+v\nwant %+v", runs, want)
	}
}
