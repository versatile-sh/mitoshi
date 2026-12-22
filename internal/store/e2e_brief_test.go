package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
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

func headFile(t *testing.T, dir string, id string) string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, "*", "*", e2eDir, "github-"+id+"-1"+e2eHead))
	must(t, err)
	if len(found) != 1 {
		t.Fatalf("head files of run %s: %v", id, found)
	}
	return found[0]
}

func TestListsOfTheFileStoreDoNotReadTheTests(t *testing.T) {
	t.Parallel()
	ctx, dir, repo := context.Background(), t.TempDir(), "acme/app"
	st := mustOpen(t, "file:"+dir)
	es := st.(model.E2EStore)
	must(t, es.PutE2E(ctx, failingRecord(repo, 1, "x")))
	path := headFile(t, dir, "1")
	raw, err := os.ReadFile(path)
	must(t, err)
	brief, _, _ := bytes.Cut(raw, []byte("\n"))
	must(t, os.WriteFile(path, append(brief, "\nnot json\n"...), 0o600))
	list, _, err := es.E2EFailures(ctx, repo, model.E2EWindow{})
	must(t, err)
	if len(list) != 1 || len(list[0].Groups) != 1 {
		t.Errorf("list = %+v", list)
	}
}

func TestTheFileStoreReadsResultsWithoutAShortRecord(t *testing.T) {
	t.Parallel()
	ctx, dir, repo := context.Background(), t.TempDir(), "acme/app"
	st := mustOpen(t, "file:"+dir)
	es := st.(model.E2EStore)
	one, two, bad := failingRecord(repo, 1, "x"), failingRecord(repo, 2, "y"), failingRecord(repo, 3, "z")
	for _, rec := range []model.E2ERecord{one, two, bad} {
		must(t, es.PutE2E(ctx, rec))
	}
	for _, id := range []string{"1", "2"} {
		raw, err := os.ReadFile(headFile(t, dir, id))
		must(t, err)
		_, head, _ := bytes.Cut(raw, []byte("\n"))
		must(t, os.WriteFile(headFile(t, dir, id), head, 0o600))
	}
	must(t, os.WriteFile(headFile(t, dir, "3"), []byte("{"), 0o600))
	list, _, err := es.E2EFailures(ctx, repo, model.E2EWindow{})
	must(t, err)
	if !reflect.DeepEqual(runIDs(list), []int64{2, 1}) || !reflect.DeepEqual(list[1].Groups, one.Runs[0].Run.FailureGroups) {
		t.Errorf("list = %+v", list)
	}
	report, ok, err := es.E2ERun(ctx, one.Ref)
	must(t, err)
	if !ok || len(report.Runs[0].Tests) != 2 {
		t.Errorf("report = %+v", report)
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
	must(t, p.PutE2E(ctx, one))
	must(t, p.PutE2E(ctx, two))
	must(t, p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE e2e_runs SET brief = NULL WHERE repo = $1 AND run_id = 1", repo)
		return err
	}))
	list, _, err := p.E2EFailures(ctx, repo, model.E2EWindow{})
	must(t, err)
	if !reflect.DeepEqual(runIDs(list), []int64{2, 1}) || !reflect.DeepEqual(list[1].Groups, one.Runs[0].Run.FailureGroups) {
		t.Errorf("list = %+v", list)
	}
}
