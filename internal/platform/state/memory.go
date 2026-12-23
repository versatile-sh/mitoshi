package state

import (
	"cmp"
	"container/list"
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	memoryMaxSessions   = 10000
	memoryMaxLogins     = 1000
	memoryMaxDevices    = 1000
	memoryMaxDeliveries = 10000
)

func evictSoonest[V any](m map[string]V, expiry func(V) time.Time) {
	var victim string
	var soonest time.Time
	for k, v := range m {
		if e := expiry(v); soonest.IsZero() || e.Before(soonest) {
			victim, soonest = k, e
		}
	}
	delete(m, victim)
}

func cloneSession(s Session) Session {
	s.Data = slices.Clone(s.Data)
	return s
}

type rotation struct {
	to    string
	until time.Time
}

type memorySessions struct {
	mu      sync.Mutex
	rows    map[string]Session
	rotated map[string]rotation
}

// NewMemorySessions returns a process-local Sessions; it holds at most 10000 sessions and evicts the soonest to expire.
func NewMemorySessions() Sessions {
	return &memorySessions{rows: map[string]Session{}, rotated: map[string]rotation{}}
}

func (m *memorySessions) Put(_ context.Context, s Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.rows) >= memoryMaxSessions {
		now := s.Seen
		for k, o := range m.rows {
			if !now.Before(o.Exp) {
				delete(m.rows, k)
			}
		}
		if len(m.rows) >= memoryMaxSessions {
			evictSoonest(m.rows, func(o Session) time.Time { return o.Exp })
		}
	}
	m.rows[s.ID] = cloneSession(s)
	return nil
}

func (m *memorySessions) Get(_ context.Context, id string, now time.Time) (Session, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.rows[id]
	if !ok {
		if rot, moved := m.rotated[id]; moved && now.Before(rot.until) {
			s, ok = m.rows[rot.to]
		}
	}
	if !ok || !now.Before(s.Exp) {
		return Session{}, false, nil
	}
	return cloneSession(s), true, nil
}

func (m *memorySessions) Touch(_ context.Context, id string, seen time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.rows[id]; ok {
		s.Seen = seen
		m.rows[id] = s
	}
	return nil
}

func (m *memorySessions) Update(_ context.Context, s Session) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rows[s.ID]; !ok {
		return false, nil
	}
	m.rows[s.ID] = cloneSession(s)
	return true, nil
}

func (m *memorySessions) Rotate(_ context.Context, oldID string, next Session, graceUntil time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rows[oldID]; !ok {
		return false, nil
	}
	delete(m.rows, oldID)
	for k, v := range m.rotated {
		if !next.Seen.Before(v.until) {
			delete(m.rotated, k)
		}
	}
	m.rotated[oldID] = rotation{to: next.ID, until: graceUntil}
	m.rows[next.ID] = cloneSession(next)
	return true, nil
}

func (m *memorySessions) Delete(_ context.Context, id string) (Session, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rot, moved := m.rotated[id]; moved {
		delete(m.rotated, id)
		id = rot.to
	}
	s, ok := m.rows[id]
	delete(m.rows, id)
	return bare(s), ok, nil
}

func bare(s Session) Session {
	s.Token, s.Hint, s.Data = "", "", nil
	return s
}

func (m *memorySessions) drop(id string, s Session) Session {
	delete(m.rows, id)
	s.ID = HashID(id)
	return bare(s)
}

func (m *memorySessions) DeleteBy(_ context.Context, sel Selector) ([]Session, error) {
	login, subject := strings.ToLower(sel.Login), strings.ToLower(sel.Subject)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Session
	for id, s := range m.rows {
		byLogin := login != "" && strings.ToLower(s.Login) == login
		bySubject := subject != "" && s.Sub != "" && (strings.ToLower(s.Sub) == subject || s.Email == subject)
		if byLogin || bySubject {
			out = append(out, m.drop(id, s))
		}
	}
	return out, nil
}

func (m *memorySessions) EndAtProvider(_ context.Context, end ProviderEnd) ([]Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Session
	for id, s := range m.rows {
		if end.matches(s) {
			out = append(out, m.drop(id, s))
		}
	}
	return out, nil
}

func (m *memorySessions) List(_ context.Context, now time.Time) ([]Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Session, 0, len(m.rows))
	for _, s := range m.rows {
		if now.Before(s.Exp) {
			s.Token, s.Hint = "", ""
			out = append(out, cloneSession(s))
		}
	}
	return out, nil
}

func (m *memorySessions) Sweep(_ context.Context, now time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for k, s := range m.rows {
		if !now.Before(s.Exp) {
			delete(m.rows, k)
			n++
		}
	}
	for k, v := range m.rotated {
		if !now.Before(v.until) {
			delete(m.rotated, k)
		}
	}
	return n, nil
}

type loginEntry struct {
	st  LoginState
	exp time.Time
}

type memoryLogins struct {
	mu   sync.Mutex
	rows map[string]loginEntry
}

