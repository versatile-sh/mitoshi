package store

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var ownerSeq atomic.Int64

func freshOwner() string {
	return fmt.Sprintf("o%d-%d", time.Now().UnixNano(), ownerSeq.Add(1))
}

var base = time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)

func mkRun(repo string, id int64, attempt int, created time.Time) model.Run {
	return model.Run{
		RunRef:       model.RunRef{Provider: "github", Repo: repo, ID: id, Attempt: attempt},
		Workflow:     "ci",
		WorkflowPath: ".github/workflows/ci.yml",
		Branch:       "main",
		Status:       model.StatusCompleted,
		Conclusion:   model.ConclusionSuccess,
		CreatedAt:    created,
		UpdatedAt:    created,
		ObservedAt:   created,
		Jobs:         []model.Job{{ID: id * 10, Name: "build", Steps: []model.Step{{Number: 1, Name: "go test"}}}},
	}
}

func mkSample(job, seq int64, t time.Time) model.Sample {
	return model.Sample{JobID: job, Seq: seq, T: t, Cores: 4, CPUPct: 12.5, Top: []model.Proc{{Name: "go", CPUPct: 50}}}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type backend struct {
	name string
	open func(t *testing.T) model.Store
}

func backends() []backend {
	list := []backend{
		{"memory", func(t *testing.T) model.Store { return mustOpen(t, "memory") }},
		{"file", func(t *testing.T) model.Store { return mustOpen(t, "file:"+t.TempDir()) }},
	}
	if dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN"); dsn != "" {
		list = append(list, backend{"postgres", func(t *testing.T) model.Store { return mustOpen(t, appRoleDSN(t, dsn)) }})
	}
	return list
}

func appRoleDSN(t *testing.T, dsn string) string {
	t.Helper()
	must(t, mustOpen(t, dsn).Close())
	u, err := url.Parse(dsn)
	must(t, err)
	q := u.Query()
	q.Set("mitoshi_role", "mitoshi_app")
	u.RawQuery = q.Encode()
	return u.String()
}

func mustOpen(t *testing.T, dsn string) model.Store {
	t.Helper()
	s, err := Open(dsn)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestOpenRejectsUnknownScheme(t *testing.T) {
	t.Parallel()
	for _, dsn := range []string{"", "sqlite:/tmp/x", "mysql://x", "file:"} {
		if _, err := Open(dsn); err == nil {
			t.Errorf("Open(%q) succeeded", dsn)
		}
	}
}

func TestConformance(t *testing.T) {
	cases := []struct {
		name string
		fn   func(*testing.T, model.Store)
	}{
		{"RunRoundTrip", testRunRoundTrip},
		{"RunUpsert", testRunUpsert},
		{"ListFilters", testListFilters},
		{"Samples", testSamples},
		{"JobLogs", testJobLogs},
		{"Analyses", testAnalyses},
		{"Audit", testAudit},
		{"TenantGuard", testTenantGuard},
		{"InvalidRefs", testInvalidRefs},
		{"Prune", testPrune},
		{"Retention", testRetention},
		{"ReturnedIsCopy", testReturnedIsCopy},
		{"MissingRun", testMissingRun},
	}
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) { c.fn(t, b.open(t)) })
			}
		})
	}
}

func testRunRoundTrip(t *testing.T, s model.Store) {
	ctx := context.Background()
	repo := freshOwner() + "/app"
	r := mkRun(repo, 11, 1, base)
	must(t, s.PutRun(ctx, r))
	got, ok, err := s.GetRun(ctx, r.RunRef)
	if err != nil || !ok {
		t.Fatalf("GetRun ok=%v err=%v", ok, err)
	}
	if got.ID != 11 || got.Workflow != "ci" || len(got.Jobs) != 1 || got.Jobs[0].Steps[0].Name != "go test" || !got.CreatedAt.Equal(base) {
		t.Fatalf("round trip mismatch: %+v", got)
	}
}

