package state

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

const (
	systemScope  = "_system"
	touchEvery   = 30 * time.Second
	mcpLockKey   = "mitoshi_mcp_sessions"
	deliveryKeep = 48 * time.Hour
)

type postgresState struct {
	db   *pg.Pool
	seal *Sealer
}

func (p *postgresState) tx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	return p.db.InTx(ctx, systemScope, fn)
}

// NewPostgres returns Stores backed by Postgres system tables; secrets are sealed with seal and identifiers are stored hashed.
func NewPostgres(db *pg.Pool, seal *Sealer, notify Notifier) *Stores {
	p := &postgresState{db: db, seal: seal}
	return &Stores{
		Sessions: pgSessions{p}, Logins: pgLogins{p}, Links: pgLinks{p}, Revocations: pgRevocations{p},
		MCP: pgMCP{p}, Deliveries: pgDeliveries{p}, Devices: pgDevices{p}, Directory: pgDirectory{p}, Notify: notify, Shared: true,
	}
}

func orObject(b []byte) []byte {
	if len(b) == 0 {
		return []byte("{}")
	}
	return b
}

type pgSessions struct{ *postgresState }

func (p pgSessions) sealed(aad, text string) []byte {
	if text == "" {
		return nil
	}
	return p.seal.Seal(text, aad)
}

func hintRow(id string) string { return id + "/hint" }

const sessionInsert = `INSERT INTO sessions (id, login, sub, email, token_enc, data, exp, seen, provider, provider_sid, opened, hint_enc)
	VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`

func (p pgSessions) args(s Session) []any {
	h, opened := HashID(s.ID), s.Opened
	if opened.IsZero() {
		opened = s.Seen
	}
	return []any{h, s.Login, s.Sub, s.Email, p.sealed(h, s.Token), orObject(s.Data), s.Exp, s.Seen, s.Provider, s.ProviderSID, opened, p.sealed(hintRow(h), s.Hint)}
}

func (p pgSessions) Put(ctx context.Context, s Session) error {
	return p.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sessionInsert+` ON CONFLICT (id) DO UPDATE SET login = EXCLUDED.login, sub = EXCLUDED.sub, email = EXCLUDED.email,
			token_enc = EXCLUDED.token_enc, data = EXCLUDED.data, exp = EXCLUDED.exp, seen = EXCLUDED.seen,
			provider = EXCLUDED.provider, provider_sid = EXCLUDED.provider_sid, opened = EXCLUDED.opened, hint_enc = EXCLUDED.hint_enc`, p.args(s)...)
		return err
	})
}

type sessionRow struct {
	login, sub, email string
	token             []byte
	data              []byte
	exp, seen         time.Time
	rotatedTo         string
	rotatedSID        []byte
	rotatedUntil      *time.Time
	provider, sid     string
	opened            time.Time
	hint              []byte
}

func loadSession(ctx context.Context, tx pgx.Tx, h string) (sessionRow, bool, error) {
	var r sessionRow
	err := tx.QueryRow(ctx, `SELECT login, sub, email, token_enc, data, exp, seen, rotated_to, rotated_sid, rotated_until, provider, provider_sid, opened, hint_enc
		FROM sessions WHERE id = $1`, h).Scan(&r.login, &r.sub, &r.email, &r.token, &r.data, &r.exp, &r.seen, &r.rotatedTo, &r.rotatedSID, &r.rotatedUntil,
		&r.provider, &r.sid, &r.opened, &r.hint)
	if errors.Is(err, pgx.ErrNoRows) {
		return sessionRow{}, false, nil
	}
	return r, err == nil, err
}

