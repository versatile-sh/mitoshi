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
	tokensDir     = ".tokens"
	tokensFile    = "tokens.json"
	maxTokenField = 512
	maxTokenList  = 100
)

// ErrInvalidToken reports a token or service account record the store refuses to keep.
var ErrInvalidToken = errors.New("store: invalid token record")

var (
	_ model.TokenStore = (*memory)(nil)
	_ model.TokenStore = (*fileStore)(nil)
	_ model.TokenStore = (*postgres)(nil)
)

func validToken(t model.APIToken) error {
	switch {
	case t.ID == "", len(t.ID) > maxTokenField, len(t.Hash) != 64, t.Name == "", len(t.Name) > maxTokenField:
		return ErrInvalidToken
	case t.Owner == "", len(t.Owner) > maxTokenField, t.CreatedBy == "", len(t.CreatedBy) > maxTokenField:
		return ErrInvalidToken
	case t.OwnerKind != model.OwnerUser && t.OwnerKind != model.OwnerService:
		return ErrInvalidToken
	case len(t.Scopes) == 0, len(t.Scopes) > maxTokenList, len(t.Repos) > maxTokenList, len(t.Hint) > maxTokenField:
		return ErrInvalidToken
	case t.ExpiresAt.IsZero(), !t.ExpiresAt.After(t.CreatedAt):
		return ErrInvalidToken
	}
	return nil
}

func validAccount(sa model.ServiceAccount) error {
	switch {
	case sa.Name == "", len(sa.Name) > maxTokenField, sa.Role == "", len(sa.Role) > maxTokenField:
		return ErrInvalidToken
	case len(sa.Description) > maxTokenField, sa.CreatedBy == "", len(sa.Repos) > maxTokenList:
		return ErrInvalidToken
	}
	return nil
}

type tokenBook struct {
	tokens   map[string]model.APIToken
	hashes   map[string]string
	accounts map[string]model.ServiceAccount
}

type tokenDoc struct {
	Tokens   []model.APIToken       `json:"tokens"`
	Accounts []model.ServiceAccount `json:"accounts"`
}

func newTokenBook() *tokenBook {
	return &tokenBook{tokens: map[string]model.APIToken{}, hashes: map[string]string{}, accounts: map[string]model.ServiceAccount{}}
}

func tokenBookOf(doc tokenDoc) *tokenBook {
	b := newTokenBook()
	for _, t := range doc.Tokens {
		b.tokens[t.ID] = t
		b.hashes[t.Hash] = t.ID
	}
	for _, a := range doc.Accounts {
		b.accounts[a.Name] = a
	}
	return b
}

func (b *tokenBook) doc() tokenDoc {
	d := tokenDoc{Tokens: make([]model.APIToken, 0, len(b.tokens)), Accounts: make([]model.ServiceAccount, 0, len(b.accounts))}
	for _, t := range b.tokens {
		d.Tokens = append(d.Tokens, cloneToken(t))
	}
	for _, a := range b.accounts {
		d.Accounts = append(d.Accounts, cloneAccount(a))
	}
	slices.SortFunc(d.Tokens, func(x, y model.APIToken) int { return strings.Compare(x.ID, y.ID) })
	slices.SortFunc(d.Accounts, func(x, y model.ServiceAccount) int { return strings.Compare(x.Name, y.Name) })
	return d
}

func cloneToken(t model.APIToken) model.APIToken {
	t.Scopes = slices.Clone(t.Scopes)
	t.Repos = slices.Clone(t.Repos)
	t.LastUsedAt = cloneTime(t.LastUsedAt)
	t.RevokedAt = cloneTime(t.RevokedAt)
	return t
}

func cloneAccount(a model.ServiceAccount) model.ServiceAccount {
	a.Repos = slices.Clone(a.Repos)
	return a
}

func cloneTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	c := *t
	return &c
}

