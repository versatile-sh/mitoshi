package store

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const conversationsDir = ".ai"

// Conversations returns the assistant store that sits beside st: Postgres tables, a private file in the store directory, or memory.
func Conversations(st model.Store) (conv.Store, error) {
	switch s := st.(type) {
	case *postgres:
		return &pgConversations{p: s}, nil
	case *fileStore:
		return conv.NewFile(filepath.Join(s.dir, conversationsDir))
	}
	return conv.NewMemory(), nil
}

type pgConversations struct{ p *postgres }

func (c *pgConversations) Create(ctx context.Context, cv conv.Conversation) error {
	if err := conv.ValidateConversation(cv); err != nil {
		return err
	}
	raw, err := json.Marshal(cv.Context)
	if err != nil {
		return err
	}
	return c.p.withTenant(ctx, cv.Tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO ai_conversations (id, tenant, owner, title, context, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, cv.ID, cv.Tenant, cv.Owner, cv.Title, raw, cv.CreatedAt.UTC(), cv.UpdatedAt.UTC())
		return err
	})
}

func scanConversation(row pgx.Row, tenant, owner string) (conv.Conversation, error) {
	cv := conv.Conversation{Tenant: tenant, Owner: owner}
	var raw []byte
	if err := row.Scan(&cv.ID, &cv.Title, &raw, &cv.CreatedAt, &cv.UpdatedAt); err != nil {
		return conv.Conversation{}, err
	}
	if err := json.Unmarshal(raw, &cv.Context); err != nil {
		return conv.Conversation{}, err
	}
	return cv, nil
}

func (c *pgConversations) Get(ctx context.Context, tenant, owner, id string) (conv.Conversation, bool, error) {
	if !conv.ValidID(id) {
		return conv.Conversation{}, false, nil
	}
	var out conv.Conversation
	err := c.p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		out, err = scanConversation(tx.QueryRow(ctx, `SELECT id, title, context, created_at, updated_at FROM ai_conversations
			WHERE id = $1 AND tenant = $2 AND owner = $3`, id, tenant, owner), tenant, owner)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return conv.Conversation{}, false, nil
	}
	return out, err == nil, err
}

func (c *pgConversations) List(ctx context.Context, tenant, owner string, limit int) ([]conv.Conversation, error) {
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	out := []conv.Conversation{}
	err := c.p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, title, context, created_at, updated_at FROM ai_conversations
			WHERE tenant = $1 AND owner = $2 ORDER BY updated_at DESC, id LIMIT $3`, tenant, owner, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			cv, err := scanConversation(rows, tenant, owner)
			if err != nil {
				return err
			}
			out = append(out, cv)
		}
		return rows.Err()
	})
	return out, err
}

func (c *pgConversations) Messages(ctx context.Context, tenant, owner, id string) ([]conv.Message, error) {
	if !conv.ValidID(id) {
		return nil, conv.ErrNotFound
	}
	var out []conv.Message
	err := c.p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		var one int
		if err := tx.QueryRow(ctx, "SELECT 1 FROM ai_conversations WHERE id = $1 AND tenant = $2 AND owner = $3", id, tenant, owner).Scan(&one); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT seq, role, parts, provider_blocks, model, tokens_in, tokens_out, created_at
			FROM ai_messages WHERE conversation_id = $1 AND tenant = $2 ORDER BY seq`, id, tenant)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m conv.Message
			var role string
			var parts, blocks []byte
			if err := rows.Scan(&m.Seq, &role, &parts, &blocks, &m.Model, &m.TokensIn, &m.TokensOut, &m.CreatedAt); err != nil {
				return err
			}
			m.Role = provider.Role(role)
			if err := json.Unmarshal(parts, &m.Parts); err != nil {
				return err
			}
			if len(blocks) > 0 {
				m.ProviderBlocks = blocks
			}
			out = append(out, m)
		}
		return rows.Err()
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, conv.ErrNotFound
	}
	return out, err
}

func (c *pgConversations) Append(ctx context.Context, tenant, owner, id string, m conv.Message) (conv.Message, error) {
	if err := conv.ValidateMessage(m); err != nil {
		return conv.Message{}, err
	}
	if !conv.ValidID(id) {
		return conv.Message{}, conv.ErrNotFound
	}
	if m.Parts == nil {
		m.Parts = []conv.Part{}
	}
	parts, err := json.Marshal(m.Parts)
	if err != nil {
		return conv.Message{}, err
	}
	var blocks any
	if len(m.ProviderBlocks) > 0 {
		blocks = []byte(m.ProviderBlocks)
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now().UTC()
	}
	err = c.p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		var one int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM ai_conversations WHERE id = $1 AND tenant = $2 AND owner = $3 FOR UPDATE`,
			id, tenant, owner).Scan(&one); err != nil {
			return err
		}
		var next, count int
		if err := tx.QueryRow(ctx, "SELECT coalesce(max(seq), 0) + 1, count(*) FROM ai_messages WHERE conversation_id = $1", id).Scan(&next, &count); err != nil {
			return err
		}
		if count >= conv.MaxMessages {
			return conv.ErrFull
		}
		m.Seq = next
		if _, err := tx.Exec(ctx, `INSERT INTO ai_messages (tenant, conversation_id, seq, role, parts, provider_blocks, model, tokens_in, tokens_out, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			tenant, id, m.Seq, string(m.Role), parts, blocks, m.Model, m.TokensIn, m.TokensOut, m.CreatedAt.UTC()); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE ai_conversations SET updated_at = greatest(updated_at, $2) WHERE id = $1", id, m.CreatedAt.UTC())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return conv.Message{}, conv.ErrNotFound
	}
	if err != nil {
		return conv.Message{}, err
	}
	return m, nil
}

