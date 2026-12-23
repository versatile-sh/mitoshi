package store

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	_ Eraser            = (*postgres)(nil)
	_ ActorEraser       = (*postgres)(nil)
	_ PreferencesEraser = (*postgres)(nil)
)

type eraseStep struct {
	table string
	where string
	args  []any
}

func (p *postgres) runSteps(ctx context.Context, dry bool, steps []eraseStep, rep *ErasureReport) error {
	for _, st := range steps {
		query := "DELETE FROM " + st.table + " WHERE " + st.where
		if dry {
			query = "SELECT count(*) FROM " + st.table + " WHERE " + st.where
		}
		n := 0
		err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
			if dry {
				return tx.QueryRow(ctx, query, st.args...).Scan(&n)
			}
			tag, err := tx.Exec(ctx, query, st.args...)
			n = int(tag.RowsAffected())
			return err
		})
		if err != nil {
			return err
		}
		rep.add(st.table, n)
	}
	return nil
}

func (p *postgres) tableExists(ctx context.Context, name string) (bool, error) {
	ok := false
	err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", name).Scan(&ok)
	})
	return ok, err
}

func (p *postgres) repoSpellings(ctx context.Context, tenant, repo string) ([]string, error) {
	out := []string{repo}
	err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT repo FROM runs WHERE tenant = $1 AND lower(repo) = lower($2)
			UNION SELECT repo FROM job_logs WHERE tenant = $1 AND lower(repo) = lower($2)
			UNION SELECT repo FROM e2e_runs WHERE tenant = $1 AND lower(repo) = lower($2)
			UNION SELECT repo FROM interface_runs WHERE tenant = $1 AND lower(repo) = lower($2)
			UNION SELECT repo FROM test_results WHERE tenant = $1 AND lower(repo) = lower($2)
			UNION SELECT repo FROM test_quarantine WHERE tenant = $1 AND lower(repo) = lower($2)
			UNION SELECT repo FROM run_follows WHERE tenant = $1 AND repo = lower($2)`, tenant, repo)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r string
			if err := rows.Scan(&r); err != nil {
				return err
			}
			if !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
		return rows.Err()
	})
	return out, err
}

func (p *postgres) exclusiveBlobKeys(ctx context.Context, tenant string, repos []string) ([]string, error) {
	var keys []string
	err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT DISTINCT j.blob_key FROM job_logs j
			WHERE j.tenant = $1 AND j.repo = ANY($2)
			AND NOT EXISTS (SELECT 1 FROM job_logs o WHERE o.tenant = j.tenant AND o.blob_key = j.blob_key AND NOT (o.repo = ANY($2)))
			ORDER BY 1`, tenant, repos)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k string
			if err := rows.Scan(&k); err != nil {
				return err
			}
			keys = append(keys, k)
		}
		return rows.Err()
	})
	return keys, err
}

func (p *postgres) EraseRepo(ctx context.Context, repo string, dry bool) (ErasureReport, error) {
	var rep ErasureReport
	if err := requireMaintenance(ctx); err != nil {
		return rep, err
	}
	tenant, _, err := splitRepo(repo)
	if err != nil {
		return rep, err
	}
	spellings, err := p.repoSpellings(ctx, tenant, repo)
	if err != nil {
		return rep, err
	}
	keys, err := p.exclusiveBlobKeys(ctx, tenant, spellings)
	if err != nil {
		return rep, err
	}
	rep.BlobKeys = keys
	byRepo := func(table string) eraseStep {
		return eraseStep{table: table, where: "tenant = $1 AND repo = ANY($2)", args: []any{tenant, spellings}}
	}
	steps := []eraseStep{byRepo("log_chunks"), byRepo("sample_chunks"), byRepo("samples"), byRepo("analyses"), byRepo("run_completions"), byRepo("test_quarantine"), byRepo("test_results"), byRepo("e2e_media"), byRepo("e2e_tests"), byRepo("e2e_runs"), byRepo("interface_runs"), byRepo("run_follows")}
	if vec, err := p.tableExists(ctx, "chunk_embeddings"); err != nil {
		return rep, err
	} else if vec {
		steps = append(steps, byRepo("chunk_embeddings"))
	}
	steps = append(steps,
		eraseStep{table: "blob_refs", where: "tenant = $1 AND key = ANY($2)", args: []any{tenant, keys}},
		byRepo("job_logs"),
		byRepo("runs"),
		eraseStep{table: "jobs", where: "tenant = $1 AND position(lower($2::text) in lower(payload::text)) > 0", args: []any{tenant, repo}},
		eraseStep{table: "cache_entries", where: "tenant = $1 AND position(lower('/' || $2::text) in lower(key)) > 0", args: []any{systemTenant, repo}},
	)
	return rep, p.runSteps(ctx, dry, steps, &rep)
}

