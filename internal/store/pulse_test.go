package store

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type oneServer struct {
	st    *postgres
	owner *pgx.Conn
	dsn   string
	mu    sync.Mutex
	heard []Behind
}

func newOneServer(t *testing.T) *oneServer {
	t.Helper()
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	admin, err := pgx.Connect(t.Context(), dsn)
	must(t, err)
	t.Cleanup(func() { _ = admin.Close(context.Background()) })
	name := fmt.Sprintf("mitoshi_pulse_%d", time.Now().UnixNano())
	_, err = admin.Exec(t.Context(), "CREATE DATABASE "+name)
	must(t, err)
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
	})
	u, err := url.Parse(dsn)
	must(t, err)
	u.Path = "/" + name
	own := &oneServer{dsn: u.String()}
	own.st = mustOpen(t, appRoleDSN(t, own.dsn)).(*postgres)
	own.owner, err = pgx.Connect(t.Context(), own.dsn)
	must(t, err)
	t.Cleanup(func() { _ = own.owner.Close(context.Background()) })
	own.exec(t, "SELECT set_config('app.tenant', '*', false)")
	for _, repo := range []string{"acme/web", "globex/api"} {
		must(t, own.st.Audit(t.Context(), model.AuditEntry{T: time.Now(), Actor: "alice", Action: "run.view", Target: repo}))
	}
	return own
}

func (o *oneServer) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	_, err := o.owner.Exec(t.Context(), sql, args...)
	must(t, err)
}

func (o *oneServer) text(t *testing.T, sql string) string {
	t.Helper()
	rows, err := o.owner.Query(t.Context(), sql)
	must(t, err)
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	must(t, err)
	return strings.Join(all, " ")
}

func (o *oneServer) signIn(t *testing.T) {
	t.Helper()
	for _, id := range []string{"browser", "of-the-token"} {
		o.exec(t, "INSERT INTO sessions (id, login, exp, seen) VALUES (rpad($1, 64, '.'), 'alice', now() + interval '1 hour', now()) ON CONFLICT DO NOTHING", id)
	}
	o.exec(t, `INSERT INTO api_tokens (id, name, owner_kind, owner, scopes, hash, created_by, created_at, expires_at)
		VALUES ('t1', 'deploy', 'user', 'alice', '{read}', rpad('of-the-token', 64, '.'), 'alice', now(), now() + interval '1 day') ON CONFLICT DO NOTHING`)
}

func (o *oneServer) open(t *testing.T) string {
	t.Helper()
	return o.text(t, "SELECT rtrim(id, '.') FROM sessions ORDER BY id")
}

func (o *oneServer) said(t *testing.T) string {
	t.Helper()
	return o.text(t, "SELECT tenant || ': ' || actor || ' ' || detail FROM audit WHERE action = '"+ActionBehind+"' ORDER BY id")
}

func (o *oneServer) pulse() *Pulse {
	return NewPulse(o.st, func(b Behind) {
		o.mu.Lock()
		defer o.mu.Unlock()
		o.heard = append(o.heard, b)
	})
}

func TestAServerThatStartsOnADatabaseOfThePast(t *testing.T) {
	for name, tc := range map[string]struct {
		before string
		behind bool
	}{
		"the first one that leaves a sign of life":  {before: "DELETE FROM server_beat"},
		"after a stop of nine minutes":              {before: "UPDATE server_beat SET seen = now() - interval '9 minutes'"},
		"after eleven minutes without a server":     {before: "UPDATE server_beat SET seen = now() - interval '11 minutes'", behind: true},
		"on a database of last month":               {before: "UPDATE server_beat SET seen = now() - interval '30 days'", behind: true},
		"days after the command made it ready":      {before: "UPDATE server_beat SET seen = now() + interval '7 days' - interval '6 days'"},
		"weeks after the command made it ready":     {before: "UPDATE server_beat SET seen = now() + interval '7 days' - interval '21 days'", behind: true},
		"on a database whose clock was a bit ahead": {before: "UPDATE server_beat SET seen = now() + interval '1 minute'"},
	} {
		t.Run(name, func(t *testing.T) {
			o := newOneServer(t)
			must(t, o.pulse().Beat(t.Context()))
			o.signIn(t)
			o.exec(t, tc.before)
			next := o.pulse()
			must(t, next.Beat(t.Context()))
			if len(o.heard) != map[bool]int{true: 1}[tc.behind] {
				t.Fatalf("heard %+v", o.heard)
			}
			want, said := "browser of-the-token", ""
			if tc.behind {
				want = "of-the-token"
				until := " until=" + o.heard[0].Until.Format(time.RFC3339)
				rest := "system reason=no_server_for_long" + until + " sessions_ended=1 tokens_revoked=0 tokens_kept=1"
				said = `_system: ` + rest + ` tokens="deploy of alice" acme: ` + rest + ` globex: ` + rest
				if o.heard[0].Certain || time.Since(o.heard[0].Until) < QuietLimit {
					t.Errorf("heard %+v", o.heard[0])
				}
			}
			if got := o.open(t); got != want {
				t.Errorf("sessions: %q, want %q", got, want)
			}
			if got := o.said(t); got != said {
				t.Errorf("audit log:\n%s\nwant\n%s", got, said)
			}
			var metrics strings.Builder
			next.WriteMetrics(&metrics)
			if want := fmt.Sprintf("\nmitoshi_database_behind_total %d\n", len(o.heard)); !strings.Contains(metrics.String(), want) {
				t.Errorf("metrics:\n%s\nwant %s", metrics.String(), want)
			}
			o.signIn(t)
			must(t, next.Beat(t.Context()))
			must(t, o.pulse().Beat(t.Context()))
			if got := o.open(t); got != "browser of-the-token" {
				t.Errorf("sessions after more signs of life: %q", got)
			}
		})
	}
}

