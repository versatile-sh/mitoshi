package state

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type memoryDirectory struct {
	mu     sync.Mutex
	users  map[string]DirUser
	groups map[string]DirGroup
	seq    map[string]int
	next   int
	writes uint64
}

// NewMemoryDirectory returns a process-local Directory.
func NewMemoryDirectory() Directory {
	return &memoryDirectory{users: map[string]DirUser{}, groups: map[string]DirGroup{}, seq: map[string]int{}}
}

func uniqueMembers(in []string) []string {
	out := make([]string, 0, len(in))
	for _, m := range in {
		if m != "" && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

func (m *memoryDirectory) userNameTaken(name, except string) bool {
	for id, u := range m.users {
		if id != except && strings.EqualFold(u.UserName, name) {
			return true
		}
	}
	return false
}

func (m *memoryDirectory) groupNameTaken(name, except string) bool {
	for id, g := range m.groups {
		if id != except && strings.EqualFold(g.DisplayName, name) {
			return true
		}
	}
	return false
}

func (m *memoryDirectory) CreateUser(_ context.Context, u DirUser) (DirUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.users[u.ID]; ok || m.userNameTaken(u.UserName, "") {
		return DirUser{}, ErrDirExists
	}
	u.Version = 1
	m.next++
	m.seq[u.ID] = m.next
	m.writes++
	m.users[u.ID] = cloneUser(u)
	return cloneUser(u), nil
}

func cloneUser(u DirUser) DirUser {
	u.Emails = slices.Clone(u.Emails)
	u.Blocked = slices.Clone(u.Blocked)
	return u
}

func cloneGroup(g DirGroup) DirGroup {
	g.Members = slices.Clone(g.Members)
	return g
}

func (m *memoryDirectory) UpdateUser(_ context.Context, u DirUser) (DirUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.users[u.ID]
	switch {
	case !ok:
		return DirUser{}, ErrDirMissing
	case cur.Version != u.Version:
		return DirUser{}, ErrDirStale
	case m.userNameTaken(u.UserName, u.ID):
		return DirUser{}, ErrDirExists
	}
	u.Version = cur.Version + 1
	u.Created = cur.Created
	m.writes++
	m.users[u.ID] = cloneUser(u)
	return cloneUser(u), nil
}

func (m *memoryDirectory) GetUser(_ context.Context, id string) (DirUser, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	return cloneUser(u), ok, nil
}

func userMatches(u DirUser, f DirFilter) bool {
	want := strings.ToLower(f.Value)
	switch f.Field {
	case DirFieldID:
		return strings.ToLower(u.ID) == want
	case DirFieldUserName:
		return strings.ToLower(u.UserName) == want
	case DirFieldExternalID:
		return u.ExternalID != "" && strings.ToLower(u.ExternalID) == want
	case DirFieldDisplay:
		return strings.ToLower(u.DisplayName) == want
	case DirFieldEmail:
		return slices.ContainsFunc(u.Emails, func(e DirEmail) bool { return strings.ToLower(e.Value) == want })
	}
	return false
}

func groupMatches(g DirGroup, f DirFilter) bool {
	want := strings.ToLower(f.Value)
	switch f.Field {
	case DirFieldID:
		return strings.ToLower(g.ID) == want
	case DirFieldExternalID:
		return g.ExternalID != "" && strings.ToLower(g.ExternalID) == want
	case DirFieldDisplay:
		return strings.ToLower(g.DisplayName) == want
	}
	return false
}

func window(total, offset, limit int) (int, int) {
	lo := min(max(offset, 0), total)
	return lo, min(lo+max(limit, 0), total)
}

func (m *memoryDirectory) ListUsers(_ context.Context, f []DirFilter, offset, limit int) ([]DirUser, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var all []DirUser
	for _, u := range m.users {
		if !slices.ContainsFunc(f, func(x DirFilter) bool { return !userMatches(u, x) }) {
			all = append(all, u)
		}
	}
	sort.Slice(all, func(i, j int) bool { return m.seq[all[i].ID] < m.seq[all[j].ID] })
	lo, hi := window(len(all), offset, limit)
	out := make([]DirUser, 0, hi-lo)
	for _, u := range all[lo:hi] {
		out = append(out, cloneUser(u))
	}
	return out, len(all), nil
}

func (m *memoryDirectory) DeleteUser(_ context.Context, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.users[id]; !ok {
		return false, nil
	}
	m.writes++
	delete(m.users, id)
	delete(m.seq, id)
	for gid, g := range m.groups {
		if i := slices.Index(g.Members, id); i >= 0 {
			g.Members = slices.Delete(slices.Clone(g.Members), i, i+1)
			g.Version++
			g.Modified = time.Now().UTC()
			m.groups[gid] = g
		}
	}
	return true, nil
}

func (m *memoryDirectory) CreateGroup(_ context.Context, g DirGroup) (DirGroup, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.groups[g.ID]; ok || m.groupNameTaken(g.DisplayName, "") {
		return DirGroup{}, ErrDirExists
	}
	g.Version = 1
	g.Members = uniqueMembers(g.Members)
	m.next++
	m.seq[g.ID] = m.next
	m.writes++
	m.groups[g.ID] = cloneGroup(g)
	return cloneGroup(g), nil
}

func (m *memoryDirectory) UpdateGroup(_ context.Context, g DirGroup) (DirGroup, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.groups[g.ID]
	switch {
	case !ok:
		return DirGroup{}, ErrDirMissing
	case cur.Version != g.Version:
		return DirGroup{}, ErrDirStale
	case m.groupNameTaken(g.DisplayName, g.ID):
		return DirGroup{}, ErrDirExists
	}
	g.Version = cur.Version + 1
	g.Created = cur.Created
	g.Members = uniqueMembers(g.Members)
	m.writes++
	m.groups[g.ID] = cloneGroup(g)
	return cloneGroup(g), nil
}

func (m *memoryDirectory) GetGroup(_ context.Context, id string) (DirGroup, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.groups[id]
	return cloneGroup(g), ok, nil
}

func (m *memoryDirectory) ListGroups(_ context.Context, f []DirFilter, offset, limit int) ([]DirGroup, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var all []DirGroup
	for _, g := range m.groups {
		if !slices.ContainsFunc(f, func(x DirFilter) bool { return !groupMatches(g, x) }) {
			all = append(all, g)
		}
	}
	sort.Slice(all, func(i, j int) bool { return m.seq[all[i].ID] < m.seq[all[j].ID] })
	lo, hi := window(len(all), offset, limit)
	out := make([]DirGroup, 0, hi-lo)
	for _, g := range all[lo:hi] {
		out = append(out, cloneGroup(g))
	}
	return out, len(all), nil
}

func (m *memoryDirectory) DeleteGroup(_ context.Context, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.writes++
	_, ok := m.groups[id]
	delete(m.groups, id)
	delete(m.seq, id)
	return ok, nil
}

func (m *memoryDirectory) Mark(context.Context) (uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.writes, nil
}

func (m *memoryDirectory) GroupNamesOf(_ context.Context, identities []string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	want := map[string]bool{}
	for _, i := range identities {
		if i != "" {
			want[strings.ToLower(i)] = true
		}
	}
	ids := map[string]bool{}
	for id, u := range m.users {
		if u.Active && slices.ContainsFunc(u.Keys(), func(k string) bool { return want[k] }) {
			ids[id] = true
		}
	}
	var out []string
	for _, g := range m.groups {
		if slices.ContainsFunc(g.Members, func(id string) bool { return ids[id] }) {
			out = append(out, g.DisplayName)
		}
	}
	slices.Sort(out)
	return out, nil
}