func testRunUpsert(t *testing.T, s model.Store) {
	ctx := context.Background()
	repo := freshOwner() + "/app"
	r := mkRun(repo, 5, 1, base)
	r.Status, r.Conclusion = model.StatusInProgress, ""
	must(t, s.PutRun(ctx, r))
	r.Status, r.Conclusion = model.StatusCompleted, model.ConclusionFailure
	must(t, s.PutRun(ctx, r))
	got, _, _ := s.GetRun(ctx, r.RunRef)
	if got.Status != model.StatusCompleted || got.Conclusion != model.ConclusionFailure {
		t.Fatalf("latest version not kept: %+v", got)
	}
	list, err := s.ListRuns(ctx, repo, model.ListOptions{})
	if err != nil || len(list) != 1 {
		t.Fatalf("want one run, got %d err=%v", len(list), err)
	}
}

func testListFilters(t *testing.T, s model.Store) {
	ctx := context.Background()
	repo := freshOwner() + "/app"
	for i := int64(1); i <= 5; i++ {
		r := mkRun(repo, i, 1, base.Add(time.Duration(i)*time.Minute))
		if i%2 == 0 {
			r.Branch = "feature"
			r.Workflow = "deploy"
			r.WorkflowPath = ".github/workflows/deploy.yml"
		}
		if i == 5 {
			r.Status = model.StatusInProgress
		}
		must(t, s.PutRun(ctx, r))
	}
	must(t, s.PutRun(ctx, mkRun(freshOwner()+"/app", 99, 1, base)))
	ids := func(opt model.ListOptions) string {
		rs, err := s.ListRuns(ctx, repo, opt)
		must(t, err)
		out := make([]int64, len(rs))
		for i, r := range rs {
			out[i] = r.ID
		}
		return fmt.Sprint(out)
	}
	cases := []struct {
		name string
		opt  model.ListOptions
		want string
	}{
		{"all newest first", model.ListOptions{}, "[5 4 3 2 1]"},
		{"limit", model.ListOptions{Limit: 2}, "[5 4]"},
		{"branch", model.ListOptions{Branch: "feature"}, "[4 2]"},
		{"workflow name", model.ListOptions{Workflow: "deploy"}, "[4 2]"},
		{"workflow path", model.ListOptions{Workflow: ".github/workflows/ci.yml"}, "[5 3 1]"},
		{"status", model.ListOptions{Status: string(model.StatusInProgress)}, "[5]"},
	}
	for _, c := range cases {
		if got := ids(c.opt); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func testJobLogs(t *testing.T, s model.Store) {
	ls, ok := s.(model.LogStore)
	if !ok {
		t.Skip("store keeps no job logs")
	}
	ctx := context.Background()
	ref := model.RunRef{Provider: "local", Repo: freshOwner() + "/app", ID: 7, Attempt: 1}
	if _, found, err := ls.JobLog(ctx, ref, 7); err != nil || found {
		t.Fatalf("empty log: found=%v err=%v", found, err)
	}
	must(t, ls.PutJobLog(ctx, ref, 7, "first\n"))
	must(t, ls.PutJobLog(ctx, ref, 7, "first\nsecond\n"))
	got, found, err := ls.JobLog(ctx, ref, 7)
	must(t, err)
	if !found || got != "first\nsecond\n" {
		t.Fatalf("log = %q found=%v", got, found)
	}
	if _, found, err := ls.JobLog(ctx, ref, 8); err != nil || found {
		t.Fatalf("other job: found=%v err=%v", found, err)
	}
}

func testSamples(t *testing.T, s model.Store) {
	ctx := context.Background()
	ref := model.RunRef{Provider: "github", Repo: freshOwner() + "/app", ID: 7, Attempt: 1}
	if got, err := s.Samples(ctx, ref); err != nil || len(got) != 0 {
		t.Fatalf("empty samples: %v %v", got, err)
	}
	first := []model.Sample{mkSample(2, 2, base.Add(2*time.Second)), mkSample(1, 1, base.Add(time.Second)), mkSample(1, 2, base.Add(2*time.Second))}
	must(t, s.PutSamples(ctx, ref, first))
	must(t, s.PutSamples(ctx, ref, []model.Sample{first[0], mkSample(1, 3, base.Add(3*time.Second))}))
	must(t, s.PutSamples(ctx, ref, nil))
	got, err := s.Samples(ctx, ref)
	must(t, err)
	if len(got[1]) != 3 || len(got[2]) != 1 {
		t.Fatalf("dedupe or grouping wrong: job1=%d job2=%d", len(got[1]), len(got[2]))
	}
	for i := 1; i < len(got[1]); i++ {
		if got[1][i].T.Before(got[1][i-1].T) {
			t.Fatal("samples not ordered by time")
		}
	}
	if got[1][0].Top[0].Name != "go" || got[1][0].Cores != 4 {
		t.Fatalf("sample payload lost: %+v", got[1][0])
	}
}

func testAnalyses(t *testing.T, s model.Store) {
	ctx := context.Background()
	rd, ok := s.(Reader)
	if !ok {
		t.Fatal("store does not implement Reader")
	}
	ref := model.RunRef{Provider: "github", Repo: freshOwner() + "/app", ID: 3, Attempt: 1}
	for i := 0; i < 2; i++ {
		a := model.Analysis{Schema: "va/1", Run: ref, Status: model.StatusCompleted, Engine: fmt.Sprint("e", i), At: base.Add(time.Duration(i) * time.Hour), Findings: []model.Finding{{ID: "PAR001"}}}
		must(t, s.PutAnalysis(ctx, a))
	}
	got, err := rd.Analyses(ctx, ref)
	if err != nil || len(got) != 2 || got[0].Engine != "e0" || got[1].Findings[0].ID != "PAR001" {
		t.Fatalf("analyses: %+v err=%v", got, err)
	}
}

func testAudit(t *testing.T, s model.Store) {
	rd := s.(Reader)
	owner := freshOwner()
	ctx := WithTenant(context.Background(), owner)
	e := model.AuditEntry{T: base, Actor: "alice", Action: "view", Target: owner + "/app"}
	must(t, s.Audit(ctx, e))
	must(t, s.Audit(context.Background(), model.AuditEntry{T: base, Actor: "bob", Action: "view", Target: owner + "/app#run"}))
	must(t, s.Audit(WithTenant(context.Background(), freshOwner()), e))
	got, err := rd.AuditEntries(context.Background(), owner)
	if err != nil || len(got) != 2 || got[0].Actor != "alice" || got[1].Actor != "bob" {
		t.Fatalf("audit: %+v err=%v", got, err)
	}
}

func testTenantGuard(t *testing.T, s model.Store) {
	a, b := freshOwner(), freshOwner()
	ctxA := WithTenant(context.Background(), a)
	repoB := b + "/app"
	if err := s.PutRun(ctxA, mkRun(repoB, 1, 1, base)); !errors.Is(err, ErrTenantMismatch) {
		t.Fatalf("PutRun across tenants: %v", err)
	}
	must(t, s.PutRun(context.Background(), mkRun(repoB, 1, 1, base)))
	refB := model.RunRef{Provider: "github", Repo: repoB, ID: 1}
	if _, _, err := s.GetRun(ctxA, refB); !errors.Is(err, ErrTenantMismatch) {
		t.Fatalf("GetRun across tenants: %v", err)
	}
	if _, err := s.ListRuns(ctxA, repoB, model.ListOptions{}); !errors.Is(err, ErrTenantMismatch) {
		t.Fatalf("ListRuns across tenants: %v", err)
	}
	if _, err := s.Samples(ctxA, refB); !errors.Is(err, ErrTenantMismatch) {
		t.Fatalf("Samples across tenants: %v", err)
	}
	if err := s.PutRun(WithTenant(context.Background(), "*"), mkRun(a+"/app", 1, 1, base)); !errors.Is(err, ErrInvalidRef) {
		t.Fatalf("admin tenant must be refused: %v", err)
	}
	if err := s.PutRun(WithTenant(context.Background(), strings.ToUpper(a)), mkRun(a+"/app", 2, 1, base)); err != nil {
		t.Fatalf("tenant match is case-insensitive: %v", err)
	}
}

func testInvalidRefs(t *testing.T, s model.Store) {
	ctx := context.Background()
	for _, repo := range []string{"", "noslash", "a/b/c", "../x/y", "a/..", "a b/c", "/x"} {
		if err := s.PutRun(ctx, mkRun(repo, 1, 1, base)); !errors.Is(err, ErrInvalidRef) {
			t.Errorf("PutRun(%q): %v", repo, err)
		}
		if _, err := s.ListRuns(ctx, repo, model.ListOptions{}); !errors.Is(err, ErrInvalidRef) {
			t.Errorf("ListRuns(%q): %v", repo, err)
		}
	}
	if err := s.PutRun(ctx, mkRun("a/b", 0, 1, base)); !errors.Is(err, ErrInvalidRef) {
		t.Errorf("zero id: %v", err)
	}
}

func testPrune(t *testing.T, s model.Store) {
	ctx := context.Background()
	ref := model.RunRef{Provider: "github", Repo: freshOwner() + "/app", ID: 1, Attempt: 1}
	fresh := base.AddDate(0, 6, 0)
	must(t, s.PutSamples(ctx, ref, []model.Sample{mkSample(1, 1, base), mkSample(1, 2, base.Add(time.Second)), mkSample(1, 3, fresh)}))
	n, err := s.Prune(ctx, base.AddDate(0, 3, 0))
	if err != nil || n < 2 {
		t.Fatalf("Prune removed %d err=%v", n, err)
	}
	got, _ := s.Samples(ctx, ref)
	if len(got[1]) != 1 || !got[1][0].T.Equal(fresh) {
		t.Fatalf("after prune: %+v", got)
	}
}

func testRetention(t *testing.T, s model.Store) {
	ctx := context.Background()
	repo := freshOwner() + "/app"
	oldRun, newRun := mkRun(repo, 1, 1, base), mkRun(repo, 2, 1, base.AddDate(0, 6, 0))
	for _, r := range []model.Run{oldRun, newRun} {
		must(t, s.PutRun(ctx, r))
		must(t, s.PutAnalysis(ctx, model.Analysis{Schema: "va/1", Run: r.RunRef, At: r.CreatedAt}))
	}
	now := base.AddDate(0, 6, 1)
	n, err := Retention{Analyses: 30 * 24 * time.Hour}.Apply(ctx, s, now)
	if err != nil || n < 2 {
		t.Fatalf("Apply removed %d err=%v", n, err)
	}
	if _, ok, _ := s.GetRun(ctx, oldRun.RunRef); ok {
		t.Fatal("old run survived retention")
	}
	if _, ok, _ := s.GetRun(ctx, newRun.RunRef); !ok {
		t.Fatal("new run lost")
	}
	if as, _ := s.(Reader).Analyses(ctx, oldRun.RunRef); len(as) != 0 {
		t.Fatal("old analysis survived retention")
	}
	if as, _ := s.(Reader).Analyses(ctx, newRun.RunRef); len(as) != 1 {
		t.Fatal("new analysis lost")
	}
	if n, err := (Retention{}).Apply(ctx, s, now); err != nil || n != 0 {
		t.Fatalf("zero retention must keep everything: %d %v", n, err)
	}
}

func testReturnedIsCopy(t *testing.T, s model.Store) {
	ctx := context.Background()
	r := mkRun(freshOwner()+"/app", 1, 1, base)
	must(t, s.PutRun(ctx, r))
	r.Jobs[0].Name = "mutated-after-put"
	got, _, _ := s.GetRun(ctx, r.RunRef)
	if got.Jobs[0].Name != "build" {
		t.Fatal("store shares memory with the caller's value")
	}
	got.Jobs[0].Name = "mutated-after-get"
	again, _, _ := s.GetRun(ctx, r.RunRef)
	if again.Jobs[0].Name != "build" {
		t.Fatal("store shares memory with the returned value")
	}
}

func testMissingRun(t *testing.T, s model.Store) {
	_, ok, err := s.GetRun(context.Background(), model.RunRef{Provider: "github", Repo: freshOwner() + "/app", ID: 1})
	if ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}
