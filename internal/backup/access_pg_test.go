package backup_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/versatile-sh/mitoshi/internal/backup"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type access struct {
	st     model.Store
	tokens model.TokenStore
	state  *state.Stores
}

func openAccess(t *testing.T, c cluster, db string) access {
	t.Helper()
	st, err := store.Open(c.dsn(t, ownerRole, db) + "&mitoshi_role=mitoshi_app")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	pool, ok := store.PostgresPool(st)
	tokens, more := st.(model.TokenStore)
	if !ok || !more {
		t.Fatal("not a postgres store")
	}
	seal, err := state.NewSealer(bytes.Repeat([]byte("k"), 32))
	if err != nil {
		t.Fatal(err)
	}
	return access{st: st, tokens: tokens, state: state.NewPostgres(pool, seal, nil)}
}

func (a access) session(t *testing.T, id, login string) {
	t.Helper()
	now := time.Now()
	if err := a.state.Sessions.Put(t.Context(), state.Session{ID: id, Login: login, Token: "of-" + login, Exp: now.Add(time.Hour), Seen: now}); err != nil {
		t.Fatal(err)
	}
}

func (a access) token(t *testing.T, name, owner string) {
	t.Helper()
	now := time.Now()
	if err := a.tokens.PutToken(t.Context(), model.APIToken{
		ID: name, Name: name, OwnerKind: model.OwnerUser, Owner: owner, Scopes: []string{"read"}, Hash: state.HashID("secret-" + name),
		CreatedBy: owner, CreatedAt: now, ExpiresAt: now.Add(24 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	a.session(t, "secret-"+name, owner)
}

func (a access) open(t *testing.T, ids ...string) []string {
	t.Helper()
	var out []string
	for _, id := range ids {
		if s, ok, err := a.state.Sessions.Get(t.Context(), id, time.Now()); err != nil {
			t.Fatal(err)
		} else if ok && s.Token != "" {
			out = append(out, id)
		}
	}
	return out
}

func (a access) active(t *testing.T) []string {
	t.Helper()
	all, err := a.tokens.ListTokens(t.Context(), model.TokenOwner{})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, tok := range all {
		if tok.Active(time.Now()) {
			out = append(out, tok.Name)
		}
	}
	slices.Sort(out)
	return out
}

func (c cluster) dumped(t *testing.T, db string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "mitoshi-20260304T050607Z")
	if _, err := backup.Backup(t.Context(), backup.BackupOptions{DSN: c.dsn(t, backupRole, db), Out: out, Version: "v1.2.3", Stderr: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestARestoreDoesNotBringBackWhatWasTakenAway(t *testing.T) {
	c := newCluster(t)
	src := c.database(t, "mb_acc")
	seed(t, c, src)
	before := openAccess(t, c, src)
	before.session(t, "browser-of-alice", "alice")
	before.session(t, "browser-of-mallory", "mallory")
	before.token(t, "deploy", "alice")
	before.token(t, "laptop", "mallory")
	from := c.dumped(t, src)

	for name, tc := range map[string]struct {
		keep, revoke     bool
		sessions, tokens []string
		detail           string
	}{
		"as it comes": {
			sessions: []string{"secret-deploy", "secret-laptop"}, tokens: []string{"deploy", "laptop"},
			detail: "sessions_ended=2 tokens_revoked=0 tokens_kept=2",
		},
		"with --revoke-tokens": {revoke: true, detail: "sessions_ended=2 tokens_revoked=2 tokens_kept=0"},
		"a planned move": {
			keep: true, sessions: []string{"browser-of-alice", "browser-of-mallory", "secret-deploy", "secret-laptop"}, tokens: []string{"deploy", "laptop"},
			detail: "sessions_ended=0 tokens_revoked=0 tokens_kept=2",
		},
		"a planned move with --revoke-tokens": {
			keep: true, revoke: true, sessions: []string{"browser-of-alice", "browser-of-mallory"},
			detail: "sessions_ended=0 tokens_revoked=2 tokens_kept=0",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dst := c.database(t, "mb_accdst")
			opt := restoreOpts(t, c, from, dst, "")
			opt.KeepSessions, opt.RevokeTokens, opt.Actor = tc.keep, tc.revoke, "operator"
			sum, err := backup.Restore(t.Context(), opt)
			if err != nil {
				t.Fatal(err)
			}
			after := openAccess(t, c, dst)
			if got := after.open(t, "browser-of-alice", "browser-of-mallory", "secret-deploy", "secret-laptop"); !slices.Equal(got, tc.sessions) {
				t.Errorf("open after the restore: %v, want %v", got, tc.sessions)
			}
			if got := after.active(t); !slices.Equal(got, tc.tokens) {
				t.Errorf("tokens after the restore: %v, want %v", got, tc.tokens)
			}
			if got := namesOf(sum.Settled.Tokens); !slices.Equal(got, tc.tokens) {
				t.Errorf("the summary names %v, want %v", got, tc.tokens)
			}
			for _, tenant := range []string{"_system", "acme", "globex"} {
				rows, err := after.st.(store.AuditScanner).ScanAudit(store.WithTenant(t.Context(), tenant), tenant, 0, true, 1)
				if err != nil || len(rows) != 1 {
					t.Fatalf("%s: %v %v", tenant, rows, err)
				}
				want := `backup="mitoshi-20260304T050607Z" until=2026-03-04T05:08:07Z ` + tc.detail
				if tenant == "_system" && len(tc.tokens) > 0 {
					want += ` tokens="deploy of alice, laptop of mallory"`
				}
				if e := rows[0]; e.Action != store.ActionRestore || e.Actor != "operator" || e.Detail != want+" via=command" {
					t.Errorf("the last row of %s: %+v", tenant, e.AuditEntry)
				}
			}
		})
	}
}

func namesOf(tokens []model.APIToken) []string {
	var out []string
	for _, tok := range tokens {
		out = append(out, tok.Name)
	}
	slices.Sort(out)
	return out
}

func TestRowsAfterARestoreHaveNumbersOfTheirOwn(t *testing.T) {
	c := newCluster(t)
	src := c.database(t, "mb_num")
	seed(t, c, src)
	from := c.dumped(t, src)
	lost := openAccess(t, c, src)
	for range 5 {
		if err := lost.st.Audit(store.WithTenant(t.Context(), "acme"), model.AuditEntry{T: time.Now(), Actor: "alice", Action: "run.view", Target: "acme/app"}); err != nil {
			t.Fatal(err)
		}
	}
	last := number(t, c, src, "SELECT max(id) FROM audit")
	kept := number(t, c, src, "SELECT max(id) FROM audit WHERE action <> 'run.view' OR t < '2026-03-05'")

	for range 2 {
		dst := c.database(t, "mb_numdst")
		if _, err := backup.Restore(t.Context(), restoreOpts(t, c, from, dst, "")); err != nil {
			t.Fatal(err)
		}
		first := number(t, c, dst, "SELECT min(id) FROM audit WHERE action = '"+store.ActionRestore+"'")
		if kept >= last || first <= last {
			t.Fatalf("the backup ends at row %d, the lost rows at %d, the first new row has the number %d", kept, last, first)
		}
		last = number(t, c, dst, "SELECT max(id) FROM audit")
	}
}

func number(t *testing.T, c cluster, db, query string) int64 {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), c.dsn(t, "", db))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	var n int64
	if err := conn.QueryRow(t.Context(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestADatabaseThatItsProviderBroughtBackIsMadeReady(t *testing.T) {
	c := newCluster(t)
	src := c.database(t, "mb_pit")
	seed(t, c, src)
	before := openAccess(t, c, src)
	before.session(t, "browser-of-alice", "alice")
	_ = before.st.Close()
	back := fmt.Sprintf("mb_pitdst_%d", time.Now().UnixNano())
	c.exec(t, "postgres", fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s OWNER %s", back, src, ownerRole))
	t.Cleanup(func() { c.exec(t, "postgres", "DROP DATABASE IF EXISTS "+back+" WITH (FORCE)") })

	opt := restoreOpts(t, c, "", back, "")
	opt.InPlace, opt.AdminDSN = true, ""
	sum, err := backup.Restore(t.Context(), opt)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Settled.Sessions != 1 || sum.Rows["runs"] != 2 || sum.Rows["audit"] != 9 || len(sum.Chains) != 3 {
		t.Errorf("summary %+v", sum)
	}
	if got := openAccess(t, c, back).open(t, "browser-of-alice"); len(got) != 0 {
		t.Error("alice is still signed in")
	}

	c.exec(t, back, "INSERT INTO schema_migrations (version) VALUES ('9999_from_the_future')")
	if _, err := backup.Restore(t.Context(), opt); !errors.Is(err, backup.ErrNewerSchema) {
		t.Errorf("a database of a newer version: %v", err)
	}
	empty := restoreOpts(t, c, "", c.database(t, "mb_pitnone"), "")
	empty.InPlace = true
	if _, err := backup.Restore(t.Context(), empty); err == nil || !strings.Contains(err.Error(), "does not look like the database of a Mitoshi server") {
		t.Errorf("an empty database: %v", err)
	}
}

func TestOneDumpWithoutAManifestIsRestored(t *testing.T) {
	c := newCluster(t)
	src := c.database(t, "mb_one")
	seed(t, c, src)
	folder := c.dumped(t, src)
	dst := c.database(t, "mb_onedst")
	sum, err := backup.Restore(t.Context(), restoreOpts(t, c, filepath.Join(folder, "db.dump"), dst, ""))
	if err != nil {
		t.Fatal(err)
	}
	if !sum.Bare || len(sum.Manifest.Schema) == 0 || sum.Rows["runs"] != 2 {
		t.Errorf("summary %+v", sum)
	}
}

func TestAFailureAfterTheDataCameBackSaysThatNoServerMayStart(t *testing.T) {
	c := newCluster(t)
	src := c.database(t, "mb_nor")
	seed(t, c, src)
	opt := restoreOpts(t, c, c.dumped(t, src), c.database(t, "mb_nordst"), "")
	opt.OwnerDSN = c.dsn(t, backupRole, strings.TrimPrefix(opt.OwnerDSN[strings.LastIndex(opt.OwnerDSN, "/"):strings.Index(opt.OwnerDSN, "?")], "/"))
	if _, err := backup.Restore(t.Context(), opt); !errors.Is(err, backup.ErrNotReady) {
		t.Errorf("a role that may not finish the restore: %v", err)
	}
}

func TestARestoreSaysWhatItWillDoBeforeItDoesAnything(t *testing.T) {
	c := newCluster(t)
	src := c.database(t, "mb_say")
	seed(t, c, src)
	from := c.dumped(t, src)
	dst := c.database(t, "mb_saydst")
	if _, err := backup.Restore(t.Context(), restoreOpts(t, c, from, dst, "")); err != nil {
		t.Fatal(err)
	}
	c.exec(t, dst, "DELETE FROM runs WHERE repo = 'acme/app'")
	broken := errors.New("the terminal is gone")
	for name, tc := range map[string]struct {
		opt  func(*backup.RestoreOptions)
		dump string
		bare bool
	}{
		"a backup over what is there": {opt: func(o *backup.RestoreOptions) { o.From, o.Clean = from, true }, dump: "db.dump"},
		"one dump over what is there": {opt: func(o *backup.RestoreOptions) { o.From, o.Clean = filepath.Join(from, "db.dump"), true }, dump: "db.dump", bare: true},
		"in place":                    {opt: func(o *backup.RestoreOptions) { o.InPlace = true }},
	} {
		t.Run(name, func(t *testing.T) {
			opt := restoreOpts(t, c, "", dst, "")
			tc.opt(&opt)
			var heard []backup.Source
			opt.Announce = func(src backup.Source) error {
				heard = append(heard, src)
				return broken
			}
			if _, err := backup.Restore(t.Context(), opt); !errors.Is(err, broken) || !strings.Contains(err.Error(), "nothing was changed") {
				t.Errorf("without somebody who hears it: %v", err)
			}
			opt.Announce = nil
			if _, err := backup.Restore(t.Context(), opt); err == nil {
				t.Error("it began in silence")
			}
			if len(heard) != 1 || heard[0].Manifest.Dump != tc.dump || heard[0].Bare != tc.bare || !strings.HasPrefix(heard[0].Database, dst+" on ") || strings.Contains(heard[0].Database, rolePass) {
				t.Errorf("heard %+v", heard)
			}
			if runs, notes := number(t, c, dst, "SELECT count(*) FROM runs"), number(t, c, dst, "SELECT count(*) FROM audit WHERE action = '"+store.ActionRestore+"'"); runs != 1 || notes != 3 {
				t.Errorf("the database changed: %d runs, %d notes of a restore", runs, notes)
			}
		})
	}
}