func (p pgSessions) Get(ctx context.Context, id string, now time.Time) (Session, bool, error) {
	var out Session
	var found bool
	err := p.tx(ctx, func(tx pgx.Tx) error {
		h := HashID(id)
		r, ok, err := loadSession(ctx, tx, h)
		if err != nil || !ok {
			return err
		}
		if r.rotatedTo != "" {
			if r.rotatedUntil == nil || !now.Before(*r.rotatedUntil) || r.rotatedSID == nil {
				return nil
			}
			raw, err := p.seal.Open(r.rotatedSID, h)
			if err != nil {
				return nil
			}
			id, h = raw, HashID(raw)
			if r, ok, err = loadSession(ctx, tx, h); err != nil || !ok {
				return err
			}
		}
		if !now.Before(r.exp) {
			return nil
		}
		token := ""
		if r.token != nil {
			if token, err = p.seal.Open(r.token, h); err != nil {
				return nil
			}
		}
		out = Session{ID: id, Login: r.login, Sub: r.sub, Email: r.email, Token: token, Data: r.data, Exp: r.exp, Seen: r.seen, Provider: r.provider, ProviderSID: r.sid, Opened: r.opened}
		if r.hint != nil {
			out.Hint, _ = p.seal.Open(r.hint, hintRow(h))
		}
		found = true
		return nil
	})
	return out, found, err
}

func (p pgSessions) Touch(ctx context.Context, id string, seen time.Time) error {
	return p.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE sessions SET seen = $2 WHERE id = $1 AND rotated_to = '' AND seen < $2::timestamptz - make_interval(secs => $3)`,
			HashID(id), seen, touchEvery.Seconds())
		return err
	})
}

func (p pgSessions) Update(ctx context.Context, s Session) (bool, error) {
	var n int64
	err := p.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE sessions SET login = $2, sub = $3, email = $4, token_enc = $5, data = $6, exp = $7, seen = $8,
			provider = $9, provider_sid = $10, opened = $11, hint_enc = $12 WHERE id = $1 AND rotated_to = ''`, p.args(s)...)
		n = tag.RowsAffected()
		return err
	})
	return n > 0, err
}

func (p pgSessions) Rotate(ctx context.Context, oldID string, next Session, graceUntil time.Time) (bool, error) {
	oldH, nextH := HashID(oldID), HashID(next.ID)
	var moved bool
	err := p.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE sessions SET rotated_to = $2, rotated_sid = $3, rotated_until = $4, exp = $4,
			token_enc = NULL, hint_enc = NULL, provider = '', provider_sid = '', data = '{}'
			WHERE id = $1 AND rotated_to = ''`, oldH, nextH, p.seal.Seal(next.ID, oldH), graceUntil)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		moved = true
		_, err = tx.Exec(ctx, sessionInsert, p.args(next)...)
		return err
	})
	return moved, err
}

func (p pgSessions) Delete(ctx context.Context, id string) (Session, bool, error) {
	var out Session
	var found bool
	err := p.tx(ctx, func(tx pgx.Tx) error {
		var rotatedTo string
		err := tx.QueryRow(ctx, `DELETE FROM sessions WHERE id = $1 RETURNING login, sub, rotated_to`, HashID(id)).Scan(&out.Login, &out.Sub, &rotatedTo)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		if rotatedTo == "" {
			return nil
		}
		err = tx.QueryRow(ctx, `DELETE FROM sessions WHERE id = $1 RETURNING login, sub`, rotatedTo).Scan(&out.Login, &out.Sub)
		if errors.Is(err, pgx.ErrNoRows) {
			found = false
			return nil
		}
		return err
	})
	return out, found, err
}

func (p pgSessions) DeleteBy(ctx context.Context, sel Selector) ([]Session, error) {
	return p.end(ctx, `($1 <> '' AND lower(login) = $1) OR ($2 <> '' AND sub <> '' AND (lower(sub) = $2 OR email = $2))`, lower(sel.Login), lower(sel.Subject))
}

func (p pgSessions) EndAtProvider(ctx context.Context, end ProviderEnd) ([]Session, error) {
	return p.end(ctx, `$1 <> '' AND provider = $1 AND opened <= $4
		AND (($2 <> '' AND provider_sid = $2) OR ($3 <> '' AND sub = $3 AND ($2 = '' OR provider_sid = '')))`, end.Provider, end.SID, end.Subject, end.Before)
}

func (p pgSessions) end(ctx context.Context, where string, args ...any) ([]Session, error) {
	var out []Session
	err := p.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `DELETE FROM sessions WHERE rotated_to = '' AND (`+where+`) RETURNING id, login, sub`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var s Session
			if err := rows.Scan(&s.ID, &s.Login, &s.Sub); err != nil {
				return err
			}
			out = append(out, s)
		}
		return rows.Err()
	})
	return out, err
}

func (p pgSessions) List(ctx context.Context, now time.Time) ([]Session, error) {
	var out []Session
	err := p.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, login, sub, email, data, exp, seen FROM sessions WHERE rotated_to = '' AND exp > $1`, now)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var s Session
			if err := rows.Scan(&s.ID, &s.Login, &s.Sub, &s.Email, &s.Data, &s.Exp, &s.Seen); err != nil {
				return err
			}
			out = append(out, s)
		}
		return rows.Err()
	})
	return out, err
}