// NewMemoryLogins returns a process-local LoginStates holding at most 1000 pending sign-ins.
func NewMemoryLogins() LoginStates { return &memoryLogins{rows: map[string]loginEntry{}} }

func (m *memoryLogins) Put(_ context.Context, id string, st LoginState, exp time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.rows) >= memoryMaxLogins {
		now := time.Now()
		for k, o := range m.rows {
			if !now.Before(o.exp) {
				delete(m.rows, k)
			}
		}
		if len(m.rows) >= memoryMaxLogins {
			evictSoonest(m.rows, func(o loginEntry) time.Time { return o.exp })
		}
	}
	m.rows[id] = loginEntry{st: st, exp: exp}
	return nil
}

func (m *memoryLogins) Take(_ context.Context, id string, now time.Time) (LoginState, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.rows[id]
	delete(m.rows, id)
	if !ok || !now.Before(e.exp) {
		return LoginState{}, false, nil
	}
	return e.st, true, nil
}

func (m *memoryLogins) Sweep(_ context.Context, now time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for k, e := range m.rows {
		if !now.Before(e.exp) {
			delete(m.rows, k)
			n++
		}
	}
	return n, nil
}

type personKey struct{ issuer, sub string }

type memoryLinks struct {
	mu     sync.Mutex
	rows   map[personKey]Link
	logins map[string]personKey
}

// NewMemoryLinks returns a process-local Links.
func NewMemoryLinks() Links {
	return &memoryLinks{rows: map[personKey]Link{}, logins: map[string]personKey{}}
}

func (m *memoryLinks) Bind(_ context.Context, l Link) error {
	l.Login = strings.ToLower(l.Login)
	who := personKey{l.Issuer, l.Subject}
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, linked := m.rows[who]
	_, taken := m.logins[l.Login]
	switch {
	case linked && cur.Login != l.Login:
		return ErrSubjectLinked
	case linked:
		return nil
	case taken:
		return ErrLoginTaken
	}
	m.rows[who], m.logins[l.Login] = l, who
	return nil
}

func (m *memoryLinks) Find(_ context.Context, q LinkQuery) ([]Link, error) {
	q = q.clean()
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Link
	for _, l := range m.rows {
		if (q.Issuer == "" || l.Issuer == q.Issuer) && (q.Login == "" || l.Login == q.Login) &&
			(strings.Contains(l.Login, q.Text) || strings.Contains(strings.ToLower(l.Subject), q.Text)) {
			out = append(out, l)
		}
	}
	slices.SortFunc(out, func(a, b Link) int {
		return cmp.Or(b.Since.Compare(a.Since), cmp.Compare(a.Login, b.Login))
	})
	if q.Limit > 0 {
		out = out[:min(len(out), q.Limit)]
	}
	return out, nil
}

func (m *memoryLinks) Release(_ context.Context, l Link) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.rows[personKey{l.Issuer, l.Subject}]
	if !ok || !strings.EqualFold(cur.Login, l.Login) {
		return false, nil
	}
	m.drop(cur)
	return true, nil
}

func (m *memoryLinks) drop(l Link) {
	delete(m.rows, personKey{l.Issuer, l.Subject})
	delete(m.logins, l.Login)
}

func (m *memoryLinks) Forget(_ context.Context, sub, login string, dry bool) (int, error) {
	sub, login = strings.TrimSpace(sub), strings.TrimSpace(login)
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, l := range m.rows {
		if (sub == "" || !strings.EqualFold(l.Subject, sub)) && (login == "" || !strings.EqualFold(l.Login, login)) {
			continue
		}
		if !dry {
			m.drop(l)
		}
		n++
	}
	return n, nil
}

type memoryRevocations struct {
	mu   sync.Mutex
	rows map[string]time.Time
}

// NewMemoryRevocations returns a process-local Revocations.
func NewMemoryRevocations() Revocations { return &memoryRevocations{rows: map[string]time.Time{}} }

func (m *memoryRevocations) Revoke(_ context.Context, subject string, until time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := strings.ToLower(subject)
	if cur, ok := m.rows[k]; !ok || until.After(cur) {
		m.rows[k] = until
	}
	return nil
}

func (m *memoryRevocations) Clear(_ context.Context, subject string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.rows, strings.ToLower(subject))
	return nil
}

func (m *memoryRevocations) Revoked(_ context.Context, subjects []string, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range subjects {
		if until, ok := m.rows[strings.ToLower(s)]; ok && now.Before(until) {
			return true, nil
		}
	}
	return false, nil
}

func (m *memoryRevocations) Sweep(_ context.Context, now time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for k, until := range m.rows {
		if !now.Before(until) {
			delete(m.rows, k)
			n++
		}
	}
	return n, nil
}

type memoryMCP struct {
	mu   sync.Mutex
	rows map[string]*MCPSession
}

// NewMemoryMCP returns a process-local MCPSessions.
func NewMemoryMCP() MCPSessions { return &memoryMCP{rows: map[string]*MCPSession{}} }

