package store

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/blob"
	"github.com/versatile-sh/mitoshi/internal/platform/blob/file"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
)

func TestBuildLogSearchBindsEveryValueAndNeverInlinesOne(t *testing.T) {
	t.Parallel()
	q := logs.Query{
		Tenant: "acme", Repos: []string{"acme/web"}, RunIDs: []int64{1, 2},
		Since: time.Date(2090, 1, 1, 0, 0, 0, 0, time.UTC), Until: time.Date(2090, 1, 2, 0, 0, 0, 0, time.UTC),
		Text: "timeout'; DROP TABLE log_chunks; --", Repo: logs.Filter{Include: []string{"WEB"}, Exclude: []string{"old"}},
		Job: logs.Filter{Include: []string{"test"}}, Level: logs.Filter{Include: []string{"error"}}, Run: logs.Filter{Exclude: []string{"9"}},
		Limit: 25,
	}
	sql, args := buildLogSearch(q)
	for _, banned := range []string{"DROP", "timeout", "acme", "WEB"} {
		if strings.Contains(sql, banned) {
			t.Errorf("the SQL inlines %q: %s", banned, sql)
		}
	}
	for _, want := range []string{
		"tenant = $1", "repo = ANY($2::text[])", "run_id = ANY($3::bigint[])", "t >= $4", "t <= $5",
		"tsv @@ websearch_to_tsquery('simple', $6)", "level = ANY(", "run_id::text <> ALL(", "ORDER BY t DESC, seq DESC LIMIT 25",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("missing %q in %s", want, sql)
		}
	}
	if fmt.Sprint(args[0]) != "acme" || fmt.Sprint(args[5]) != q.Text {
		t.Fatalf("args = %v", args)
	}
	for _, a := range args {
		if ss, ok := a.([]string); ok && len(ss) == 1 && ss[0] == "WEB" {
			t.Error("a substring value was not lower-cased")
		}
	}
}

func TestBuildLogSearchWithoutTextOrLimitUsesTheCap(t *testing.T) {
	t.Parallel()
	sql, _ := buildLogSearch(logs.Query{Tenant: "a", Repos: []string{"a/b"}})
	if strings.Contains(sql, "tsv @@") || !strings.Contains(sql, fmt.Sprintf("LIMIT %d", logSearchCap)) {
		t.Fatalf("sql = %s", sql)
	}
}

var logStamp = time.Date(2095, 3, 1, 10, 0, 0, 0, time.UTC)

func failingRun(repo string, id int64, jobID int64) (model.Run, model.Job) {
	end := logStamp.Add(time.Minute)
	job := model.Job{
		ID: jobID, Name: "test", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, CompletedAt: &end,
		Steps: []model.Step{{Number: 1, Name: "Run tests", Conclusion: model.ConclusionFailure}},
	}
	run := mkRun(repo, id, 1, logStamp)
	run.Jobs = []model.Job{job}
	return run, job
}

func logText(needle string) string {
	return "2095-03-01T10:00:01.0000000Z ##[group]Run go test ./...\n" +
		"2095-03-01T10:00:02.0000000Z --- FAIL: " + needle + " (0.01s)\n" +
		"2095-03-01T10:00:03.0000000Z ##[error]Process completed with exit code 1.\n"
}

func searchAll(t *testing.T, p *postgres, q logs.Query) []model.LogLine {
	t.Helper()
	var out []model.LogLine
	must(t, p.SearchLogs(context.Background(), q, func(l model.LogLine) bool { out = append(out, l); return true }))
	return out
}

