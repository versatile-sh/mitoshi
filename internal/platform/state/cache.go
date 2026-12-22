package state

import (
	"context"
	"sync"
	"time"
)

// SessionCacheTTL is the longest a replica serves a session from memory; a revocation applies everywhere within this bound even when its notification is lost.
const SessionCacheTTL = 5 * time.Second

type cachedEntry struct {
	s     Session
	until time.Time
}

type cachedSessions struct {
	Sessions
	notify Notifier
	ttl    time.Duration
	now    func() time.Time

	mu   sync.Mutex
	rows map[string]cachedEntry
}

// NewCachedSessions serves hits from memory for ttl and drops entries when a replica publishes a change on TopicSession.
func NewCachedSessions(inner Sessions, notify Notifier, ttl time.Duration, now func() time.Time) Sessions {
	c := &cachedSessions{Sessions: inner, notify: notify, ttl: ttl, now: now, rows: map[string]cachedEntry{}}
	notify.Subscribe(TopicSession, c.invalidate)
	return c
}

func (c *cachedSessions) invalidate(hashed string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if hashed == AllIDs {
		clear(c.rows)
		return
	}
	delete(c.rows, hashed)
}

func (c *cachedSessions) changed(ids ...string) {
	for _, id := range ids {
		c.invalidate(id)
		c.notify.Publish(TopicSession, id)
	}
}

func (c *cachedSessions) Get(ctx context.Context, id string, now time.Time) (Session, bool, error) {
	key := HashID(id)
	c.mu.Lock()
	e, ok := c.rows[key]
	c.mu.Unlock()
	if ok && c.now().Before(e.until) && now.Before(e.s.Exp) {
		return cloneSession(e.s), true, nil
	}
	s, found, err := c.Sessions.Get(ctx, id, now)
	if err != nil || !found {
		c.mu.Lock()
		delete(c.rows, key)
		c.mu.Unlock()
		return s, found, err
	}
	c.mu.Lock()
	if len(c.rows) >= memoryMaxSessions {
		clear(c.rows)
	}
	c.rows[key] = cachedEntry{s: cloneSession(s), until: c.now().Add(c.ttl)}
	c.mu.Unlock()
	return s, true, nil
}

func (c *cachedSessions) Touch(ctx context.Context, id string, seen time.Time) error {
	c.mu.Lock()
	if e, ok := c.rows[HashID(id)]; ok {
		e.s.Seen = seen
		c.rows[HashID(id)] = e
	}
	c.mu.Unlock()
	return c.Sessions.Touch(ctx, id, seen)
}

func (c *cachedSessions) Update(ctx context.Context, s Session) (bool, error) {
	ok, err := c.Sessions.Update(ctx, s)
	c.changed(HashID(s.ID))
	return ok, err
}

func (c *cachedSessions) Rotate(ctx context.Context, oldID string, next Session, graceUntil time.Time) (bool, error) {
	ok, err := c.Sessions.Rotate(ctx, oldID, next, graceUntil)
	c.changed(HashID(oldID), HashID(next.ID))
	return ok, err
}

func (c *cachedSessions) Delete(ctx context.Context, id string) (Session, bool, error) {
	s, ok, err := c.Sessions.Delete(ctx, id)
	c.changed(HashID(id))
	return s, ok, err
}

func (c *cachedSessions) DeleteBy(ctx context.Context, sel Selector) ([]Session, error) {
	out, err := c.Sessions.DeleteBy(ctx, sel)
	c.dropped(out)
	return out, err
}

func (c *cachedSessions) EndAtProvider(ctx context.Context, end ProviderEnd) ([]Session, error) {
	out, err := c.Sessions.EndAtProvider(ctx, end)
	c.dropped(out)
	return out, err
}

func (c *cachedSessions) dropped(rows []Session) {
	ids := make([]string, len(rows))
	for i, s := range rows {
		ids[i] = s.ID
	}
	c.changed(ids...)
}