func (b *tokenBook) put(t model.APIToken) error {
	if err := validToken(t); err != nil {
		return err
	}
	if _, dup := b.tokens[t.ID]; dup {
		return ErrInvalidToken
	}
	if _, dup := b.hashes[t.Hash]; dup {
		return ErrInvalidToken
	}
	active := 0
	for _, o := range b.tokens {
		if o.OwnerKind == t.OwnerKind && o.Owner == t.Owner && o.Active(t.CreatedAt) {
			active++
		}
	}
	if active >= model.MaxTokensPerOwner {
		return model.ErrTokenLimit
	}
	b.tokens[t.ID] = cloneToken(t)
	b.hashes[t.Hash] = t.ID
	return nil
}

func (b *tokenBook) get(id string) (model.APIToken, bool) {
	t, ok := b.tokens[id]
	return cloneToken(t), ok
}

func (b *tokenBook) byHash(hash string) (model.APIToken, bool) {
	id, ok := b.hashes[hash]
	if !ok {
		return model.APIToken{}, false
	}
	return b.get(id)
}

func (b *tokenBook) list(owner model.TokenOwner) []model.APIToken {
	out := []model.APIToken{}
	for _, t := range b.tokens {
		if owner.Kind == "" || (t.OwnerKind == owner.Kind && t.Owner == owner.Name) {
			out = append(out, cloneToken(t))
		}
	}
	slices.SortFunc(out, func(x, y model.APIToken) int {
		if c := y.CreatedAt.Compare(x.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(x.ID, y.ID)
	})
	return out
}

func (b *tokenBook) revoke(id string, at time.Time) (model.APIToken, bool, bool) {
	t, ok := b.tokens[id]
	if !ok {
		return model.APIToken{}, false, false
	}
	changed := t.RevokedAt == nil
	if changed {
		t.RevokedAt = &at
		b.tokens[id] = t
	}
	return cloneToken(t), true, changed
}

func (b *tokenBook) revokeOf(owner model.TokenOwner, at time.Time) []model.APIToken {
	var out []model.APIToken
	for id, t := range b.tokens {
		if t.OwnerKind == owner.Kind && t.Owner == owner.Name && t.RevokedAt == nil {
			t.RevokedAt = &at
			b.tokens[id] = t
			out = append(out, cloneToken(t))
		}
	}
	return out
}

func (b *tokenBook) touch(id string, at time.Time, every time.Duration) bool {
	t, ok := b.tokens[id]
	if !ok || (t.LastUsedAt != nil && at.Sub(*t.LastUsedAt) < every) {
		return false
	}
	t.LastUsedAt = &at
	b.tokens[id] = t
	return true
}

func (b *tokenBook) putAccount(sa model.ServiceAccount) (bool, error) {
	if err := validAccount(sa); err != nil {
		return false, err
	}
	old, exists := b.accounts[sa.Name]
	if !exists && len(b.accounts) >= model.MaxServiceAccounts {
		return false, model.ErrServiceAccountLimit
	}
	if exists {
		sa.CreatedAt, sa.CreatedBy = old.CreatedAt, old.CreatedBy
	}
	b.accounts[sa.Name] = cloneAccount(sa)
	return !exists, nil
}

func (b *tokenBook) deleteAccount(name string, at time.Time) bool {
	if _, ok := b.accounts[name]; !ok {
		return false
	}
	delete(b.accounts, name)
	for id, t := range b.tokens {
		if t.OwnerKind == model.OwnerService && t.Owner == name && t.RevokedAt == nil {
			t.RevokedAt = &at
			b.tokens[id] = t
		}
	}
	return true
}

func (b *tokenBook) accountList() []model.ServiceAccount {
	return b.doc().Accounts
}

func (m *memory) tokenBook() *tokenBook {
	if m.tokens == nil {
		m.tokens = newTokenBook()
	}
	return m.tokens
}

func (m *memory) PutToken(_ context.Context, t model.APIToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tokenBook().put(t)
}

func (m *memory) GetToken(_ context.Context, id string) (model.APIToken, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.tokens == nil {
		return model.APIToken{}, false, nil
	}
	t, ok := m.tokens.get(id)
	return t, ok, nil
}

func (m *memory) TokenByHash(_ context.Context, hash string) (model.APIToken, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.tokens == nil {
		return model.APIToken{}, false, nil
	}
	t, ok := m.tokens.byHash(hash)
	return t, ok, nil
}

func (m *memory) ListTokens(_ context.Context, owner model.TokenOwner) ([]model.APIToken, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.tokens == nil {
		return []model.APIToken{}, nil
	}
	return m.tokens.list(owner), nil
}

func (m *memory) RevokeToken(_ context.Context, id string, at time.Time) (model.APIToken, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok, _ := m.tokenBook().revoke(id, at)
	return t, ok, nil
}

func (m *memory) RevokeTokensOf(_ context.Context, owner model.TokenOwner, at time.Time) ([]model.APIToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tokenBook().revokeOf(owner, at), nil
}

func (m *memory) TouchToken(_ context.Context, id string, at time.Time, every time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tokenBook().touch(id, at, every), nil
}

func (m *memory) PutServiceAccount(_ context.Context, sa model.ServiceAccount) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tokenBook().putAccount(sa)
}