func TestServersThatGoOnNoticeADatabaseThatWentBack(t *testing.T) {
	for name, back := range map[string]string{
		"to a moment ago": "UPDATE server_beat SET n = 2, seen = now()",
		"to last month":   "UPDATE server_beat SET n = 2, seen = now() - interval '30 days'",
		"to a time before the first of its signs": "DELETE FROM server_beat",
	} {
		t.Run(name, func(t *testing.T) {
			o := newOneServer(t)
			one, two := o.pulse(), o.pulse()
			must(t, one.Beat(t.Context()))
			o.exec(t, "UPDATE server_beat SET n = $1", 90*beatJump)
			for range 3 {
				must(t, one.Beat(t.Context()))
				must(t, two.Beat(t.Context()))
			}
			for range 3 {
				must(t, two.Beat(t.Context()))
			}
			o.signIn(t)
			o.exec(t, back)
			must(t, one.Beat(t.Context()))
			if len(o.heard) != 1 || !o.heard[0].Certain || o.heard[0].Sessions != 1 || o.open(t) != "of-the-token" {
				t.Fatalf("heard %+v, open: %s", o.heard, o.open(t))
			}
			if got := o.said(t); strings.Count(got, "reason=older_than_this_server") != 3 {
				t.Errorf("audit log: %s", got)
			}
			o.signIn(t)
			for range 2 {
				must(t, two.Beat(t.Context()))
				must(t, one.Beat(t.Context()))
			}
			if len(o.heard) != 1 || o.open(t) != "browser of-the-token" {
				t.Errorf("a session that began after it ended too: heard %d, open: %s", len(o.heard), o.open(t))
			}
		})
	}
}

func TestADatabaseThatDidNotAnswerForAnHourEndsNoSession(t *testing.T) {
	o := newOneServer(t)
	p := o.pulse()
	must(t, p.Beat(t.Context()))
	o.signIn(t)
	o.exec(t, "UPDATE server_beat SET seen = now() - interval '1 hour'")
	must(t, p.Beat(t.Context()))
	if len(o.heard) != 0 || o.open(t) != "browser of-the-token" {
		t.Errorf("heard %+v, open: %s", o.heard, o.open(t))
	}
}

func TestAServerTrustsWhatTheCommandMadeReady(t *testing.T) {
	for name, late := range map[string]string{"at once": "0 seconds", "after a weekend": "3 days"} {
		t.Run(name, func(t *testing.T) {
			o := newOneServer(t)
			must(t, o.pulse().Beat(t.Context()))
			o.signIn(t)
			o.exec(t, "UPDATE server_beat SET seen = now() - interval '30 days'")
			back, err := Settle(t.Context(), o.dsn, "", Settlement{Backup: "monday", Actor: "operator", KeepSessions: true})
			must(t, err)
			if age := time.Since(back.Until); back.Sessions != 0 || len(back.Tokens) != 1 || age < 29*24*time.Hour || age > 31*24*time.Hour {
				t.Errorf("settled %+v", back)
			}
			twice, err := Settle(t.Context(), o.dsn, "", Settlement{Backup: "monday", Actor: "operator", KeepSessions: true})
			must(t, err)
			if ahead := time.Until(twice.Until); ahead > time.Minute {
				t.Errorf("the second run says that a server wrote %s from now", ahead)
			}
			o.exec(t, "UPDATE server_beat SET seen = seen - $1::text::interval", late)
			must(t, o.pulse().Beat(t.Context()))
			if len(o.heard) != 0 || o.open(t) != "browser of-the-token" {
				t.Errorf("heard %+v, open: %s", o.heard, o.open(t))
			}
			again, err := Settle(t.Context(), o.dsn, "", Settlement{Backup: "in place", Actor: "operator", RevokeTokens: true})
			must(t, err)
			if again.Revoked != 1 || again.Sessions != 1 || len(again.Tokens) != 0 || time.Since(again.Until) > time.Minute || o.open(t) != "" {
				t.Errorf("settled again %+v, open: %s", again, o.open(t))
			}
		})
	}
}

