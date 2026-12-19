package conv

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type record struct {
	Conversation
	Owner    string    `json:"owner"`
	Messages []Message `json:"messages"`
}

type usageKey struct {
	tenant, user, model string
	day                 time.Time
}

type lease struct {
	tenant, owner string
	until         time.Time
}

type snapshot struct {
	Conversations []record `json:"conversations"`
	Usage         []Usage  `json:"usage"`
}

// Memory is a process-local Store; File persists the same state.
type Memory struct {
	mu      sync.Mutex
	convs   map[string]*record
	usage   map[usageKey]Usage
	turns   map[string]lease
	persist func(snapshot) error
}

// NewMemory returns an empty in-memory Store.
func NewMemory() *Memory {
	return &Memory{convs: map[string]*record{}, usage: map[usageKey]Usage{}, turns: map[string]lease{}}
}

func (m *Memory) save() error {
	if m.persist == nil {
		return nil
	}
	snap := snapshot{Conversations: make([]record, 0, len(m.convs)), Usage: make([]Usage, 0, len(m.usage))}
	for _, r := range m.convs {
		snap.Conversations = append(snap.Conversations, *r)
	}
	for _, u := range m.usage {
		snap.Usage = append(snap.Usage, u)
	}
	return m.persist(snap)
}

func (m *Memory) load(s snapshot) {
	for i := range s.Conversations {
		r := s.Conversations[i]
		r.Conversation.Owner = r.Owner
		m.convs[r.ID] = &r
	}
	for _, u := range s.Usage {
		m.usage[usageKey{u.Tenant, u.User, u.Model, Day(u.Day)}] = u
	}
}

func (m *Memory) owned(tenant, owner, id string) (*record, bool) {
	r, ok := m.convs[id]
	if !ok || r.Tenant != tenant || r.Owner != owner {
		return nil, false
	}
	return r, true
}

// Create implements Conversations.
func (m *Memory) Create(_ context.Context, c Conversation) error {
	if err := ValidateConversation(c); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, dup := m.convs[c.ID]; dup {
		return ErrInvalid
	}
	m.convs[c.ID] = &record{Conversation: c, Owner: c.Owner}
	return m.save()
}

// Get implements Conversations.
func (m *Memory) Get(_ context.Context, tenant, owner, id string) (Conversation, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.owned(tenant, owner, id)
	if !ok {
		return Conversation{}, false, nil
	}
	return r.Conversation, true, nil
}