func (p pgSessions) Sweep(ctx context.Context, now time.Time) (int, error) {
	return p.sweep(ctx, `DELETE FROM sessions WHERE exp <= $1`, now)
}

func (p *postgresState) sweep(ctx context.Context, query string, now time.Time) (int, error) {
	var n int64
	err := p.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, query, now)
		n = tag.RowsAffected()
		return err
	})
	return int(n), err
}

type pgLogins struct{ *postgresState }

func (p pgLogins) Put(ctx context.Context, id string, st LoginState, exp time.Time) error {
	h := HashID(id)
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	blob := p.seal.Seal(string(raw), h)
	return p.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO login_states (id, data, exp) VALUES ($1,$2,$3)
			ON CONFLICT (id) DO UPDATE SET data = EXCLUDED.data, exp = EXCLUDED.exp`, h, blob, exp)
		return err
	})
}

func (p pgLogins) Take(ctx context.Context, id string, now time.Time) (LoginState, bool, error) {
	h := HashID(id)
	var st LoginState
	var found bool
	err := p.tx(ctx, func(tx pgx.Tx) error {
		var blob []byte
		var exp time.Time
		err := tx.QueryRow(ctx, `DELETE FROM login_states WHERE id = $1 RETURNING data, exp`, h).Scan(&blob, &exp)
		if errors.Is(err, pgx.ErrNoRows) || !now.Before(exp) {
			return nil
		}
		if err != nil {
			return err
		}
		plain, err := p.seal.Open(blob, h)
		if err != nil {
			return nil
		}
		found = json.Unmarshal([]byte(plain), &st) == nil
		return nil
	})
	return st, found, err
}

func (p pgLogins) Sweep(ctx context.Context, now time.Time) (int, error) {
	return p.sweep(ctx, `DELETE FROM login_states WHERE exp <= $1`, now)
}

type pgLinks struct{ *postgresState }

func (p pgLinks) Bind(ctx context.Context, sub, login string) error {
	login = lower(login)
	return p.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO identity_links (sub, login) VALUES ($1,$2) ON CONFLICT DO NOTHING`, sub, login)
		if err != nil || tag.RowsAffected() == 1 {
			return err
		}
		var cur string
		err = tx.QueryRow(ctx, `SELECT login FROM identity_links WHERE sub = $1`, sub).Scan(&cur)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrLoginTaken
		case err == nil && cur != login:
			return ErrSubjectLinked
		}
		return err
	})
}

func (p pgLinks) Forget(ctx context.Context, sub, login string, dry bool) (int, error) {
	n := 0
	sub, login = strings.TrimSpace(sub), lower(strings.TrimSpace(login))
	err := p.tx(ctx, func(tx pgx.Tx) error {
		if dry {
			return tx.QueryRow(ctx, `SELECT count(*) FROM identity_links WHERE (sub = $1 AND $1 <> '') OR (login = $2 AND $2 <> '')`, sub, login).Scan(&n)
		}
		tag, err := tx.Exec(ctx, `DELETE FROM identity_links WHERE (sub = $1 AND $1 <> '') OR (login = $2 AND $2 <> '')`, sub, login)
		n = int(tag.RowsAffected())
		return err
	})
	return n, err
}

type pgRevocations struct{ *postgresState }