func (c *pgConversations) Delete(ctx context.Context, tenant, owner, id string) (bool, error) {
	if !conv.ValidID(id) {
		return false, nil
	}
	deleted := false
	err := c.p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM ai_conversations WHERE id = $1 AND tenant = $2 AND owner = $3", id, tenant, owner)
		deleted = tag.RowsAffected() > 0
		return err
	})
	return deleted, err
}

func (c *pgConversations) Sweep(ctx context.Context, tenant string, before time.Time) (conv.Swept, error) {
	var out conv.Swept
	err := c.p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM ai_messages m JOIN ai_conversations c ON c.id = m.conversation_id
			WHERE c.tenant = $1 AND c.updated_at < $2`, tenant, before.UTC()).Scan(&out.Messages); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "DELETE FROM ai_conversations WHERE tenant = $1 AND updated_at < $2", tenant, before.UTC())
		if err != nil {
			return err
		}
		out.Conversations = int(tag.RowsAffected())
		tag, err = tx.Exec(ctx, "DELETE FROM ai_messages WHERE tenant = $1 AND created_at < $2", tenant, before.UTC())
		out.Messages += int(tag.RowsAffected())
		return err
	})
	return out, err
}

func (c *pgConversations) Add(ctx context.Context, u conv.Usage) error {
	if err := conv.ValidateUsage(u); err != nil {
		return err
	}
	return c.p.withTenant(ctx, u.Tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO ai_usage (tenant, owner, day, model, input, output, cache_read, cost_micro_usd)
			VALUES ($1, $2, $3::date, $4, $5, $6, $7, $8)
			ON CONFLICT (tenant, day, owner, model) DO UPDATE SET
				input = ai_usage.input + EXCLUDED.input, output = ai_usage.output + EXCLUDED.output,
				cache_read = ai_usage.cache_read + EXCLUDED.cache_read, cost_micro_usd = ai_usage.cost_micro_usd + EXCLUDED.cost_micro_usd`,
			u.Tenant, u.User, conv.Day(u.Day).Format(time.DateOnly), u.Model, u.Input, u.Output, u.CacheRead, u.CostMicroUSD)
		return err
	})
}

func (c *pgConversations) Spent(ctx context.Context, tenant, user string, day time.Time) (policy.Spend, error) {
	var s policy.Spend
	err := c.p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT coalesce(sum(cost_micro_usd), 0)::bigint, coalesce(sum(cost_micro_usd) FILTER (WHERE owner = $2), 0)::bigint
			FROM ai_usage WHERE tenant = $1 AND day = $3::date`, tenant, user, conv.Day(day).Format(time.DateOnly)).Scan(&s.TenantMicroUSD, &s.UserMicroUSD)
	})
	return s, err
}

func (c *pgConversations) BeginTurn(ctx context.Context, now time.Time, tenant, owner string, max int, ttl time.Duration) (string, bool, error) {
	if tenant == "" || owner == "" || max < 1 || ttl <= 0 {
		return "", false, conv.ErrInvalid
	}
	id := conv.NewID()
	granted := false
	err := c.p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", "ai_turns:"+tenant+":"+owner); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM ai_turns WHERE tenant = $1 AND lease_until <= $2", tenant, now.UTC()); err != nil {
			return err
		}
		var active int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM ai_turns WHERE tenant = $1 AND owner = $2 AND lease_until > $3", tenant, owner, now.UTC()).Scan(&active); err != nil {
			return err
		}
		if active >= max {
			return nil
		}
		_, err := tx.Exec(ctx, "INSERT INTO ai_turns (id, tenant, owner, lease_until) VALUES ($1, $2, $3, $4)", id, tenant, owner, now.Add(ttl).UTC())
		granted = err == nil
		return err
	})
	if err != nil || !granted {
		return "", false, err
	}
	return id, true, nil
}

func (c *pgConversations) EndTurn(ctx context.Context, tenant, id string) error {
	return c.p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "DELETE FROM ai_turns WHERE id = $1 AND tenant = $2", id, tenant)
		return err
	})
}

var _ conv.OwnerEraser = (*pgConversations)(nil)

func (c *pgConversations) EraseOwners(ctx context.Context, who model.ActorMatch, dry bool) (conv.Erased, error) {
	var out conv.Erased
	if err := requireMaintenance(ctx); err != nil {
		return out, err
	}
	err := c.p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM ai_messages m JOIN ai_conversations c ON c.id = m.conversation_id
			WHERE lower(c.owner) = ANY($1) OR lower(c.owner) LIKE ANY($2)`, nonNil(who.Exact), nonNil(who.Like)).Scan(&out.Messages); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM ai_conversations WHERE lower(owner) = ANY($1) OR lower(owner) LIKE ANY($2)", nonNil(who.Exact), nonNil(who.Like)).Scan(&out.Conversations); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM ai_usage WHERE lower(owner) = ANY($1) OR lower(owner) LIKE ANY($2)", nonNil(who.Exact), nonNil(who.Like)).Scan(&out.Usage); err != nil {
			return err
		}
		if dry {
			return nil
		}
		for _, q := range []string{
			"DELETE FROM ai_conversations WHERE lower(owner) = ANY($1) OR lower(owner) LIKE ANY($2)",
			"DELETE FROM ai_usage WHERE lower(owner) = ANY($1) OR lower(owner) LIKE ANY($2)",
			"DELETE FROM ai_turns WHERE lower(owner) = ANY($1) OR lower(owner) LIKE ANY($2)",
		} {
			if _, err := tx.Exec(ctx, q, nonNil(who.Exact), nonNil(who.Like)); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}