// List implements Conversations; the newest update comes first.
func (m *Memory) List(_ context.Context, tenant, owner string, limit int) ([]Conversation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Conversation{}
	for _, r := range m.convs {
		if r.Tenant == tenant && r.Owner == owner {
			out = append(out, r.Conversation)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// Messages implements Conversations.
func (m *Memory) Messages(_ context.Context, tenant, owner, id string) ([]Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.owned(tenant, owner, id)
	if !ok {
		return nil, ErrNotFound
	}
	return slices.Clone(r.Messages), nil
}

// Append implements Conversations.
func (m *Memory) Append(_ context.Context, tenant, owner, id string, msg Message) (Message, error) {
	if err := ValidateMessage(msg); err != nil {
		return Message{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.owned(tenant, owner, id)
	if !ok {
		return Message{}, ErrNotFound
	}
	if len(r.Messages) >= MaxMessages {
		return Message{}, ErrFull
	}
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now().UTC()
	}
	msg.Seq = 1
	if n := len(r.Messages); n > 0 {
		msg.Seq = r.Messages[n-1].Seq + 1
	}
	r.Messages = append(r.Messages, msg)
	if msg.CreatedAt.After(r.UpdatedAt) {
		r.UpdatedAt = msg.CreatedAt
	}
	return msg, m.save()
}

// Delete implements Conversations.
func (m *Memory) Delete(_ context.Context, tenant, owner, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.owned(tenant, owner, id); !ok {
		return false, nil
	}
	delete(m.convs, id)
	return true, m.save()
}

// Sweep implements Conversations.
func (m *Memory) Sweep(_ context.Context, tenant string, before time.Time) (Swept, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out Swept
	for id, r := range m.convs {
		if r.Tenant != tenant {
			continue
		}
		if r.UpdatedAt.Before(before) {
			out.Messages += len(r.Messages)
			out.Conversations++
			delete(m.convs, id)
			continue
		}
		kept := slices.DeleteFunc(slices.Clone(r.Messages), func(msg Message) bool { return msg.CreatedAt.Before(before) })
		if len(kept) != len(r.Messages) {
			out.Messages += len(r.Messages) - len(kept)
			r.Messages = kept
		}
	}
	if out.Messages == 0 && out.Conversations == 0 {
		return out, nil
	}
	return out, m.save()
}

// Add implements Meter.
func (m *Memory) Add(_ context.Context, u Usage) error {
	if err := ValidateUsage(u); err != nil {
		return err
	}
	u.Day = Day(u.Day)
	m.mu.Lock()
	defer m.mu.Unlock()
	k := usageKey{u.Tenant, u.User, u.Model, u.Day}
	cur := m.usage[k]
	cur.Tenant, cur.User, cur.Model, cur.Day = u.Tenant, u.User, u.Model, u.Day
	cur.Input += u.Input
	cur.Output += u.Output
	cur.CacheRead += u.CacheRead
	cur.CostMicroUSD += u.CostMicroUSD
	m.usage[k] = cur
	return m.save()
}

// Spent implements policy.UsageMeter.
func (m *Memory) Spent(_ context.Context, tenant, user string, day time.Time) (policy.Spend, error) {
	day = Day(day)
	m.mu.Lock()
	defer m.mu.Unlock()
	var s policy.Spend
	for k, u := range m.usage {
		if k.tenant != tenant || !k.day.Equal(day) {
			continue
		}
		s.TenantMicroUSD += u.CostMicroUSD
		if k.user == user {
			s.UserMicroUSD += u.CostMicroUSD
		}
	}
	return s, nil
}

// BeginTurn implements Turns.
func (m *Memory) BeginTurn(_ context.Context, now time.Time, tenant, owner string, max int, ttl time.Duration) (string, bool, error) {
	if !validIdent(tenant) || !validIdent(owner) || max < 1 || ttl <= 0 {
		return "", false, ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	active := 0
	for id, l := range m.turns {
		switch {
		case !l.until.After(now):
			delete(m.turns, id)
		case l.tenant == tenant && l.owner == owner:
			active++
		}
	}
	if active >= max {
		return "", false, nil
	}
	id := NewID()
	m.turns[id] = lease{tenant: tenant, owner: owner, until: now.Add(ttl)}
	return id, true, nil
}

// EndTurn implements Turns.
func (m *Memory) EndTurn(_ context.Context, tenant, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if l, ok := m.turns[id]; ok && l.tenant == tenant {
		delete(m.turns, id)
	}
	return nil
}

// Erased counts what EraseOwners removed, or would remove in a dry run.
type Erased struct {
	Conversations int `json:"conversations"`
	Messages      int `json:"messages"`
	Usage         int `json:"usage"`
}

// OwnerEraser deletes every conversation, message and usage row of the owners a match selects, across tenants.
type OwnerEraser interface {
	EraseOwners(ctx context.Context, who model.ActorMatch, dry bool) (Erased, error)
}

var _ OwnerEraser = (*Memory)(nil)

// EraseOwners implements OwnerEraser.
func (m *Memory) EraseOwners(_ context.Context, who model.ActorMatch, dry bool) (Erased, error) {
	var out Erased
	in := who.Matches
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, r := range m.convs {
		if in(r.Owner) {
			out.Conversations++
			out.Messages += len(r.Messages)
			if !dry {
				delete(m.convs, id)
			}
		}
	}
	for k := range m.usage {
		if in(k.user) {
			out.Usage++
			if !dry {
				delete(m.usage, k)
			}
		}
	}
	if !dry {
		for id, l := range m.turns {
			if in(l.owner) {
				delete(m.turns, id)
			}
		}
	}
	if dry || out == (Erased{}) {
		return out, nil
	}
	return out, m.save()
}