func (m *memory) GetServiceAccount(_ context.Context, name string) (model.ServiceAccount, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.tokens == nil {
		return model.ServiceAccount{}, false, nil
	}
	sa, ok := m.tokens.accounts[name]
	return cloneAccount(sa), ok, nil
}

func (m *memory) ListServiceAccounts(_ context.Context) ([]model.ServiceAccount, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.tokens == nil {
		return []model.ServiceAccount{}, nil
	}
	return m.tokens.accountList(), nil
}

func (m *memory) DeleteServiceAccount(_ context.Context, name string, at time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tokenBook().deleteAccount(name, at), nil
}

func (f *fileStore) tokenPath() (string, error) {
	return f.contained(filepath.Join(f.dir, tokensDir, tokensFile))
}

func (f *fileStore) loadTokens() (*tokenBook, error) {
	if f.tokens != nil {
		return f.tokens, nil
	}
	path, err := f.tokenPath()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		f.tokens = newTokenBook()
		return f.tokens, nil
	}
	if err != nil {
		return nil, err
	}
	var doc tokenDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	f.tokens = tokenBookOf(doc)
	return f.tokens, nil
}

func (f *fileStore) saveTokens(b *tokenBook) error {
	path, err := f.tokenPath()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(b.doc())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeAtomic(path, [][]byte{raw})
}

func (f *fileStore) mutateTokens(fn func(b *tokenBook) (changed bool, err error)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, err := f.loadTokens()
	if err != nil {
		return err
	}
	snapshot := tokenBookOf(b.doc())
	changed, err := fn(b)
	if err != nil {
		f.tokens = snapshot
		return err
	}
	if !changed {
		return nil
	}
	if err := f.saveTokens(b); err != nil {
		f.tokens = snapshot
		return err
	}
	return nil
}

func (f *fileStore) readTokens(fn func(b *tokenBook)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, err := f.loadTokens()
	if err != nil {
		return err
	}
	fn(b)
	return nil
}

func (f *fileStore) PutToken(_ context.Context, t model.APIToken) error {
	return f.mutateTokens(func(b *tokenBook) (bool, error) { return true, b.put(t) })
}

func (f *fileStore) GetToken(_ context.Context, id string) (t model.APIToken, ok bool, err error) {
	err = f.readTokens(func(b *tokenBook) { t, ok = b.get(id) })
	return
}

func (f *fileStore) TokenByHash(_ context.Context, hash string) (t model.APIToken, ok bool, err error) {
	err = f.readTokens(func(b *tokenBook) { t, ok = b.byHash(hash) })
	return
}

func (f *fileStore) ListTokens(_ context.Context, owner model.TokenOwner) (out []model.APIToken, err error) {
	err = f.readTokens(func(b *tokenBook) { out = b.list(owner) })
	return
}

func (f *fileStore) RevokeToken(_ context.Context, id string, at time.Time) (t model.APIToken, found bool, err error) {
	err = f.mutateTokens(func(b *tokenBook) (bool, error) {
		var changed bool
		t, found, changed = b.revoke(id, at)
		return changed, nil
	})
	return
}

func (f *fileStore) RevokeTokensOf(_ context.Context, owner model.TokenOwner, at time.Time) (out []model.APIToken, err error) {
	err = f.mutateTokens(func(b *tokenBook) (bool, error) {
		out = b.revokeOf(owner, at)
		return len(out) > 0, nil
	})
	return
}