func (p pgRevocations) Revoke(ctx context.Context, subject string, until time.Time) error {
	return p.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO identity_revocations (subject, until) VALUES ($1,$2)
			ON CONFLICT (subject) DO UPDATE SET until = GREATEST(identity_revocations.until, EXCLUDED.until)`, lower(subject), until)
		return err
	})
}

func (p pgRevocations) Clear(ctx context.Context, subject string) error {
	return p.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM identity_revocations WHERE subject = $1`, lower(subject))
		return err
	})
}

func (p pgRevocations) Revoked(ctx context.Context, subjects []string, now time.Time) (bool, error) {
	keys := make([]string, 0, len(subjects))
	for _, s := range subjects {
		if s != "" {
			keys = append(keys, lower(s))
		}
	}
	if len(keys) == 0 {
		return false, nil
	}
	var hit bool
	err := p.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM identity_revocations WHERE subject = ANY($1) AND until > $2)`, keys, now).Scan(&hit)
	})
	return hit, err
}

func (p pgRevocations) Sweep(ctx context.Context, now time.Time) (int, error) {
	return p.sweep(ctx, `DELETE FROM identity_revocations WHERE until <= $1`, now)
}

type pgMCP struct{ *postgresState }

func (p pgMCP) Open(ctx context.Context, s MCPSession, limit int, idle time.Duration) (bool, error) {
	var opened bool
	err := p.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, mcpLockKey); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM mcp_sessions WHERE seen < $1`, s.Seen.Add(-idle)); err != nil {
			return err
		}
		var open int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM mcp_sessions`).Scan(&open); err != nil || open >= limit {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO mcp_sessions (id, owner, client, version, protocol, connected_at, seen) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			HashID(s.ID), s.Owner, s.Client, s.Version, s.Protocol, s.ConnectedAt, s.Seen)
		opened = err == nil
		return err
	})
	return opened, err
}

func (p pgMCP) Touch(ctx context.Context, id, owner string, tools []string, now time.Time, idle time.Duration) (MCPSession, bool, error) {
	h := HashID(id)
	out := MCPSession{ID: id}
	var found bool
	err := p.tx(ctx, func(tx pgx.Tx) error {
		var seen time.Time
		var cur string
		err := tx.QueryRow(ctx, `SELECT owner, seen FROM mcp_sessions WHERE id = $1 FOR UPDATE`, h).Scan(&cur, &seen)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if cur != owner || now.Sub(seen) > idle {
			_, err = tx.Exec(ctx, `DELETE FROM mcp_sessions WHERE id = $1`, h)
			return err
		}
		lastTool, lastCall := "", (*time.Time)(nil)
		if len(tools) > 0 {
			at := now.UTC()
			lastTool, lastCall = tools[len(tools)-1], &at
		}
		err = tx.QueryRow(ctx, `UPDATE mcp_sessions SET seen = $2, calls = calls + $3,
			last_tool = CASE WHEN $4 <> '' THEN $4 ELSE last_tool END, last_call_at = COALESCE($5, last_call_at)
			WHERE id = $1 RETURNING owner, client, version, protocol, connected_at, last_call_at, last_tool, calls, seen`,
			h, now, len(tools), lastTool, lastCall).
			Scan(&out.Owner, &out.Client, &out.Version, &out.Protocol, &out.ConnectedAt, &out.LastCallAt, &out.LastTool, &out.Calls, &out.Seen)
		found = err == nil
		return err
	})
	return out, found, err
}

func (p pgMCP) CloseOwners(ctx context.Context, who model.ActorMatch, dry bool) (int, error) {
	n := 0
	exact, like := who.Exact, who.Like
	if exact == nil {
		exact = []string{}
	}
	if like == nil {
		like = []string{}
	}
	err := p.tx(ctx, func(tx pgx.Tx) error {
		if dry {
			return tx.QueryRow(ctx, `SELECT count(*) FROM mcp_sessions WHERE lower(owner) = ANY($1) OR lower(owner) LIKE ANY($2)`, exact, like).Scan(&n)
		}
		tag, err := tx.Exec(ctx, `DELETE FROM mcp_sessions WHERE lower(owner) = ANY($1) OR lower(owner) LIKE ANY($2)`, exact, like)
		n = int(tag.RowsAffected())
		return err
	})
	return n, err
}

func (p pgMCP) Close(ctx context.Context, id, owner string) (MCPSession, bool, error) {
	out := MCPSession{ID: id}
	var found bool
	err := p.tx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `DELETE FROM mcp_sessions WHERE id = $1 AND owner = $2
			RETURNING owner, client, version, protocol, connected_at, last_call_at, last_tool, calls, seen`, HashID(id), owner).
			Scan(&out.Owner, &out.Client, &out.Version, &out.Protocol, &out.ConnectedAt, &out.LastCallAt, &out.LastTool, &out.Calls, &out.Seen)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		found = err == nil
		return err
	})
	return out, found, err
}

type pgDeliveries struct{ *postgresState }

func (p pgDeliveries) Claim(ctx context.Context, id string, now time.Time) (bool, error) {
	var fresh bool
	err := p.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO webhook_deliveries (id, received_at) VALUES ($1,$2) ON CONFLICT (id) DO NOTHING`, id, now)
		fresh = err == nil && tag.RowsAffected() == 1
		return err
	})
	return fresh, err
}

