package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxUserLen     = 512
	preferencesDir = ".preferences"
)

var (
	// ErrInvalidUser reports a user identity the store refuses to key a document by.
	ErrInvalidUser = errors.New("store: invalid user")
	// ErrInvalidPreferences reports a preferences document that is not a JSON object within the size cap.
	ErrInvalidPreferences = errors.New("store: invalid preferences document")
)

// Preferences keeps one personal document per user; every implementation provides it and no call can reach another user's document.
type Preferences interface {
	GetPreferences(ctx context.Context, user string) ([]byte, bool, error)
	PutPreferences(ctx context.Context, user string, doc []byte) error
}

// UserKey is the opaque key a user's document is stored under: the SHA-256 of the identity, never the identity itself.
func UserKey(user string) (string, error) {
	if user == "" || len(user) > maxUserLen {
		return "", ErrInvalidUser
	}
	sum := sha256.Sum256([]byte(user))
	return hex.EncodeToString(sum[:]), nil
}

func validPreferences(doc []byte) error {
	var probe map[string]json.RawMessage
	if len(doc) == 0 || len(doc) > model.MaxPreferencesBytes || json.Unmarshal(doc, &probe) != nil || probe == nil {
		return ErrInvalidPreferences
	}
	return nil
}

func (m *memory) GetPreferences(_ context.Context, user string) ([]byte, bool, error) {
	key, err := UserKey(user)
	if err != nil {
		return nil, false, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	doc, ok := m.prefs[key]
	return append([]byte(nil), doc...), ok, nil
}

func (m *memory) PutPreferences(_ context.Context, user string, doc []byte) error {
	key, err := UserKey(user)
	if err != nil {
		return err
	}
	if err := validPreferences(doc); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.prefs == nil {
		m.prefs = map[string][]byte{}
	}
	m.prefs[key] = append([]byte(nil), doc...)
	return nil
}

func (f *fileStore) preferencesPath(user string) (string, error) {
	key, err := UserKey(user)
	if err != nil {
		return "", err
	}
	return f.contained(filepath.Join(f.dir, preferencesDir, key+".json"))
}

func (f *fileStore) GetPreferences(_ context.Context, user string) ([]byte, bool, error) {
	path, err := f.preferencesPath(user)
	if err != nil {
		return nil, false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	doc, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return bytes.TrimSuffix(doc, []byte("\n")), true, nil
}

func (f *fileStore) PutPreferences(_ context.Context, user string, doc []byte) error {
	path, err := f.preferencesPath(user)
	if err != nil {
		return err
	}
	if err := validPreferences(doc); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}
	return writeAtomic(path, [][]byte{doc})
}

func (p *postgres) withUser(ctx context.Context, key string, fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.user', $1, true)", key); err != nil {
			return err
		}
		return fn(tx)
	})
}

func (p *postgres) GetPreferences(ctx context.Context, user string) ([]byte, bool, error) {
	key, err := UserKey(user)
	if err != nil {
		return nil, false, err
	}
	var doc []byte
	err = p.withUser(ctx, key, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT data FROM user_preferences WHERE user_key = $1", key).Scan(&doc)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return doc, true, nil
}

func (p *postgres) PutPreferences(ctx context.Context, user string, doc []byte) error {
	key, err := UserKey(user)
	if err != nil {
		return err
	}
	if err := validPreferences(doc); err != nil {
		return err
	}
	return p.withUser(ctx, key, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO user_preferences (user_key, data, updated_at) VALUES ($1, $2, now())
			ON CONFLICT (user_key) DO UPDATE SET data = EXCLUDED.data, updated_at = EXCLUDED.updated_at`, key, doc)
		return err
	})
}
