package settings

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

const (
	systemScope     = "_system"
	uniqueViolation = "23505"
)

type postgresStore struct {
	db *pg.Pool
}

// NewPostgres returns a Store on the settings_versions table; a global scope runs as the system tenant and any other scope as that tenant.
func NewPostgres(db *pg.Pool) Store { return &postgresStore{db: db} }

func tenantOf(scope string) string {
	if scope == GlobalScope {
		return systemScope
	}
	return scope
}

func (p *postgresStore) tx(ctx context.Context, scope string, fn func(tx pgx.Tx) error) error {
	err := p.db.InTx(ctx, tenantOf(scope), fn)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return ErrConflict
	}
	return err
}

func latest(ctx context.Context, tx pgx.Tx, scope, key string) (Record, error) {
	r := Record{Scope: scope, Key: key}
	err := tx.QueryRow(ctx, `SELECT version, body, digest, actor, created_at FROM settings_versions
		WHERE scope = $1 AND key = $2 ORDER BY version DESC LIMIT 1`, scope, key).Scan(&r.Version, &r.Body, &r.Digest, &r.Actor, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{Scope: scope, Key: key}, nil
	}
	return r, err
}

func insert(ctx context.Context, tx pgx.Tx, w Write) (Record, error) {
	w, err := prepare(w)
	if err != nil {
		return Record{}, err
	}
	cur, err := latest(ctx, tx, w.Scope, w.Key)
	if err != nil {
		return Record{}, err
	}
	if cur.Version != w.Expected {
		return cur, ErrConflict
	}
	next := Record{Scope: w.Scope, Key: w.Key, Version: cur.Version + 1, Body: w.Body, Digest: w.Digest, Actor: w.Actor}
	if w.Record != nil {
		if err := w.Record(cur, next); err != nil {
			return cur, err
		}
	}
	err = tx.QueryRow(ctx, `INSERT INTO settings_versions (scope, key, version, body, digest, actor) VALUES ($1,$2,$3,$4,$5,$6) RETURNING created_at`,
		next.Scope, next.Key, next.Version, next.Body, next.Digest, next.Actor).Scan(&next.CreatedAt)
	return next, err
}

func (p *postgresStore) Get(ctx context.Context, scope, key string) (Record, bool, error) {
	var r Record
	err := p.tx(ctx, scope, func(tx pgx.Tx) (err error) {
		r, err = latest(ctx, tx, scope, key)
		return err
	})
	return r, r.Version > 0, err
}

func (p *postgresStore) Put(ctx context.Context, w Write) (Record, error) {
	var out Record
	err := p.tx(ctx, w.Scope, func(tx pgx.Tx) (err error) {
		out, err = insert(ctx, tx, w)
		return err
	})
	if err != nil {
		return out, err
	}
	return out, nil
}

func (p *postgresStore) PutAll(ctx context.Context, ws []Write) ([]Record, error) {
	if len(ws) == 0 {
		return nil, nil
	}
	for _, w := range ws[1:] {
		if w.Scope != ws[0].Scope {
			return nil, errMismatch
		}
	}
	out := make([]Record, 0, len(ws))
	err := p.tx(ctx, ws[0].Scope, func(tx pgx.Tx) error {
		out = out[:0]
		for _, w := range ws {
			r, err := insert(ctx, tx, w)
			if err != nil {
				return err
			}
			out = append(out, r)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (p *postgresStore) History(ctx context.Context, scope, key string, limit int) ([]Record, error) {
	if limit <= 0 {
		limit = 1000
	}
	var out []Record
	err := p.tx(ctx, scope, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT version, body, digest, actor, created_at FROM settings_versions
			WHERE scope = $1 AND key = $2 ORDER BY version DESC LIMIT $3`, scope, key, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			r := Record{Scope: scope, Key: key}
			if err := rows.Scan(&r.Version, &r.Body, &r.Digest, &r.Actor, &r.CreatedAt); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (p *postgresStore) Rollback(ctx context.Context, scope, key string, to int, w Write) (Record, error) {
	var out Record
	err := p.tx(ctx, scope, func(tx pgx.Tx) error {
		var body []byte
		err := tx.QueryRow(ctx, `SELECT body FROM settings_versions WHERE scope = $1 AND key = $2 AND version = $3`, scope, key, to).Scan(&body)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		w.Scope, w.Key, w.Body = scope, key, body
		out, err = insert(ctx, tx, w)
		return err
	})
	return out, err
}

func (p *postgresStore) Versions(ctx context.Context, scope string, keys ...string) (map[string]int, error) {
	out := make(map[string]int, len(keys))
	for _, k := range keys {
		out[k] = 0
	}
	err := p.tx(ctx, scope, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT key, max(version) FROM settings_versions WHERE scope = $1 AND key = ANY($2) GROUP BY key`, scope, keys)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k string
			var v int
			if err := rows.Scan(&k, &v); err != nil {
				return err
			}
			out[k] = v
		}
		return rows.Err()
	})
	return out, err
}
