package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func openSuperStore(t *testing.T) *postgres {
	t.Helper()
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	p, ok := mustOpen(t, dsn).(*postgres)
	if !ok {
		t.Fatal("not a postgres store")
	}
	return p
}

func scalar(t *testing.T, p *postgres, tenant, query string, args ...any) int {
	t.Helper()
	ctx := context.Background()
	n := 0
	must(t, p.withTenant(ctx, tenant, func(tx pgx.Tx) error { return tx.QueryRow(ctx, query, args...).Scan(&n) }))
	return n
}

func verify(t *testing.T, p *postgres, tenant string) ChainStatus {
	t.Helper()
	st, err := VerifyAudit(context.Background(), p, tenant)
	must(t, err)
	return st
}

func seedLegacyAudit(t *testing.T, su *postgres, tenant, actor string) {
	t.Helper()
	ctx := context.Background()
	e := normalizeAudit(model.AuditEntry{T: base, Actor: actor, Action: "legacy.write", Target: tenant + "/app", Detail: "kept"})
	must(t, su.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		prev := ""
		err := tx.QueryRow(ctx, "SELECT hash FROM audit WHERE tenant = $1 ORDER BY id DESC LIMIT 1", tenant).Scan(&prev)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO audit (tenant, t, actor, action, target, detail, prev_hash, hash) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			tenant, e.T, e.Actor, e.Action, e.Target, e.Detail, prev, ChainHash(prev, tenant, e))
		return err
	}))
}

func TestEraseActorsPseudonymisesAuditAndKeepsTheChainVerifiable(t *testing.T) {
	su, app := openSuperStore(t), openAppRoleStore(t)
	ctx := context.Background()
	tenant, other := freshOwner(), freshOwner()
	seedLegacyAudit(t, su, tenant, "sub-1/alice")
	for _, a := range []string{"sub-1/alice", "bob", "SUB-1/Alice", "sub-1"} {
		must(t, app.Audit(WithTenant(ctx, tenant), model.AuditEntry{T: base, Actor: a, Action: "x", Target: tenant + "/app", Detail: "d"}))
	}
	must(t, app.Audit(WithTenant(ctx, other), model.AuditEntry{T: base, Actor: "sub-1/alice", Action: "x", Target: other + "/app"}))
	if st := verify(t, app, tenant); !st.OK || st.Redacted != 0 || st.Entries != 5 {
		t.Fatalf("before erasure: %+v", st)
	}

	who := model.ActorsOf("alice", "sub-1")
	dry, err := app.EraseActors(ctx, who, true)
	must(t, err)
	if dry.Rows["audit"] < 5 {
		t.Fatalf("dry run counted %v, want at least the 5 rows of this tenant and 1 of the other", dry.Rows)
	}
	if got := scalar(t, su, tenant, "SELECT count(*) FROM audit WHERE tenant = $1 AND actor LIKE 'erased:%'", tenant); got != 0 {
		t.Fatalf("a dry run changed %d rows", got)
	}

	rep, err := app.EraseActors(ctx, who, false)
	must(t, err)
	if rep.Rows["audit"] != dry.Rows["audit"] {
		t.Fatalf("real %v != dry %v", rep.Rows, dry.Rows)
	}
	for _, tn := range []string{tenant, other} {
		st := verify(t, app, tn)
		if !st.OK {
			t.Fatalf("tenant %s chain broke after erasure: %+v", tn, st)
		}
	}
	st := verify(t, app, tenant)
	if st.Redacted != 1 || st.Entries != 5 {
		t.Fatalf("status = %+v, want the one legacy row redacted and no row lost", st)
	}
	rows, err := app.ScanAudit(WithTenant(ctx, tenant), tenant, 0, false, 100)
	must(t, err)
	labels := map[string]bool{}
	for _, r := range rows {
		low := strings.ToLower(r.Actor)
		if strings.Contains(low, "alice") || r.Actor == "sub-1" {
			t.Fatalf("row %d still names the person: %q", r.Seq, r.Actor)
		}
		if strings.HasPrefix(r.Actor, "erased:") {
			labels[r.Actor] = true
		}
	}
	if len(labels) != 3 {
		t.Fatalf("labels = %v, want one pseudonym per distinct actor string (sub/login, SUB/Login, sub)", labels)
	}
	if got := scalar(t, su, tenant, "SELECT count(*) FROM audit WHERE tenant = $1 AND actor = 'bob'", tenant); got != 1 {
		t.Fatalf("an unrelated actor was touched: %d", got)
	}
	if got := scalar(t, su, tenant, "SELECT count(*) FROM audit_actors WHERE tenant = $1 AND (lower(actor) LIKE '%alice%' OR actor = 'sub-1')", tenant); got != 0 {
		t.Fatalf("%d salts still link a pseudonym to its person", got)
	}
	again, err := app.EraseActors(ctx, who, false)
	must(t, err)
	if again.Total() != 0 {
		t.Fatalf("a second run is not a no-op: %v", again.Rows)
	}
	must(t, app.Audit(WithTenant(ctx, tenant), model.AuditEntry{T: base, Actor: "bob", Action: "after", Target: tenant + "/app"}))
	if st := verify(t, app, tenant); !st.OK {
		t.Fatalf("appending after an erasure broke the chain: %+v", st)
	}
}