func (f *fileStore) TouchToken(_ context.Context, id string, at time.Time, every time.Duration) (touched bool, err error) {
	err = f.mutateTokens(func(b *tokenBook) (bool, error) {
		touched = b.touch(id, at, every)
		return touched, nil
	})
	return
}

func (f *fileStore) PutServiceAccount(_ context.Context, sa model.ServiceAccount) (created bool, err error) {
	err = f.mutateTokens(func(b *tokenBook) (bool, error) {
		var perr error
		created, perr = b.putAccount(sa)
		return perr == nil, perr
	})
	return
}

func (f *fileStore) GetServiceAccount(_ context.Context, name string) (sa model.ServiceAccount, ok bool, err error) {
	err = f.readTokens(func(b *tokenBook) {
		sa, ok = b.accounts[name]
		sa = cloneAccount(sa)
	})
	return
}

func (f *fileStore) ListServiceAccounts(_ context.Context) (out []model.ServiceAccount, err error) {
	err = f.readTokens(func(b *tokenBook) { out = b.accountList() })
	return
}

func (f *fileStore) DeleteServiceAccount(_ context.Context, name string, at time.Time) (removed bool, err error) {
	err = f.mutateTokens(func(b *tokenBook) (bool, error) {
		removed = b.deleteAccount(name, at)
		return removed, nil
	})
	return
}

const tokenColumns = `id, hash, name, owner_kind, owner, scopes, repos, hint, created_by, created_at, expires_at, last_used_at, revoked_at`

func scanToken(row pgx.Row) (model.APIToken, error) {
	var t model.APIToken
	err := row.Scan(&t.ID, &t.Hash, &t.Name, &t.OwnerKind, &t.Owner, &t.Scopes, &t.Repos, &t.Hint, &t.CreatedBy, &t.CreatedAt, &t.ExpiresAt, &t.LastUsedAt, &t.RevokedAt)
	if len(t.Repos) == 0 {
		t.Repos = nil
	}
	return t, err
}

func (p *postgres) tokenTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	return p.withTenant(ctx, systemTenant, fn)
}

func (p *postgres) PutToken(ctx context.Context, t model.APIToken) error {
	if err := validToken(t); err != nil {
		return err
	}
	if t.Repos == nil {
		t.Repos = []string{}
	}
	return p.tokenTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO api_tokens (`+tokenColumns+`)
			SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,NULL,NULL
			WHERE (SELECT count(*) FROM api_tokens WHERE owner_kind = $4 AND owner = $5 AND revoked_at IS NULL AND expires_at > $10) < $12`,
			t.ID, t.Hash, t.Name, t.OwnerKind, t.Owner, t.Scopes, t.Repos, t.Hint, t.CreatedBy, t.CreatedAt, t.ExpiresAt, model.MaxTokensPerOwner)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return model.ErrTokenLimit
		}
		return nil
	})
}

func (p *postgres) oneToken(ctx context.Context, where string, arg any) (model.APIToken, bool, error) {
	var t model.APIToken
	err := p.tokenTx(ctx, func(tx pgx.Tx) (err error) {
		t, err = scanToken(tx.QueryRow(ctx, `SELECT `+tokenColumns+` FROM api_tokens WHERE `+where+` = $1`, arg))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.APIToken{}, false, nil
	}
	return t, err == nil, err
}

func (p *postgres) GetToken(ctx context.Context, id string) (model.APIToken, bool, error) {
	return p.oneToken(ctx, "id", id)
}

func (p *postgres) TokenByHash(ctx context.Context, hash string) (model.APIToken, bool, error) {
	return p.oneToken(ctx, "hash", hash)
}

func (p *postgres) ListTokens(ctx context.Context, owner model.TokenOwner) ([]model.APIToken, error) {
	out := []model.APIToken{}
	err := p.tokenTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+tokenColumns+` FROM api_tokens
			WHERE $1 = '' OR (owner_kind = $1 AND owner = $2) ORDER BY created_at DESC, id`, owner.Kind, owner.Name)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			t, err := scanToken(rows)
			if err != nil {
				return err
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}

func (p *postgres) RevokeToken(ctx context.Context, id string, at time.Time) (model.APIToken, bool, error) {
	var t model.APIToken
	err := p.tokenTx(ctx, func(tx pgx.Tx) (err error) {
		t, err = scanToken(tx.QueryRow(ctx, `UPDATE api_tokens SET revoked_at = COALESCE(revoked_at, $2) WHERE id = $1 RETURNING `+tokenColumns, id, at))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.APIToken{}, false, nil
	}
	return t, err == nil, err
}

func (p *postgres) RevokeTokensOf(ctx context.Context, owner model.TokenOwner, at time.Time) ([]model.APIToken, error) {
	var out []model.APIToken
	err := p.tokenTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `UPDATE api_tokens SET revoked_at = $3 WHERE owner_kind = $1 AND owner = $2 AND revoked_at IS NULL RETURNING `+tokenColumns, owner.Kind, owner.Name, at)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			t, err := scanToken(rows)
			if err != nil {
				return err
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}

func (p *postgres) TouchToken(ctx context.Context, id string, at time.Time, every time.Duration) (bool, error) {
	var touched bool
	err := p.tokenTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE api_tokens SET last_used_at = $2
			WHERE id = $1 AND (last_used_at IS NULL OR last_used_at <= $3)`, id, at, at.Add(-every))
		touched = err == nil && tag.RowsAffected() == 1
		return err
	})
	return touched, err
}