func TestStoredJobLogIsIdempotentSearchableAndTenantScoped(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	a, b := freshOwner(), freshOwner()
	needle := "TestNeedle" + strings.ReplaceAll(a, "-", "x")
	blobs, err := file.New(t.TempDir())
	must(t, err)
	svc := &logs.Service{Blobs: blobs, Index: p, Mode: logs.ModeFailed, Retention: 7 * 24 * time.Hour, Now: func() time.Time { return logStamp }}
	runA, jobA := failingRun(a+"/app", 5, 50)
	runB, jobB := failingRun(b+"/app", 6, 60)
	for _, c := range []struct {
		run model.Run
		job model.Job
	}{{runA, jobA}, {runB, jobB}} {
		stored, err := svc.Ingest(ctx, c.run, c.job, model.JobLog{Text: logText(needle), SkippedLines: 2})
		must(t, err)
		if !stored {
			t.Fatalf("job %d not stored", c.job.ID)
		}
	}
	again, err := svc.Ingest(ctx, runA, jobA, model.JobLog{Text: logText(needle)})
	must(t, err)
	if again {
		t.Fatal("storing the same job twice was not a no-op")
	}
	if n := countRepo(t, p, a, "job_logs", runA.Repo); n != 1 {
		t.Fatalf("%d job_logs rows for the job, want 1", n)
	}
	lines := countRepo(t, p, a, "log_chunks", runA.Repo)
	if lines == 0 {
		t.Fatal("no lines indexed")
	}
	if n := countRepo(t, p, a, "log_chunks", runA.Repo); n != lines {
		t.Fatalf("re-ingest changed the line count: %d to %d", lines, n)
	}
	got, ok, err := svc.Read(ctx, runA.RunRef, jobA.ID)
	must(t, err)
	if !ok || got.Text != logText(needle) || got.SkippedLines != 2 {
		t.Fatalf("Read = %+v, %v", got, ok)
	}
	hits := searchAll(t, p, logs.Query{Tenant: a, Repos: []string{runA.Repo}, Text: needle})
	if len(hits) == 0 {
		t.Fatal("the stored failure is not searchable")
	}
	for _, h := range hits {
		if h.Repo != runA.Repo || h.RunID != 5 || h.JobID != 50 || h.Job != "test" || h.Workflow != "ci" || h.T.IsZero() {
			t.Fatalf("hit = %+v", h)
		}
	}
	if leak := searchAll(t, p, logs.Query{Tenant: a, Repos: []string{runB.Repo}, Text: needle}); len(leak) != 0 {
		t.Fatalf("tenant A searched tenant B's repository and got %d lines", len(leak))
	}
	mixed := searchAll(t, p, logs.Query{Tenant: a, Repos: []string{runA.Repo, runB.Repo}, Text: needle})
	for _, h := range mixed {
		if h.Repo != runA.Repo {
			t.Fatalf("a repository outside the caller's tenant appeared: %+v", h)
		}
	}
	other := searchAll(t, p, logs.Query{Tenant: b, Repos: []string{runB.Repo}, Text: needle})
	if len(other) == 0 {
		t.Fatal("tenant B cannot search its own log")
	}
	if err := p.SearchLogs(WithTenant(ctx, b), logs.Query{Tenant: a, Repos: []string{runA.Repo}}, func(model.LogLine) bool { return true }); err != ErrTenantMismatch {
		t.Fatalf("search across a tenant scope: %v", err)
	}
	filtered := searchAll(t, p, logs.Query{Tenant: a, Repos: []string{runA.Repo}, Level: logs.Filter{Include: []string{"error"}}, Step: logs.Filter{Include: []string{"RUN"}}})
	if len(filtered) == 0 {
		t.Fatal("level and step filters returned nothing")
	}
	for _, h := range filtered {
		if h.Level != model.LevelError {
			t.Fatalf("level filter leaked %+v", h)
		}
	}
	idxd, err := p.IndexedJobs(ctx, a, []string{runA.Repo}, []int64{5, 6})
	must(t, err)
	if !idxd[logs.JobKey{Repo: runA.Repo, RunID: 5, Attempt: 1, JobID: 50}] || len(idxd) != 1 {
		t.Fatalf("IndexedJobs = %v", idxd)
	}
}

func TestExpiredLogChunksAndBlobsAreRemovedByRetention(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	owner := freshOwner()
	blobs, err := file.New(t.TempDir())
	must(t, err)
	svc := &logs.Service{Blobs: blobs, Index: p, Mode: logs.ModeFailed, Retention: 7 * 24 * time.Hour, Now: func() time.Time { return logStamp }}
	run, job := failingRun(owner+"/app", 8, 80)
	_, err = svc.Ingest(ctx, run, job, model.JobLog{Text: logText("TestGone")})
	must(t, err)
	rec, ok, err := p.JobLog(ctx, run.RunRef, job.ID)
	must(t, err)
	if !ok {
		t.Fatal("job log not recorded")
	}
	dropped, err := p.MaintainLogs(ctx, logStamp, logStamp.Add(48*time.Hour))
	must(t, err)
	if dropped < 1 {
		t.Fatalf("retention dropped %d log rows, want the stored ones", dropped)
	}
	if n := countRepo(t, p, owner, "log_chunks", run.Repo); n != 0 {
		t.Fatalf("%d log lines survived retention", n)
	}
	_, ok, err = p.JobLog(ctx, run.RunRef, job.ID)
	must(t, err)
	if ok {
		t.Fatal("the job log record outlived the cutoff")
	}
	tbl := refTable(t, p)
	swept, err := (&blob.Sweeper{Store: blobs, Refs: tbl, Now: func() time.Time { return logStamp.Add(9 * 24 * time.Hour) }}).Sweep(ctx)
	must(t, err)
	if swept.Expired < 1 {
		t.Fatalf("swept = %+v, want the expired log object", swept)
	}
	if _, err := blobs.Head(ctx, rec.BlobKey); err == nil {
		t.Fatal("the expired log object is still stored")
	}
}

func TestZeroCutoffKeepsEveryLog(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	owner := freshOwner()
	blobs, err := file.New(t.TempDir())
	must(t, err)
	svc := &logs.Service{Blobs: blobs, Index: p, Mode: logs.ModeFailed, Now: func() time.Time { return logStamp }}
	run, job := failingRun(owner+"/app", 9, 90)
	_, err = svc.Ingest(ctx, run, job, model.JobLog{Text: logText("TestKept")})
	must(t, err)
	_, err = p.MaintainLogs(ctx, logStamp, time.Time{})
	must(t, err)
	if _, ok, _ := p.JobLog(ctx, run.RunRef, job.ID); !ok {
		t.Fatal("a zero cutoff removed a job log")
	}
	n := 0
	must(t, p.withTenant(ctx, owner, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(*) FROM log_chunks WHERE repo = $1", run.Repo).Scan(&n)
	}))
	if n == 0 {
		t.Fatal("a zero cutoff removed log lines")
	}
}