func TestAuditVerifyStillCatchesEditsAfterAnErasure(t *testing.T) {
	su, app := openSuperStore(t), openAppRoleStore(t)
	ctx := context.Background()
	tenant := freshOwner()
	for _, a := range []string{"carol", "bob"} {
		must(t, app.Audit(WithTenant(ctx, tenant), model.AuditEntry{T: base, Actor: a, Action: "x", Target: tenant + "/app"}))
	}
	_, err := app.EraseActors(ctx, model.ActorsOf("carol", ""), false)
	must(t, err)
	if st := verify(t, app, tenant); !st.OK {
		t.Fatalf("%+v", st)
	}
	if _, err := app.pool.Exec(ctx, "UPDATE audit SET actor = 'mallory' WHERE tenant = $1", tenant); err == nil {
		t.Fatal("the application role could rewrite the audit table")
	}
	must(t, su.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "ALTER TABLE audit DISABLE TRIGGER audit_no_update"); err != nil {
			return err
		}
		defer func() { _, _ = tx.Exec(ctx, "ALTER TABLE audit ENABLE TRIGGER audit_no_update") }()
		_, err := tx.Exec(ctx, "UPDATE audit SET actor = 'mallory' WHERE tenant = $1 AND actor = 'bob'", tenant)
		return err
	}))
	st := verify(t, app, tenant)
	if st.OK || !strings.Contains(st.Reason, "actor") {
		t.Fatalf("an edited actor passed verification: %+v", st)
	}
}

func TestAuditRedactionCannotChangeAnythingElse(t *testing.T) {
	app := openAppRoleStore(t)
	ctx := context.Background()
	tenant := freshOwner()
	must(t, app.Audit(WithTenant(ctx, tenant), model.AuditEntry{T: base, Actor: "dave", Action: "x", Target: tenant + "/app"}))
	err := app.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "SELECT audit_redact_actor($1,$2,$3)", tenant, "dave", strings.Repeat("a", 63))
		return err
	})
	if err == nil {
		t.Fatal("a malformed pseudonym was accepted")
	}
	err = app.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE audit SET action = 'y' WHERE tenant = $1", tenant)
		return err
	})
	if err == nil {
		t.Fatal("the application role updated an audit row")
	}
}

func seedRepo(t *testing.T, p *postgres, repo string) {
	t.Helper()
	ctx := context.Background()
	r := mkRun(repo, 1, 1, base)
	must(t, p.PutRun(ctx, r))
	must(t, p.PutSamples(ctx, r.RunRef, []model.Sample{mkSample(1, 1, base), mkSample(1, 2, base.Add(time.Second))}))
	must(t, p.PutAnalysis(ctx, model.Analysis{Run: r.RunRef, At: base}))
	_, err := p.PutQuarantine(ctx, model.QuarantineEntry{Repo: repo, Suite: "s", Name: "TestX", Actor: "someone", At: base})
	must(t, err)
}

func seedLog(t *testing.T, su *postgres, tenant, repo string, job int64, key string) {
	t.Helper()
	ctx := context.Background()
	full := "t/" + tenant + "/logs/" + key
	must(t, su.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO blob_refs (tenant, key, sha256, size, kind) VALUES ($1,$2,$3,1,'logs') ON CONFLICT DO NOTHING`,
			tenant, full, strings.Repeat("a", 64)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO job_logs (tenant, provider, repo, run_id, attempt, job_id, blob_key, size) VALUES ($1,'github',$2,1,1,$3,$4,1)`,
			tenant, repo, job, full)
		return err
	}))
}

