package settings

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

type memoryStore struct {
	mu   sync.Mutex
	now  func() time.Time
	docs map[string][]Record
}

func docKey(scope, key string) string { return scope + "\x00" + key }

// NewMemory returns a process-local Store; its history is lost on exit.
func NewMemory(now func() time.Time) Store {
	if now == nil {
		now = time.Now
	}
	return &memoryStore{now: now, docs: map[string][]Record{}}
}

func (m *memoryStore) current(scope, key string) Record {
	h := m.docs[docKey(scope, key)]
	if len(h) == 0 {
		return Record{}
	}
	return h[len(h)-1]
}

func (m *memoryStore) apply(w Write) (Record, error) {
	w, err := prepare(w)
	if err != nil {
		return Record{}, err
	}
	cur := m.current(w.Scope, w.Key)
	if cur.Version != w.Expected {
		return cur, ErrConflict
	}
	next := Record{Scope: w.Scope, Key: w.Key, Version: cur.Version + 1, Body: w.Body, Digest: w.Digest, Actor: w.Actor, CreatedAt: m.now().UTC()}
	if w.Record != nil {
		if err := w.Record(cur, next); err != nil {
			return cur, err
		}
	}
	m.docs[docKey(w.Scope, w.Key)] = append(m.docs[docKey(w.Scope, w.Key)], next)
	return next, nil
}

func (m *memoryStore) Get(_ context.Context, scope, key string) (Record, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.current(scope, key)
	return r, r.Version > 0, nil
}

func (m *memoryStore) Put(_ context.Context, w Write) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.apply(w)
}

func (m *memoryStore) PutAll(_ context.Context, ws []Write) ([]Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	saved := map[string][]Record{}
	for k, v := range m.docs {
		saved[k] = slices.Clone(v)
	}
	out := make([]Record, 0, len(ws))
	for _, w := range ws {
		r, err := m.apply(w)
		if err != nil {
			m.docs = saved
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func (m *memoryStore) History(_ context.Context, scope, key string, limit int) ([]Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h := slices.Clone(m.docs[docKey(scope, key)])
	slices.Reverse(h)
	if limit > 0 && len(h) > limit {
		h = h[:limit]
	}
	return h, nil
}

func (m *memoryStore) Rollback(_ context.Context, scope, key string, to int, w Write) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.docs[docKey(scope, key)] {
		if r.Version == to {
			w.Scope, w.Key, w.Body = scope, key, r.Body
			return m.apply(w)
		}
	}
	return Record{}, ErrNotFound
}

func (m *memoryStore) Versions(_ context.Context, scope string, keys ...string) (map[string]int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]int, len(keys))
	for _, k := range keys {
		out[k] = m.current(scope, k).Version
	}
	return out, nil
}

var errMismatch = errors.New("settings: writes of one batch must share a scope")