func (m *memoryMCP) CloseOwners(_ context.Context, who model.ActorMatch, dry bool) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for id, s := range m.rows {
		if who.Matches(s.Owner) {
			if !dry {
				delete(m.rows, id)
			}
			n++
		}
	}
	return n, nil
}

func (m *memoryMCP) Open(_ context.Context, s MCPSession, limit int, idle time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, o := range m.rows {
		if s.Seen.Sub(o.Seen) > idle {
			delete(m.rows, id)
		}
	}
	if len(m.rows) >= limit {
		return false, nil
	}
	c := s
	m.rows[s.ID] = &c
	return true, nil
}

func (m *memoryMCP) Touch(_ context.Context, id, owner string, tools []string, now time.Time, idle time.Duration) (MCPSession, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.rows[id]
	if !ok || s.Owner != owner || now.Sub(s.Seen) > idle {
		delete(m.rows, id)
		return MCPSession{}, false, nil
	}
	s.Seen = now
	for _, t := range tools {
		at := now.UTC()
		s.Calls++
		s.LastTool, s.LastCallAt = t, &at
	}
	return *s, true, nil
}

func (m *memoryMCP) Close(_ context.Context, id, owner string) (MCPSession, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.rows[id]
	if !ok || s.Owner != owner {
		return MCPSession{}, false, nil
	}
	delete(m.rows, id)
	return *s, true, nil
}

type memoryDeliveries struct {
	mu    sync.Mutex
	cap   int
	order *list.List
	items map[string]*list.Element
}

func newBoundedDeliveries(capacity int) *memoryDeliveries {
	return &memoryDeliveries{cap: capacity, order: list.New(), items: map[string]*list.Element{}}
}

// NewMemoryDeliveries returns a process-local Deliveries remembering the last 10000 ids.
func NewMemoryDeliveries() Deliveries { return newBoundedDeliveries(memoryMaxDeliveries) }

func (m *memoryDeliveries) Claim(_ context.Context, id string, _ time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.items[id]; ok {
		m.order.MoveToFront(e)
		return false, nil
	}
	m.items[id] = m.order.PushFront(id)
	if m.order.Len() > m.cap {
		last := m.order.Back()
		m.order.Remove(last)
		delete(m.items, last.Value.(string))
	}
	return true, nil
}

func (m *memoryDeliveries) Prune(context.Context, time.Time) (int, error) { return 0, nil }

type memoryDevices struct {
	mu   sync.Mutex
	rows map[string]DeviceFlow
}

// NewMemoryDevices returns a process-local DeviceFlows holding at most 1000 flows.
func NewMemoryDevices() DeviceFlows { return &memoryDevices{rows: map[string]DeviceFlow{}} }

func (m *memoryDevices) Put(_ context.Context, handle string, f DeviceFlow, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for h, o := range m.rows {
		if !now.Before(o.Expires) {
			delete(m.rows, h)
		}
	}
	if len(m.rows) >= memoryMaxDevices {
		evictSoonest(m.rows, func(o DeviceFlow) time.Time { return o.Expires })
	}
	m.rows[handle] = f
	return nil
}

func (m *memoryDevices) Gate(_ context.Context, handle string, now time.Time, slowStep time.Duration) (DeviceFlow, DeviceGate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.rows[handle]
	if !ok || !now.Before(f.Expires) {
		delete(m.rows, handle)
		return DeviceFlow{}, DeviceGone, nil
	}
	if now.Before(f.Next) {
		f.Interval += slowStep
		f.Next = now.Add(f.Interval)
		m.rows[handle] = f
		return DeviceFlow{Interval: f.Interval, Expires: f.Expires, Next: f.Next}, DeviceSlow, nil
	}
	f.Next = now.Add(f.Interval)
	m.rows[handle] = f
	return f, DeviceOpen, nil
}

func (m *memoryDevices) Settle(_ context.Context, handle string, interval time.Duration, now time.Time, done bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.rows[handle]
	if !ok {
		return nil
	}
	if done {
		delete(m.rows, handle)
		return nil
	}
	f.Interval, f.Next = interval, now.Add(interval)
	m.rows[handle] = f
	return nil
}

func (m *memoryDevices) Sweep(_ context.Context, now time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for h, f := range m.rows {
		if !now.Before(f.Expires) {
			delete(m.rows, h)
			n++
		}
	}
	return n, nil
}

// NewMemory returns the process-local Stores used in local mode and platform.mode single.
func NewMemory() *Stores {
	return &Stores{
		Sessions: NewMemorySessions(), Logins: NewMemoryLogins(), Links: NewMemoryLinks(), Revocations: NewMemoryRevocations(),
		MCP: NewMemoryMCP(), Deliveries: NewMemoryDeliveries(), Devices: NewMemoryDevices(), Directory: NewMemoryDirectory(), Notify: NewLocalNotifier(),
	}
}