func TestEraseRepoRemovesOnlyThatRepositoryAndSharedBlobsStay(t *testing.T) {
	su, app := openSuperStore(t), openAppRoleStore(t)
	ctx := context.Background()
	tenant, foreign := freshOwner(), freshOwner()
	a, b, f := tenant+"/alpha", tenant+"/beta", foreign+"/alpha"
	for _, r := range []string{a, b, f} {
		seedRepo(t, app, r)
	}
	seedLog(t, su, tenant, a, 1, "only-alpha")
	seedLog(t, su, tenant, a, 2, "shared")
	seedLog(t, su, tenant, b, 1, "shared")

	dry, err := app.EraseRepo(ctx, a, true)
	must(t, err)
	want := map[string]int{"runs": 1, "samples": 2, "analyses": 1, "test_quarantine": 1, "job_logs": 2, "blob_refs": 1}
	for table, n := range want {
		if dry.Rows[table] != n {
			t.Errorf("dry %s = %d, want %d (all: %v)", table, dry.Rows[table], n, dry.Rows)
		}
	}
	if len(dry.BlobKeys) != 1 || !strings.HasSuffix(dry.BlobKeys[0], "only-alpha") {
		t.Fatalf("blob keys = %v, want only the object no other repository uses", dry.BlobKeys)
	}
	if countRepo(t, app, tenant, "runs", a) != 1 {
		t.Fatal("a dry run deleted rows")
	}

	rep, err := app.EraseRepo(ctx, strings.ToUpper(tenant)+"/ALPHA", false)
	must(t, err)
	if rep.Rows["runs"] != 1 || rep.Rows["samples"] != 2 {
		t.Fatalf("a differently-cased name erased %v", rep.Rows)
	}
	for _, table := range []string{"runs", "samples", "analyses", "job_logs", "test_quarantine"} {
		if n := countRepo(t, app, tenant, table, a); n != 0 {
			t.Errorf("%s still holds %d rows of the repository", table, n)
		}
		if n := countRepo(t, app, tenant, table, b); n == 0 && table != "job_logs" {
			t.Errorf("%s lost the sibling repository", table)
		}
		if n := countRepo(t, app, foreign, table, f); n == 0 && table != "job_logs" {
			t.Errorf("%s lost another tenant's repository", table)
		}
	}
	if n := scalar(t, su, tenant, "SELECT count(*) FROM blob_refs WHERE tenant = $1", tenant); n != 1 {
		t.Fatalf("blob refs left = %d, want the shared one", n)
	}
	again, err := app.EraseRepo(ctx, a, false)
	must(t, err)
	if again.Total() != 0 {
		t.Fatalf("second run erased %v", again.Rows)
	}
}

func TestEraseNeedsMaintenanceScope(t *testing.T) {
	app := openAppRoleStore(t)
	tenant := freshOwner()
	scoped := WithTenant(context.Background(), tenant)
	if _, err := app.EraseRepo(scoped, tenant+"/x", true); !errors.Is(err, ErrNeedsMaintenanceScope) {
		t.Fatalf("repo: %v", err)
	}
	if _, err := app.EraseTenant(scoped, tenant, true); !errors.Is(err, ErrNeedsMaintenanceScope) {
		t.Fatalf("tenant: %v", err)
	}
	if _, err := app.EraseActors(scoped, model.ActorsOf("x", ""), true); !errors.Is(err, ErrNeedsMaintenanceScope) {
		t.Fatalf("actors: %v", err)
	}
	if _, err := app.EraseTenant(context.Background(), systemTenant, true); !errors.Is(err, ErrInvalidRef) {
		t.Fatalf("system tenant: %v", err)
	}
}