func (p pgDeliveries) Prune(ctx context.Context, before time.Time) (int, error) {
	return p.sweep(ctx, `DELETE FROM webhook_deliveries WHERE received_at < $1`, before)
}

type pgDevices struct{ *postgresState }

func (p pgDevices) Put(ctx context.Context, handle string, f DeviceFlow, now time.Time) error {
	h := HashID(handle)
	return p.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM device_flows WHERE expires <= $1`, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO device_flows (handle, code_enc, interval_ms, expires, next_at) VALUES ($1,$2,$3,$4,$5)`,
			h, p.seal.Seal(f.Code, h), f.Interval.Milliseconds(), f.Expires, f.Next)
		return err
	})
}

func (p pgDevices) Gate(ctx context.Context, handle string, now time.Time, slowStep time.Duration) (DeviceFlow, DeviceGate, error) {
	h := HashID(handle)
	var out DeviceFlow
	gate := DeviceGone
	err := p.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM device_flows WHERE handle = $1 AND expires <= $2`, h, now); err != nil {
			return err
		}
		var blob []byte
		var ms int64
		err := tx.QueryRow(ctx, `UPDATE device_flows SET next_at = $2 + interval_ms * interval '1 millisecond'
			WHERE handle = $1 AND expires > $2 AND next_at <= $2 RETURNING code_enc, interval_ms, expires, next_at`, h, now).
			Scan(&blob, &ms, &out.Expires, &out.Next)
		if err == nil {
			code, oerr := p.seal.Open(blob, h)
			if oerr != nil {
				return nil
			}
			out.Code, out.Interval, gate = code, time.Duration(ms)*time.Millisecond, DeviceOpen
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		err = tx.QueryRow(ctx, `UPDATE device_flows SET interval_ms = interval_ms + $3, next_at = $2 + (interval_ms + $3) * interval '1 millisecond'
			WHERE handle = $1 AND expires > $2 AND next_at > $2 RETURNING interval_ms, expires, next_at`, h, now, slowStep.Milliseconds()).
			Scan(&ms, &out.Expires, &out.Next)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		out.Interval, gate = time.Duration(ms)*time.Millisecond, DeviceSlow
		return nil
	})
	return out, gate, err
}

func (p pgDevices) Settle(ctx context.Context, handle string, interval time.Duration, now time.Time, done bool) error {
	h := HashID(handle)
	return p.tx(ctx, func(tx pgx.Tx) error {
		if done {
			_, err := tx.Exec(ctx, `DELETE FROM device_flows WHERE handle = $1`, h)
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE device_flows SET interval_ms = $2, next_at = $3 WHERE handle = $1`, h, interval.Milliseconds(), now.Add(interval))
		return err
	})
}

func (p pgDevices) Sweep(ctx context.Context, now time.Time) (int, error) {
	return p.sweep(ctx, `DELETE FROM device_flows WHERE expires <= $1`, now)
}