func TestServersThatStartTogetherEndTheSessionsOnce(t *testing.T) {
	o := newOneServer(t)
	must(t, o.pulse().Beat(t.Context()))
	o.signIn(t)
	o.exec(t, "UPDATE server_beat SET seen = now() - interval '1 day'")
	var wg sync.WaitGroup
	failed := make([]error, 6)
	for i := range failed {
		wg.Go(func() { failed[i] = o.pulse().Beat(t.Context()) })
	}
	wg.Wait()
	must(t, errors.Join(failed...))
	if len(o.heard) != 1 || strings.Count(o.said(t), "reason=") != 3 {
		t.Errorf("heard %d times, audit log: %s", len(o.heard), o.said(t))
	}
}

func TestTheServerCannotHideThatADatabaseWentBack(t *testing.T) {
	o := newOneServer(t)
	must(t, o.pulse().Beat(t.Context()))
	number := func() (n int64) {
		must(t, o.st.db.InTx(t.Context(), adminTenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), "SELECT audit_skip_ahead()")
			return err
		}))
		must(t, o.owner.QueryRow(t.Context(), "SELECT last_value FROM audit_id_seq").Scan(&n))
		return n
	}
	first := number()
	if now := time.Now().UnixMilli(); first < now-time.Minute.Milliseconds() || first > now+time.Minute.Milliseconds() {
		t.Errorf("the next row gets a number near %d, want the time in milliseconds", first)
	}
	o.exec(t, "SELECT setval('audit_id_seq', $1)", first+time.Hour.Milliseconds())
	if again := number(); again <= first+time.Hour.Milliseconds() {
		t.Errorf("the numbers went back from %d to %d", first+time.Hour.Milliseconds(), again)
	}
	for _, sql := range []string{"SELECT setval('audit_id_seq', 1)", "DELETE FROM server_beat", "TRUNCATE server_beat"} {
		err := o.st.db.InTx(t.Context(), adminTenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), sql)
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("%s as the server: %v", sql, err)
		}
	}
	if err := o.st.db.InTx(t.Context(), "acme", func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), "INSERT INTO server_beat DEFAULT VALUES")
		return err
	}); err == nil {
		t.Error("the tenant of an organization reaches the sign of life")
	}
}

func TestOnlyAPostgresStoreHasASignOfLife(t *testing.T) {
	p := NewPulse(mustOpen(t, "memory"), nil)
	if p != nil {
		t.Fatal("a store in memory has one")
	}
	must(t, p.Beat(t.Context()))
	p.Run(t.Context(), nil)
	var out strings.Builder
	p.WriteMetrics(&out)
	if out.String() != "" {
		t.Errorf("metrics: %s", out.String())
	}
}

func TestASignOfLifeThatFailsIsWrittenAgainSoon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		start := time.Now()
		var beats []int
		var heard []string
		go keepBeating(ctx, func(context.Context) error {
			at := int(time.Since(start).Seconds())
			beats = append(beats, at)
			if at > 60 && at < 135 || at > 195 {
				return fmt.Errorf("away at %d s", at)
			}
			return nil
		}, func(err error) { heard = append(heard, err.Error()) })
		time.Sleep(258 * time.Second)
		cancel()
		synctest.Wait()
		if want := []int{60, 120, 125, 130, 135, 195, 255}; !slices.Equal(beats, want) {
			t.Errorf("beats at %v, want %v", beats, want)
		}
		if want := []string{"away at 120 s", "away at 255 s"}; !slices.Equal(heard, want) {
			t.Errorf("heard %q, want %q", heard, want)
		}
	})
}
