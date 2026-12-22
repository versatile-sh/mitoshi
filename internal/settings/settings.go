// Package settings keeps versioned settings documents: bindings, detector thresholds, polling, the dashboard, the CI price table and the per-organization assistant setting.
// An edit inserts the next version and names the version it was made against, so two concurrent edits cannot both win.
package settings

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// GlobalScope is the scope of settings that belong to the whole server; any other scope is a tenant.
const GlobalScope = "_global"

// Keys of the settings documents.
const (
	KeyBindings  = "bindings"
	KeyDetectors = "detectors"
	KeyDashboard = "dashboard"
	KeyPolling   = "polling"
	KeyAI        = "ai"
	KeyCost      = "cost"
	KeyOrgScope  = "org_scope"

	KeyExtensions = "extensions"
	KeySinks      = "sinks"
)

const maxBody = 1 << 20

var (
	// ErrConflict reports an edit made against a version that is no longer current.
	ErrConflict = errors.New("settings: version conflict")
	// ErrUnsupported reports an operation an adapter cannot do, such as history on a file.
	ErrUnsupported = errors.New("settings: not supported by this store")
	// ErrNotFound reports a version that does not exist.
	ErrNotFound = errors.New("settings: version not found")
)

// Record is one stored version of a document.
type Record struct {
	Scope     string
	Key       string
	Version   int
	Body      []byte
	Digest    string
	Actor     string
	CreatedAt time.Time
}

// Write is one edit. Expected is the version the editor saw (0 when none exists); Record, when set, runs before the edit commits and an error from it abandons the edit.
type Write struct {
	Scope    string
	Key      string
	Expected int
	Body     []byte
	Actor    string
	Digest   string
	Record   func(before, after Record) error
}

// Store is the port of versioned settings; memory, file and Postgres adapters implement it.
type Store interface {
	Get(ctx context.Context, scope, key string) (Record, bool, error)
	Put(ctx context.Context, w Write) (Record, error)
	PutAll(ctx context.Context, ws []Write) ([]Record, error)
	History(ctx context.Context, scope, key string, limit int) ([]Record, error)
	Rollback(ctx context.Context, scope, key string, to int, w Write) (Record, error)
	Versions(ctx context.Context, scope string, keys ...string) (map[string]int, error)
}

// Canonical returns body as compact JSON with sorted keys; body must be one JSON object.
func Canonical(body []byte) ([]byte, error) {
	if len(body) > maxBody {
		return nil, fmt.Errorf("settings: body exceeds %d bytes", maxBody)
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil || v == nil {
		return nil, errors.New("settings: body must be one JSON object")
	}
	if dec.More() {
		return nil, errors.New("settings: body must be one JSON object")
	}
	return json.Marshal(v)
}

// Digest is the short fingerprint of a canonical body that audit entries carry.
func Digest(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:8])
}

func prepare(w Write) (Write, error) {
	if w.Scope == "" || w.Key == "" {
		return w, errors.New("settings: scope and key are required")
	}
	body, err := Canonical(w.Body)
	if err != nil {
		return w, err
	}
	w.Body = body
	if w.Digest == "" {
		w.Digest = Digest(body)
	}
	return w, nil
}

type validated struct {
	Store
	check map[string]func(scope string, body []byte) error
}

// WithValidation runs the validator registered for a key before every write, so every adapter accepts exactly what the file path accepts.
func WithValidation(s Store, check map[string]func(scope string, body []byte) error) Store {
	return &validated{Store: s, check: check}
}

func (v *validated) validate(w Write) error {
	body, err := Canonical(w.Body)
	if err != nil {
		return err
	}
	if fn := v.check[w.Key]; fn != nil {
		return fn(w.Scope, body)
	}
	return nil
}

func (v *validated) Put(ctx context.Context, w Write) (Record, error) {
	if err := v.validate(w); err != nil {
		return Record{}, err
	}
	return v.Store.Put(ctx, w)
}

func (v *validated) PutAll(ctx context.Context, ws []Write) ([]Record, error) {
	for _, w := range ws {
		if err := v.validate(w); err != nil {
			return nil, err
		}
	}
	return v.Store.PutAll(ctx, ws)
}

func (v *validated) Rollback(ctx context.Context, scope, key string, to int, w Write) (Record, error) {
	hist, err := v.Store.History(ctx, scope, key, 0)
	if err != nil {
		return Record{}, err
	}
	for _, r := range hist {
		if r.Version == to {
			if err := v.validate(Write{Scope: scope, Key: key, Body: r.Body}); err != nil {
				return Record{}, err
			}
			break
		}
	}
	return v.Store.Rollback(ctx, scope, key, to, w)
}