func (p *postgres) PutServiceAccount(ctx context.Context, sa model.ServiceAccount) (bool, error) {
	if err := validAccount(sa); err != nil {
		return false, err
	}
	if sa.Repos == nil {
		sa.Repos = []string{}
	}
	var created bool
	err := p.tokenTx(ctx, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM service_accounts WHERE name = $1)`, sa.Name).Scan(&exists); err != nil {
			return err
		}
		if exists {
			_, err := tx.Exec(ctx, `UPDATE service_accounts SET description = $2, role = $3, repos = $4 WHERE name = $1`, sa.Name, sa.Description, sa.Role, sa.Repos)
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO service_accounts (name, description, role, repos, created_by, created_at)
			SELECT $1,$2,$3,$4,$5,$6 WHERE (SELECT count(*) FROM service_accounts) < $7`,
			sa.Name, sa.Description, sa.Role, sa.Repos, sa.CreatedBy, sa.CreatedAt, model.MaxServiceAccounts)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return model.ErrServiceAccountLimit
		}
		created = true
		return nil
	})
	return created, err
}

func scanAccount(row pgx.Row) (model.ServiceAccount, error) {
	var sa model.ServiceAccount
	err := row.Scan(&sa.Name, &sa.Description, &sa.Role, &sa.Repos, &sa.CreatedBy, &sa.CreatedAt)
	if len(sa.Repos) == 0 {
		sa.Repos = nil
	}
	return sa, err
}

func (p *postgres) GetServiceAccount(ctx context.Context, name string) (model.ServiceAccount, bool, error) {
	var sa model.ServiceAccount
	err := p.tokenTx(ctx, func(tx pgx.Tx) (err error) {
		sa, err = scanAccount(tx.QueryRow(ctx, `SELECT name, description, role, repos, created_by, created_at FROM service_accounts WHERE name = $1`, name))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ServiceAccount{}, false, nil
	}
	return sa, err == nil, err
}

func (p *postgres) ListServiceAccounts(ctx context.Context) ([]model.ServiceAccount, error) {
	out := []model.ServiceAccount{}
	err := p.tokenTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT name, description, role, repos, created_by, created_at FROM service_accounts ORDER BY name`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			sa, err := scanAccount(rows)
			if err != nil {
				return err
			}
			out = append(out, sa)
		}
		return rows.Err()
	})
	return out, err
}

func (p *postgres) DeleteServiceAccount(ctx context.Context, name string, at time.Time) (bool, error) {
	var removed bool
	err := p.tokenTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM service_accounts WHERE name = $1`, name)
		if err != nil || tag.RowsAffected() != 1 {
			return err
		}
		removed = true
		_, err = tx.Exec(ctx, `UPDATE api_tokens SET revoked_at = $2 WHERE owner_kind = 'service' AND owner = $1 AND revoked_at IS NULL`, name, at)
		return err
	})
	return removed, err
}