func TestEraseTenantRemovesEverythingOfTheTenantAndNothingElse(t *testing.T) {
	su, app := openSuperStore(t), openAppRoleStore(t)
	ctx := context.Background()
	tenant, foreign := freshOwner(), freshOwner()
	seedRepo(t, app, tenant+"/one")
	seedRepo(t, app, tenant+"/two")
	seedRepo(t, app, foreign+"/one")
	seedLog(t, su, tenant, tenant+"/one", 1, "k1")
	must(t, app.Audit(WithTenant(ctx, tenant), model.AuditEntry{T: base, Actor: "erin", Action: "x", Target: tenant + "/one"}))
	cs, err := Conversations(app)
	must(t, err)
	cid := conv.NewID()
	must(t, cs.Create(ctx, conv.Conversation{ID: cid, Tenant: tenant, Owner: "erin", Title: "t", CreatedAt: base, UpdatedAt: base}))
	for _, scope := range []string{tenant, foreign} {
		must(t, su.withTenant(ctx, scope, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO settings_versions (scope, key, version, body, digest, actor) VALUES ($1,'detectors',1,'{}','d','x')`, scope)
			return err
		}))
	}
	if _, err := app.pool.Exec(ctx, "DELETE FROM settings_versions"); err == nil {
		t.Fatal("the application role can delete settings versions directly")
	}

	dry, err := app.EraseTenant(ctx, tenant, true)
	must(t, err)
	for table, n := range map[string]int{"runs": 2, "samples": 4, "analyses": 2, "test_quarantine": 2, "job_logs": 1, "blob_refs": 1, "ai_conversations": 1, "settings_versions": 1} {
		if dry.Rows[table] != n {
			t.Errorf("dry %s = %d, want %d (all: %v)", table, dry.Rows[table], n, dry.Rows)
		}
	}
	rep, err := app.EraseTenant(ctx, strings.ToUpper(tenant), false)
	must(t, err)
	if rep.Total() != dry.Total() {
		t.Fatalf("real %v != dry %v", rep.Rows, dry.Rows)
	}
	for _, table := range []string{"runs", "samples", "analyses", "test_quarantine", "job_logs", "blob_refs", "ai_conversations", "settings_versions"} {
		col := "tenant"
		if table == "settings_versions" {
			col = "scope"
		}
		if n := scalar(t, su, tenant, fmt.Sprintf("SELECT count(*) FROM %s WHERE %s = $1", table, col), tenant); n != 0 {
			t.Errorf("%s keeps %d rows of the tenant", table, n)
		}
		if n := scalar(t, su, foreign, fmt.Sprintf("SELECT count(*) FROM %s WHERE %s = $1", table, col), foreign); n == 0 && table != "job_logs" && table != "blob_refs" && table != "ai_conversations" {
			t.Errorf("%s lost the other tenant", table)
		}
	}
	if st := verify(t, app, tenant); !st.OK || st.Entries != 1 {
		t.Fatalf("the audit chain of an erased tenant must remain intact: %+v", st)
	}
	if _, err := app.pool.Exec(ctx, "SELECT erase_tenant_settings('_global')"); err == nil {
		t.Fatal("the global settings can be erased through the function")
	}
}

func TestEraseMemoryAndFileStores(t *testing.T) {
	dir := t.TempDir()
	for name, dsn := range map[string]string{"memory": "memory", "file": "file:" + dir} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			st := mustOpen(t, dsn)
			er, ok := st.(Eraser)
			if !ok {
				t.Fatalf("%T is not an Eraser", st)
			}
			tenant := freshOwner()
			for _, r := range []string{tenant + "/a", tenant + "/b"} {
				seedRepo2(t, st, r)
			}
			dry, err := er.EraseRepo(ctx, tenant+"/a", true)
			must(t, err)
			if dry.Total() == 0 {
				t.Fatal("dry run counted nothing")
			}
			if _, ok, _ := st.GetRun(ctx, model.RunRef{Provider: "github", Repo: tenant + "/a", ID: 1, Attempt: 1}); !ok {
				t.Fatal("a dry run deleted data")
			}
			_, err = er.EraseRepo(ctx, tenant+"/a", false)
			must(t, err)
			if _, ok, _ := st.GetRun(ctx, model.RunRef{Provider: "github", Repo: tenant + "/a", ID: 1, Attempt: 1}); ok {
				t.Fatal("the repository survived")
			}
			if _, ok, _ := st.GetRun(ctx, model.RunRef{Provider: "github", Repo: tenant + "/b", ID: 1, Attempt: 1}); !ok {
				t.Fatal("the sibling repository was erased")
			}
			_, err = er.EraseTenant(ctx, tenant, false)
			must(t, err)
			if _, ok, _ := st.GetRun(ctx, model.RunRef{Provider: "github", Repo: tenant + "/b", ID: 1, Attempt: 1}); ok {
				t.Fatal("the tenant survived")
			}
			if _, err := er.EraseTenant(WithTenant(ctx, tenant), tenant, true); !errors.Is(err, ErrNeedsMaintenanceScope) {
				t.Fatalf("scoped context: %v", err)
			}
			if _, ok := st.(ActorEraser); ok {
				t.Fatal("only Postgres can pseudonymise the audit chain")
			}
			pe := st.(PreferencesEraser)
			must(t, st.(Preferences).PutPreferences(ctx, "u1", []byte(`{}`)))
			if found, err := pe.ErasePreferences(ctx, "u1"); err != nil || !found {
				t.Fatalf("preferences: %v %v", found, err)
			}
			if found, _ := pe.ErasePreferences(ctx, "u1"); found {
				t.Fatal("second erase found a document")
			}
		})
	}
}

func seedRepo2(t *testing.T, st model.Store, repo string) {
	t.Helper()
	ctx := context.Background()
	r := mkRun(repo, 1, 1, base)
	must(t, st.PutRun(ctx, r))
	must(t, st.PutSamples(ctx, r.RunRef, []model.Sample{mkSample(1, 1, base)}))
	must(t, st.PutAnalysis(ctx, model.Analysis{Run: r.RunRef, At: base}))
}

func TestEraseOwnersAndPreferencesOnPostgres(t *testing.T) {
	app := openAppRoleStore(t)
	ctx := context.Background()
	a, b := freshOwner(), freshOwner()
	cs, err := Conversations(app)
	must(t, err)
	eraser := cs.(conv.OwnerEraser)
	sub := "sub-" + a
	for _, c := range []conv.Conversation{
		{ID: conv.NewID(), Tenant: a, Owner: sub + "/Frank", Title: "x", CreatedAt: base, UpdatedAt: base},
		{ID: conv.NewID(), Tenant: b, Owner: sub + "/frank", Title: "y", CreatedAt: base, UpdatedAt: base},
		{ID: conv.NewID(), Tenant: a, Owner: "other-" + a + "/grace", Title: "z", CreatedAt: base, UpdatedAt: base},
	} {
		must(t, cs.Create(ctx, c))
	}
	must(t, cs.Add(ctx, conv.Usage{Tenant: a, User: sub + "/Frank", Model: "m", Day: base, Input: 1}))
	who := model.ActorsOf("frank", sub)

	dry, err := eraser.EraseOwners(ctx, who, true)
	must(t, err)
	if dry.Conversations != 2 || dry.Usage != 1 {
		t.Fatalf("dry = %+v", dry)
	}
	real, err := eraser.EraseOwners(ctx, who, false)
	must(t, err)
	if real != dry {
		t.Fatalf("real %+v != dry %+v", real, dry)
	}
	left, err := eraser.EraseOwners(ctx, model.ActorsOf("", "other-"+a), true)
	must(t, err)
	if left.Conversations != 1 {
		t.Fatalf("an unrelated owner lost conversations: %+v", left)
	}
	if _, err := eraser.EraseOwners(WithTenant(ctx, a), who, true); !errors.Is(err, ErrNeedsMaintenanceScope) {
		t.Fatalf("scoped context: %v", err)
	}

	user := "github\x00" + a
	must(t, app.PutPreferences(ctx, user, []byte(`{}`)))
	must(t, app.PutPreferences(ctx, user+"-other", []byte(`{}`)))
	found, err := app.ErasePreferences(ctx, user)
	must(t, err)
	if !found {
		t.Fatal("preferences not found")
	}
	if _, ok, _ := app.GetPreferences(ctx, user); ok {
		t.Fatal("preferences survived")
	}
	if _, ok, _ := app.GetPreferences(ctx, user+"-other"); !ok {
		t.Fatal("another user's preferences were erased")
	}
	if found, err := app.ErasePreferences(ctx, user); err != nil || found {
		t.Fatalf("second erase: %v %v", found, err)
	}
}

func TestEraseRepoLeavesTheQueuedJobsOfItsNeighbours(t *testing.T) {
	su, app := openSuperStore(t), openAppRoleStore(t)
	ctx, tenant := context.Background(), freshOwner()
	for _, repo := range []string{"App", "app-2", "my-app"} {
		must(t, su.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO jobs (queue, tenant, kind, payload, max_attempts) VALUES ('test', $1, 'test', jsonb_build_object('ref', jsonb_build_object('repo', $2::text)), 1)`, tenant, tenant+"/"+repo)
			return err
		}))
	}
	rep, err := app.EraseRepo(ctx, tenant+"/app", false)
	must(t, err)
	if n := scalar(t, su, adminTenant, "SELECT count(*) FROM jobs WHERE tenant = $1", tenant); rep.Rows["jobs"] != 1 || n != 2 {
		t.Errorf("erased %d queued jobs and left %d, want the one of the repository gone and those of its neighbours left", rep.Rows["jobs"], n)
	}
}