func (p *postgres) EraseTenant(ctx context.Context, tenant string, dry bool) (ErasureReport, error) {
	var rep ErasureReport
	if err := requireMaintenance(ctx); err != nil {
		return rep, err
	}
	tenant = strings.ToLower(tenant)
	if !validName(tenant) || tenant == systemTenant {
		return rep, ErrInvalidRef
	}
	byTenant := func(table string) eraseStep {
		return eraseStep{table: table, where: "tenant = $1", args: []any{tenant}}
	}
	steps := []eraseStep{
		byTenant("log_chunks"), byTenant("sample_chunks"), byTenant("samples"), byTenant("analyses"),
		byTenant("run_completions"), byTenant("test_quarantine"), byTenant("test_results"),
		byTenant("e2e_media"), byTenant("e2e_tests"), byTenant("e2e_runs"), byTenant("interface_runs"), byTenant("run_follows"),
	}
	if vec, err := p.tableExists(ctx, "chunk_embeddings"); err != nil {
		return rep, err
	} else if vec {
		steps = append(steps, byTenant("chunk_embeddings"))
	}
	steps = append(steps,
		byTenant("blob_refs"), byTenant("job_logs"), byTenant("runs"),
		byTenant("ai_messages"), byTenant("ai_conversations"), byTenant("ai_usage"), byTenant("ai_turns"),
		byTenant("jobs"),
		eraseStep{table: "cache_entries", where: "tenant = $1 AND (position(lower('/' || $2::text || '/') in lower(key)) > 0 OR lower(key) LIKE '%/' || lower($2::text))", args: []any{systemTenant, tenant}},
	)
	if err := p.runSteps(ctx, dry, steps, &rep); err != nil {
		return rep, err
	}
	n, err := p.eraseTenantSettings(ctx, tenant, dry)
	rep.add("settings_versions", n)
	return rep, err
}

func (p *postgres) eraseTenantSettings(ctx context.Context, tenant string, dry bool) (int, error) {
	n := 0
	err := p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		if dry {
			return tx.QueryRow(ctx, "SELECT count(*) FROM settings_versions WHERE scope = $1", tenant).Scan(&n)
		}
		return tx.QueryRow(ctx, "SELECT erase_tenant_settings($1)", tenant).Scan(&n)
	})
	return n, err
}

type actorRow struct {
	scope string
	actor string
	n     int
}

func (p *postgres) scanActors(ctx context.Context, fn, scopeCol string, who model.ActorMatch) ([]actorRow, error) {
	var out []actorRow
	err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+scopeCol+", actor, n FROM "+fn+"($1,$2)", nonNil(who.Exact), nonNil(who.Like))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r actorRow
			var n int64
			if err := rows.Scan(&r.scope, &r.actor, &n); err != nil {
				return err
			}
			r.n = int(n)
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func (p *postgres) EraseActors(ctx context.Context, who model.ActorMatch, dry bool) (ErasureReport, error) {
	var rep ErasureReport
	if err := requireMaintenance(ctx); err != nil {
		return rep, err
	}
	if who.Empty() {
		return rep, ErrInvalidRef
	}
	auditRows, err := p.scanActors(ctx, "audit_actor_scan", "tenant", who)
	if err != nil {
		return rep, err
	}
	settingRows, err := p.scanActors(ctx, "settings_actor_scan", "scope", who)
	if err != nil {
		return rep, err
	}
	quarantine, err := p.quarantineActors(ctx, who)
	if err != nil {
		return rep, err
	}
	for _, r := range auditRows {
		if strings.HasPrefix(r.actor, erasedActorPrefix) {
			continue
		}
		rep.add("audit", r.n)
		if !dry {
			if err := p.redactAuditActor(ctx, r.scope, r.actor); err != nil {
				return rep, err
			}
		}
	}
	for _, r := range settingRows {
		if strings.HasPrefix(r.actor, erasedActorPrefix) {
			continue
		}
		rep.add("settings_versions", r.n)
		if !dry {
			if err := p.redactSettingsActor(ctx, r.scope, r.actor); err != nil {
				return rep, err
			}
		}
	}
	for _, q := range quarantine {
		rep.add("test_quarantine", q.n)
		if !dry {
			if err := p.redactQuarantineActor(ctx, q); err != nil {
				return rep, err
			}
		}
	}
	return rep, nil
}

func (p *postgres) redactAuditActor(ctx context.Context, tenant, actor string) error {
	return p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", "audit:"+tenant); err != nil {
			return err
		}
		ref, err := ensureActorRef(ctx, tx, tenant, actor)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT audit_redact_actor($1,$2,$3)", tenant, actor, ref); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "DELETE FROM audit_actors WHERE tenant = $1 AND actor = $2", tenant, actor)
		return err
	})
}

func (p *postgres) redactSettingsActor(ctx context.Context, scope, actor string) error {
	salt := newSalt()
	pseudonym := ErasedActor(ActorRef(salt, actor))
	return p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "SELECT settings_redact_actor($1,$2,$3)", scope, actor, pseudonym)
		return err
	})
}

func (p *postgres) quarantineActors(ctx context.Context, who model.ActorMatch) ([]actorRow, error) {
	var out []actorRow
	err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT tenant, actor, count(*) FROM test_quarantine
			WHERE (lower(actor) = ANY($1) OR lower(actor) LIKE ANY($2)) AND actor NOT LIKE 'erased:%' GROUP BY tenant, actor`, nonNil(who.Exact), nonNil(who.Like))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r actorRow
			var n int64
			if err := rows.Scan(&r.scope, &r.actor, &n); err != nil {
				return err
			}
			r.n = int(n)
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (p *postgres) redactQuarantineActor(ctx context.Context, r actorRow) error {
	pseudonym := ErasedActor(ActorRef(newSalt(), r.actor))
	return p.withTenant(ctx, r.scope, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE test_quarantine SET actor = $1 WHERE tenant = $2 AND actor = $3", pseudonym, r.scope, r.actor)
		return err
	})
}

func (p *postgres) ErasePreferences(ctx context.Context, user string) (bool, error) {
	key, err := UserKey(user)
	if err != nil {
		return false, err
	}
	found := false
	err = p.withUser(ctx, key, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM user_preferences WHERE user_key = $1", key)
		found = tag.RowsAffected() > 0
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return found, err
}
