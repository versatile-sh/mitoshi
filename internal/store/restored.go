package store

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	// ActionRestore is the audit action of a database that a command brought back from a backup.
	ActionRestore = "database.restore"
	// ActionBehind is the audit action of a server that found its database as it was some time ago.
	ActionBehind = "database.behind"

	maxTokensNamed = 20
	settledFor     = 7 * 24 * time.Hour
)

// Settlement says what Settle does with the access that Backup brings back: without a choice the sessions end and the API tokens stay.
type Settlement struct {
	Backup       string
	Actor        string
	KeepSessions bool
	RevokeTokens bool
}

// Settled is what came back with a database of some time ago, and what of it ended: Until is the last sign of life in it, Heads the ends of its audit chains,
// Tokens the API tokens that work again, and People the active people of its directory.
type Settled struct {
	Until    time.Time
	Heads    map[string]AuditHead
	Sessions int
	Revoked  int
	Tokens   []model.APIToken
	People   int
}

// Settle makes a database that came back from a backup safe to serve, over dsn without its mitoshi_role: access that was taken away since the backup does not count again unnoticed.
// Each audit chain gets a row that says so, and new rows get numbers above every number that a collector may know from a row that is gone.
func Settle(ctx context.Context, dsn, directDSN string, opt Settlement) (Settled, error) {
	st, err := openOwner(dsn, directDSN)
	if err != nil {
		return Settled{}, err
	}
	defer func() { _ = st.Close() }()
	var out Settled
	err = st.db.InTx(ctx, adminTenant, func(tx pgx.Tx) error {
		until, err := lastSign(ctx, tx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE server_beat SET seen = now() + make_interval(secs => $1)", settledFor.Seconds()); err != nil {
			return err
		}
		out, err = settling{
			action: ActionRestore, actor: opt.Actor, before: "backup=" + quoted(opt.Backup), after: " via=command",
			until: until, keepSessions: opt.KeepSessions, revokeTokens: opt.RevokeTokens,
		}.run(ctx, tx)
		return err
	})
	if err != nil {
		return Settled{}, fmt.Errorf("store: settle the restored database: %w", err)
	}
	return out, nil
}

func lastSign(ctx context.Context, tx pgx.Tx) (time.Time, error) {
	var at *time.Time
	err := tx.QueryRow(ctx, "SELECT coalesce((SELECT seen FROM server_beat WHERE seen <= now()), (SELECT max(t) FROM audit))").Scan(&at)
	if err != nil || at == nil {
		return time.Time{}, err
	}
	return at.UTC(), nil
}

type settling struct {
	action, actor, before, after string
	until                        time.Time
	keepSessions, revokeTokens   bool
}

func (s settling) run(ctx context.Context, tx pgx.Tx) (Settled, error) {
	out := Settled{Until: s.until, Heads: map[string]AuditHead{}}
	for _, step := range []func(context.Context, pgx.Tx, *Settled) error{readHeads, s.end, readAccess, s.explain} {
		if err := step(ctx, tx, &out); err != nil {
			return Settled{}, err
		}
	}
	return out, nil
}

func readHeads(ctx context.Context, tx pgx.Tx, out *Settled) error {
	rows, err := tx.Query(ctx, "SELECT tenant, seq, hash, pruned_seq FROM audit_tails()")
	if err != nil {
		return err
	}
	var tenant string
	var h AuditHead
	_, err = pgx.ForEachRow(rows, []any{&tenant, &h.Seq, &h.Hash, &h.PrunedSeq}, func() error {
		out.Heads[tenant] = h
		return nil
	})
	return err
}

func (s settling) end(ctx context.Context, tx pgx.Tx, out *Settled) error {
	var failed error
	run := func(query string) int {
		if failed != nil {
			return 0
		}
		tag, err := tx.Exec(ctx, query)
		failed = err
		return int(tag.RowsAffected())
	}
	if s.revokeTokens {
		out.Revoked = run("UPDATE api_tokens SET revoked_at = now() WHERE revoked_at IS NULL AND expires_at > now()")
		run("DELETE FROM sessions s USING api_tokens t WHERE t.hash = s.id")
	}
	if !s.keepSessions {
		out.Sessions = run("DELETE FROM sessions s WHERE NOT EXISTS (SELECT 1 FROM api_tokens t WHERE t.hash = s.id)")
		run("DELETE FROM login_states")
		run("DELETE FROM device_flows")
		run("DELETE FROM mcp_sessions")
	}
	return failed
}

func readAccess(ctx context.Context, tx pgx.Tx, out *Settled) error {
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM scim_users WHERE active").Scan(&out.People); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, "SELECT "+tokenColumns+" FROM api_tokens WHERE revoked_at IS NULL AND expires_at > now() ORDER BY owner, name, id")
	if err != nil {
		return err
	}
	out.Tokens, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.APIToken, error) { return scanToken(row) })
	return err
}

func (s settling) explain(ctx context.Context, tx pgx.Tx, out *Settled) error {
	if _, err := tx.Exec(ctx, "SELECT audit_skip_ahead()"); err != nil {
		return err
	}
	chains := []string{systemTenant}
	for tenant := range out.Heads {
		if tenant != systemTenant {
			chains = append(chains, tenant)
		}
	}
	slices.Sort(chains)
	detail := s.before
	if !s.until.IsZero() {
		detail += " until=" + s.until.Format(time.RFC3339)
	}
	detail += fmt.Sprintf(" sessions_ended=%d tokens_revoked=%d tokens_kept=%d", out.Sessions, out.Revoked, len(out.Tokens))
	for _, tenant := range chains {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant', $1, true)", tenant); err != nil {
			return err
		}
		e := model.AuditEntry{T: time.Now(), Actor: s.actor, Action: s.action, Target: "database", Detail: detail}
		if tenant == systemTenant && len(out.Tokens) > 0 {
			e.Detail += " tokens=" + quoted(NameTokens(out.Tokens))
		}
		e.Detail += s.after
		if err := appendAudit(ctx, tx, tenant, e); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, "SELECT set_config('app.tenant', $1, true)", adminTenant)
	return err
}

// NameTokens names the first tokens and their owners in one line, and says how many more there are.
func NameTokens(tokens []model.APIToken) string {
	var out []string
	for _, t := range tokens[:min(len(tokens), maxTokensNamed)] {
		owner := t.Owner
		if t.OwnerKind != model.OwnerUser {
			owner = "the service account " + owner
		}
		out = append(out, t.Name+" of "+owner)
	}
	if more := len(tokens) - maxTokensNamed; more > 0 {
		out = append(out, fmt.Sprintf("and %d more", more))
	}
	return strings.Join(out, ", ")
}

func quoted(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
