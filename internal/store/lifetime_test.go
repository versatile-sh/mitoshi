package store

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	day  = 24 * time.Hour
	aged = 3000 * day
	long = 4000 * day
)

func change(t *testing.T, p *postgres, tenant, query string, args ...any) {
	t.Helper()
	ctx := context.Background()
	must(t, p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, query, args...)
		return err
	}))
}

func TestEveryTableHasALifetimeInTheSecurityModel(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../docs/SECURITY-MODEL.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(raw), "\n### Every table\n")
	section, _, _ = strings.Cut(section, "\n## ")
	if !found {
		t.Fatal("docs/SECURITY-MODEL.md has no section Every table")
	}
	var written, created []string
	for line := range strings.Lines(section) {
		if cell, _, ok := strings.Cut(strings.TrimPrefix(line, "| "), " |"); ok && strings.HasPrefix(line, "| `") {
			for _, m := range regexp.MustCompile("`([a-z0-9_]+)`").FindAllStringSubmatch(cell, -1) {
				written = append(written, m[1])
			}
		}
	}
	vector, err := os.ReadFile("migrations_vector/0019_chunk_embeddings.notx.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range createTable.FindAllStringSubmatch(migrationText(t)+"\n"+string(vector), -1) {
		if !strings.HasSuffix(m[1], "_default") {
			created = append(created, m[1])
		}
	}
	created = append(created, "schema_migrations")
	slices.Sort(written)
	slices.Sort(created)
	if created = slices.Compact(created); !slices.Equal(written, created) {
		t.Fatalf("the section Every table names\n%v\nand the migrations create\n%v", written, created)
	}
}

func TestWhatBelongsToRunsEndsWithThem(t *testing.T) {
	p := openAppRoleStore(t)
	ctx, repo, now := context.Background(), freshOwner()+"/app", time.Now()
	tenant, _, _ := strings.Cut(repo, "/")
	chats, err := Conversations(p)
	must(t, err)
	for i, at := range []time.Time{now.Add(-long), now.Add(-10 * day)} {
		ref := model.RunRef{Provider: "github", Repo: repo, ID: int64(i + 1), Attempt: 1}
		must(t, p.PutRun(ctx, mkRun(repo, ref.ID, 1, at)))
		must(t, p.PutAnalysis(ctx, model.Analysis{Schema: "va/1", Run: ref, At: at}))
		must(t, p.PutTestResults(ctx, ref, 1, []model.TestResult{tres(1, "TestA", "pass", 1, at)}))
		won, err := p.Claim(ctx, ref)
		must(t, err)
		if !won {
			t.Fatal("the first claim of a run failed")
		}
		must(t, chats.Add(ctx, conv.Usage{Tenant: tenant, User: "alice", Day: at, Model: "m", Input: 1, Output: 1, CostMicroUSD: 1}))
	}
	su := openSuperStore(t)
	count := func(table string) int {
		return scalar(t, su, tenant, "SELECT count(*) FROM "+table+" WHERE tenant = $1", tenant)
	}
	change(t, su, tenant, "UPDATE run_completions SET claimed_at = $2 WHERE tenant = $1 AND run_id = 1", tenant, now.Add(-long))
	tables := []string{"runs", "analyses", "test_results", "run_completions", "ai_usage"}
	for _, table := range tables {
		if n := count(table); n != 2 {
			t.Fatalf("%s holds %d rows before the sweep", table, n)
		}
	}
	if _, err := (Retention{Analyses: aged}).Sweep(ctx, p, now); err != nil {
		t.Fatal(err)
	}
	for _, table := range tables {
		if n := count(table); n != 1 {
			t.Errorf("%s holds %d rows after the sweep, want the recent one", table, n)
		}
	}
	if won, err := p.Claim(ctx, model.RunRef{Provider: "github", Repo: repo, ID: 2, Attempt: 1}); err != nil || won {
		t.Errorf("a recent run can be announced twice: %v %v", won, err)
	}
}

func TestANameLeavesTheAuditLogWithItsLastRow(t *testing.T) {
	p := openAppRoleStore(t)
	ctx, tenant, now := context.Background(), freshOwner(), time.Now()
	su := openSuperStore(t)
	write := func(actor string, at time.Time) {
		must(t, p.Audit(ctx, model.AuditEntry{T: at, Actor: actor, Action: "x", Target: tenant + "/app"}))
	}
	write("gone", now.Add(-long))
	write("stays", now.Add(-long))
	write("stays", now.Add(-day))
	change(t, su, tenant, "UPDATE audit_actors SET created_at = $2 WHERE tenant = $1", tenant, now.Add(-long))
	write("new", now)
	if _, err := (Retention{Audit: aged}).Sweep(ctx, p, now); err != nil {
		t.Fatal(err)
	}
	names := func(actor string) int {
		return scalar(t, su, tenant, "SELECT count(*) FROM audit_actors WHERE tenant = $1 AND actor = $2", tenant, actor)
	}
	if names("gone") != 0 || names("stays") != 1 || names("new") != 1 {
		t.Errorf("names kept: gone %d, stays %d, new %d", names("gone"), names("stays"), names("new"))
	}
	if st := verify(t, p, tenant); !st.OK || st.Entries != 2 {
		t.Errorf("the chain after the sweep: %+v", st)
	}
	write("gone", now)
	if st := verify(t, p, tenant); !st.OK || st.Entries != 3 {
		t.Errorf("a person who came back broke the chain: %+v", st)
	}
}

func TestATokenThatEndedLeavesWithTheAuditWindow(t *testing.T) {
	t.Parallel()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			s := b.open(t)
			ts, ok := s.(model.TokenStore)
			if !ok {
				t.Fatal("the store keeps no tokens")
			}
			ctx, now, owner := context.Background(), time.Now(), freshOwner()
			put := func(name string, created, expires time.Time) string {
				id := owner + "-" + name
				must(t, ts.PutToken(ctx, model.APIToken{
					ID: id, Hash: fmt.Sprintf("%x", []byte((id + strings.Repeat("-", 32))[:32])), Name: name, OwnerKind: model.OwnerUser, Owner: owner,
					Scopes: []string{model.ScopeRead}, CreatedBy: owner, CreatedAt: created, ExpiresAt: expires,
				}))
				return id
			}
			expired := put("a", now.Add(-long-day), now.Add(-long))
			revoked := put("b", now.Add(-long-day), now.Add(100*day))
			lately := put("c", now.Add(-long), now.Add(-20*day))
			active := put("d", now.Add(-long-day), now.Add(100*day))
			_, _, err := ts.RevokeToken(ctx, revoked, now.Add(-long))
			must(t, err)
			swept, err := Retention{Audit: aged}.Sweep(ctx, s, now)
			must(t, err)
			if swept.Tokens < 2 {
				t.Errorf("swept %d tokens", swept.Tokens)
			}
			for id, want := range map[string]bool{expired: false, revoked: false, lately: true, active: true} {
				if _, found, err := ts.GetToken(ctx, id); err != nil || found != want {
					t.Errorf("%s: found %v, want %v (%v)", id, found, want, err)
				}
			}
		})
	}
}
