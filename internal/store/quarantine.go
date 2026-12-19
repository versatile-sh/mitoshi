package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	quarantineFile   = "quarantine.json"
	maxQuarantineKey = 512
	maxQuarantined   = 1000
)

// ErrInvalidQuarantine reports a quarantine entry the store refuses to keep.
var ErrInvalidQuarantine = errors.New("store: invalid quarantine entry")

var (
	_ model.QuarantineStore = (*memory)(nil)
	_ model.QuarantineStore = (*fileStore)(nil)
	_ model.QuarantineStore = (*postgres)(nil)
)

func quarantineRepo(ctx context.Context, repo string) (string, error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return "", err
	}
	owner, name, err := splitRepo(repo)
	if err != nil {
		return "", err
	}
	return owner + "/" + strings.ToLower(name), nil
}

func validQuarantine(e model.QuarantineEntry) error {
	switch {
	case e.Suite == "" && e.Name == "", e.Name == "":
		return ErrInvalidQuarantine
	case len(e.Suite) > maxQuarantineKey, len(e.Name) > maxQuarantineKey, len(e.File) > maxQuarantineKey:
		return ErrInvalidQuarantine
	case len(e.Reason) > model.MaxQuarantineReason, e.Actor == "", len(e.Actor) > maxQuarantineKey:
		return ErrInvalidQuarantine
	}
	return nil
}

func sortQuarantine(es []model.QuarantineEntry) {
	slices.SortFunc(es, func(a, b model.QuarantineEntry) int { return strings.Compare(a.Key(), b.Key()) })
}

func addQuarantine(es []model.QuarantineEntry, e model.QuarantineEntry) ([]model.QuarantineEntry, bool, error) {
	for _, have := range es {
		if have.Key() == e.Key() {
			return es, false, nil
		}
	}
	if len(es) >= maxQuarantined {
		return es, false, ErrInvalidQuarantine
	}
	es = append(es, e)
	sortQuarantine(es)
	return es, true, nil
}

func dropQuarantine(es []model.QuarantineEntry, suite, name string) ([]model.QuarantineEntry, bool) {
	key := suite + "\x00" + name
	n := len(es)
	es = slices.DeleteFunc(es, func(e model.QuarantineEntry) bool { return e.Key() == key })
	return es, len(es) != n
}

func (m *memory) ListQuarantine(ctx context.Context, repo string) ([]model.QuarantineEntry, error) {
	key, err := quarantineRepo(ctx, repo)
	if err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]model.QuarantineEntry{}, m.quarantine[key]...), nil
}

func (m *memory) PutQuarantine(ctx context.Context, e model.QuarantineEntry) (bool, error) {
	key, err := quarantineRepo(ctx, e.Repo)
	if err != nil {
		return false, err
	}
	if err := validQuarantine(e); err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.quarantine == nil {
		m.quarantine = map[string][]model.QuarantineEntry{}
	}
	next, added, err := addQuarantine(m.quarantine[key], e)
	if err != nil {
		return false, err
	}
	m.quarantine[key] = next
	return added, nil
}

func (m *memory) DeleteQuarantine(ctx context.Context, repo, suite, name string) (bool, error) {
	key, err := quarantineRepo(ctx, repo)
	if err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	next, removed := dropQuarantine(m.quarantine[key], suite, name)
	m.quarantine[key] = next
	return removed, nil
}

func (f *fileStore) quarantinePath(repo string) (string, error) {
	d, err := f.repoDir(repo)
	if err != nil {
		return "", err
	}
	return f.contained(filepath.Join(d, quarantineFile))
}

func (f *fileStore) readQuarantine(path string) ([]model.QuarantineEntry, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var es []model.QuarantineEntry
	if err := json.Unmarshal(raw, &es); err != nil {
		return nil, err
	}
	return es, nil
}

func (f *fileStore) writeQuarantine(path string, es []model.QuarantineEntry) error {
	if len(es) == 0 {
		return writeAtomic(path, nil)
	}
	raw, err := json.Marshal(es)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}
	return writeAtomic(path, [][]byte{raw})
}

func (f *fileStore) ListQuarantine(ctx context.Context, repo string) ([]model.QuarantineEntry, error) {
	if _, err := quarantineRepo(ctx, repo); err != nil {
		return nil, err
	}
	path, err := f.quarantinePath(repo)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	es, err := f.readQuarantine(path)
	return append([]model.QuarantineEntry{}, es...), err
}

func (f *fileStore) PutQuarantine(ctx context.Context, e model.QuarantineEntry) (bool, error) {
	if _, err := quarantineRepo(ctx, e.Repo); err != nil {
		return false, err
	}
	if err := validQuarantine(e); err != nil {
		return false, err
	}
	path, err := f.quarantinePath(e.Repo)
	if err != nil {
		return false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	es, err := f.readQuarantine(path)
	if err != nil {
		return false, err
	}
	next, added, err := addQuarantine(es, e)
	if err != nil || !added {
		return false, err
	}
	return true, f.writeQuarantine(path, next)
}

func (f *fileStore) DeleteQuarantine(ctx context.Context, repo, suite, name string) (bool, error) {
	if _, err := quarantineRepo(ctx, repo); err != nil {
		return false, err
	}
	path, err := f.quarantinePath(repo)
	if err != nil {
		return false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	es, err := f.readQuarantine(path)
	if err != nil {
		return false, err
	}
	next, removed := dropQuarantine(es, suite, name)
	if !removed {
		return false, nil
	}
	return true, f.writeQuarantine(path, next)
}

func (p *postgres) ListQuarantine(ctx context.Context, repo string) ([]model.QuarantineEntry, error) {
	key, err := quarantineRepo(ctx, repo)
	if err != nil {
		return nil, err
	}
	tenant, _, _ := strings.Cut(key, "/")
	out := []model.QuarantineEntry{}
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT suite, name, file, reason, actor, created_at FROM test_quarantine
			WHERE repo = $1 ORDER BY suite, name`, key)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			e := model.QuarantineEntry{Repo: key}
			if err := rows.Scan(&e.Suite, &e.Name, &e.File, &e.Reason, &e.Actor, &e.At); err != nil {
				return err
			}
			out = append(out, e)
		}
		return rows.Err()
	})
	return out, err
}

func (p *postgres) PutQuarantine(ctx context.Context, e model.QuarantineEntry) (bool, error) {
	key, err := quarantineRepo(ctx, e.Repo)
	if err != nil {
		return false, err
	}
	if err := validQuarantine(e); err != nil {
		return false, err
	}
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	tenant, _, _ := strings.Cut(key, "/")
	var added bool
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO test_quarantine (tenant, repo, suite, name, file, reason, actor, created_at)
			SELECT $1,$2,$3,$4,$5,$6,$7,$8 WHERE (SELECT count(*) FROM test_quarantine WHERE repo = $2) < $9
			ON CONFLICT (repo, suite, name) DO NOTHING`,
			tenant, key, e.Suite, e.Name, e.File, e.Reason, e.Actor, e.At, maxQuarantined)
		added = err == nil && tag.RowsAffected() == 1
		return err
	})
	return added, err
}

func (p *postgres) DeleteQuarantine(ctx context.Context, repo, suite, name string) (bool, error) {
	key, err := quarantineRepo(ctx, repo)
	if err != nil {
		return false, err
	}
	tenant, _, _ := strings.Cut(key, "/")
	var removed bool
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM test_quarantine WHERE repo = $1 AND suite = $2 AND name = $3`, key, suite, name)
		removed = err == nil && tag.RowsAffected() == 1
		return err
	})
	return removed, err
}
