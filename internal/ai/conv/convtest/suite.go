// Package convtest is the contract suite every conv.Store adapter must pass.
package convtest

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
)

// Run runs the contract against stores returned by open; open may return the same store on each call.
func Run(t *testing.T, open func(t *testing.T) conv.Store) {
	t.Helper()
	cases := []struct {
		name string
		fn   func(t *testing.T, s conv.Store)
	}{
		{"create append list and get by owner", createAppendList},
		{"another user of the tenant sees nothing", otherUserSeesNothing},
		{"another tenant sees nothing", otherTenantSeesNothing},
		{"delete removes the conversation and its messages", deleteRemoves},
		{"retention removes old messages and conversations", retention},
		{"usage sums per day and tenant", usageSums},
		{"turn cap refuses beyond the limit and frees on end and on expiry", turnCap},
		{"provider blocks round trip verbatim", providerBlocks},
		{"a conversation holds at most the message cap", messageCap},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.fn(t, open(t)) })
	}
}

func fresh(label string) string { return label + "-" + conv.NewID()[:12] }

var epoch = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func newConv(t *testing.T, s conv.Store, tenant, owner string, at time.Time) conv.Conversation {
	t.Helper()
	c := conv.Conversation{
		ID: conv.NewID(), Tenant: tenant, Owner: owner, Title: "why is the build slow",
		Context: conv.Context{Repo: tenant + "/app", RunID: 7, Attempt: 1}, CreatedAt: at, UpdatedAt: at,
	}
	if err := s.Create(context.Background(), c); err != nil {
		t.Fatalf("create: %v", err)
	}
	return c
}

func text(role provider.Role, s string, at time.Time) conv.Message {
	return conv.Message{Role: role, Parts: []conv.Part{{Type: conv.PartText, Text: s}}, CreatedAt: at}
}

func createAppendList(t *testing.T, s conv.Store) {
	ctx := context.Background()
	tenant, owner := fresh("acme"), "42/alice"
	c := newConv(t, s, tenant, owner, epoch)
	m1, err := s.Append(ctx, tenant, owner, c.ID, text(provider.RoleUser, "hello", epoch.Add(time.Second)))
	if err != nil || m1.Seq != 1 {
		t.Fatalf("first append = %+v, %v", m1, err)
	}
	m2, err := s.Append(ctx, tenant, owner, c.ID, text(provider.RoleAssistant, "hi", epoch.Add(2*time.Second)))
	if err != nil || m2.Seq != 2 {
		t.Fatalf("second append = %+v, %v", m2, err)
	}
	got, ok, err := s.Get(ctx, tenant, owner, c.ID)
	if err != nil || !ok || got.Title != c.Title || got.Context.Repo != c.Context.Repo || got.Owner != owner {
		t.Fatalf("get = %+v, %v, %v", got, ok, err)
	}
	if !got.UpdatedAt.Equal(epoch.Add(2 * time.Second)) {
		t.Errorf("updated_at = %v, want the last message time", got.UpdatedAt)
	}
	msgs, err := s.Messages(ctx, tenant, owner, c.ID)
	if err != nil || len(msgs) != 2 || msgs[0].Seq != 1 || msgs[1].Parts[0].Text != "hi" {
		t.Fatalf("messages = %+v, %v", msgs, err)
	}
	list, err := s.List(ctx, tenant, owner, 10)
	if err != nil || len(list) != 1 || list[0].ID != c.ID {
		t.Fatalf("list = %+v, %v", list, err)
	}
	newer := newConv(t, s, tenant, owner, epoch.Add(time.Hour))
	if list, _ = s.List(ctx, tenant, owner, 10); len(list) != 2 || list[0].ID != newer.ID {
		t.Fatalf("list order = %+v", list)
	}
	if list, _ = s.List(ctx, tenant, owner, 1); len(list) != 1 {
		t.Fatalf("list limit = %d", len(list))
	}
}

func otherUserSeesNothing(t *testing.T, s conv.Store) {
	ctx := context.Background()
	tenant, owner, other := fresh("acme"), "42/alice", "43/bob"
	c := newConv(t, s, tenant, owner, epoch)
	if _, err := s.Append(ctx, tenant, owner, c.ID, text(provider.RoleUser, "secret", epoch)); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Get(ctx, tenant, other, c.ID); ok {
		t.Error("another member of the tenant read the conversation")
	}
	if list, _ := s.List(ctx, tenant, other, 10); len(list) != 0 {
		t.Errorf("another member listed %d conversations", len(list))
	}
	if _, err := s.Messages(ctx, tenant, other, c.ID); !errors.Is(err, conv.ErrNotFound) {
		t.Errorf("messages by another member = %v", err)
	}
	if _, err := s.Append(ctx, tenant, other, c.ID, text(provider.RoleUser, "x", epoch)); !errors.Is(err, conv.ErrNotFound) {
		t.Errorf("append by another member = %v", err)
	}
	if ok, _ := s.Delete(ctx, tenant, other, c.ID); ok {
		t.Error("another member deleted the conversation")
	}
	if _, ok, _ := s.Get(ctx, tenant, owner, c.ID); !ok {
		t.Error("the owner lost the conversation")
	}
}

func otherTenantSeesNothing(t *testing.T, s conv.Store) {
	ctx := context.Background()
	a, b, owner := fresh("a"), fresh("b"), "42/alice"
	c := newConv(t, s, a, owner, epoch)
	if _, ok, _ := s.Get(ctx, b, owner, c.ID); ok {
		t.Error("another tenant read the conversation")
	}
	if list, _ := s.List(ctx, b, owner, 10); len(list) != 0 {
		t.Errorf("another tenant listed %d conversations", len(list))
	}
	if _, err := s.Messages(ctx, b, owner, c.ID); !errors.Is(err, conv.ErrNotFound) {
		t.Errorf("messages from another tenant = %v", err)
	}
	if swept, err := s.Sweep(ctx, b, epoch.Add(24*time.Hour)); err != nil || swept.Conversations != 0 {
		t.Errorf("sweep of another tenant = %+v, %v", swept, err)
	}
	if _, ok, _ := s.Get(ctx, a, owner, c.ID); !ok {
		t.Error("a sweep of another tenant removed the conversation")
	}
}

func deleteRemoves(t *testing.T, s conv.Store) {
	ctx := context.Background()
	tenant, owner := fresh("acme"), "42/alice"
	c := newConv(t, s, tenant, owner, epoch)
	if _, err := s.Append(ctx, tenant, owner, c.ID, text(provider.RoleUser, "x", epoch)); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Delete(ctx, tenant, owner, c.ID); err != nil || !ok {
		t.Fatalf("delete = %v, %v", ok, err)
	}
	if _, ok, _ := s.Get(ctx, tenant, owner, c.ID); ok {
		t.Error("conversation still readable")
	}
	if _, err := s.Messages(ctx, tenant, owner, c.ID); !errors.Is(err, conv.ErrNotFound) {
		t.Errorf("messages after delete = %v", err)
	}
	if ok, _ := s.Delete(ctx, tenant, owner, c.ID); ok {
		t.Error("second delete reported a deletion")
	}
}

func retention(t *testing.T, s conv.Store) {
	ctx := context.Background()
	tenant, owner := fresh("acme"), "42/alice"
	old := newConv(t, s, tenant, owner, epoch)
	if _, err := s.Append(ctx, tenant, owner, old.ID, text(provider.RoleUser, "old", epoch)); err != nil {
		t.Fatal(err)
	}
	live := newConv(t, s, tenant, owner, epoch)
	if _, err := s.Append(ctx, tenant, owner, live.ID, text(provider.RoleUser, "old", epoch)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(ctx, tenant, owner, live.ID, text(provider.RoleAssistant, "new", epoch.Add(40*24*time.Hour))); err != nil {
		t.Fatal(err)
	}
	swept, err := s.Sweep(ctx, tenant, epoch.Add(30*24*time.Hour))
	if err != nil || swept.Conversations != 1 || swept.Messages != 2 {
		t.Fatalf("sweep = %+v, %v", swept, err)
	}
	if _, ok, _ := s.Get(ctx, tenant, owner, old.ID); ok {
		t.Error("expired conversation survived")
	}
	msgs, err := s.Messages(ctx, tenant, owner, live.ID)
	if err != nil || len(msgs) != 1 || msgs[0].Parts[0].Text != "new" {
		t.Fatalf("live messages = %+v, %v", msgs, err)
	}
}

func usageSums(t *testing.T, s conv.Store) {
	ctx := context.Background()
	tenant := fresh("acme")
	day := epoch
	rows := []conv.Usage{
		{Tenant: tenant, User: "alice", Day: day, Model: "m1", Input: 100, Output: 10, CacheRead: 5, CostMicroUSD: 300},
		{Tenant: tenant, User: "alice", Day: day.Add(time.Hour), Model: "m1", Input: 50, Output: 5, CostMicroUSD: 200},
		{Tenant: tenant, User: "alice", Day: day, Model: "m2", Input: 1, Output: 1, CostMicroUSD: 7},
		{Tenant: tenant, User: "bob", Day: day, Model: "m1", Input: 1, Output: 1, CostMicroUSD: 1000},
		{Tenant: tenant, User: "alice", Day: day.Add(24 * time.Hour), Model: "m1", Input: 1, Output: 1, CostMicroUSD: 90000},
		{Tenant: fresh("other"), User: "alice", Day: day, Model: "m1", Input: 1, Output: 1, CostMicroUSD: 50000},
	}
	for _, r := range rows {
		if err := s.Add(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Spent(ctx, tenant, "alice", day)
	if err != nil || got.UserMicroUSD != 507 || got.TenantMicroUSD != 1507 {
		t.Fatalf("spent = %+v, %v", got, err)
	}
	if got, _ = s.Spent(ctx, tenant, "alice", day.Add(24*time.Hour)); got.UserMicroUSD != 90000 {
		t.Errorf("next day spent = %+v", got)
	}
	if got, _ = s.Spent(ctx, tenant, "nobody", day); got.UserMicroUSD != 0 || got.TenantMicroUSD != 1507 {
		t.Errorf("unknown user spent = %+v", got)
	}
	if err := s.Add(ctx, conv.Usage{Tenant: tenant, User: "alice", Day: day, Model: "m1", Input: -1}); !errors.Is(err, conv.ErrInvalid) {
		t.Errorf("negative usage = %v", err)
	}
}

func turnCap(t *testing.T, s conv.Store) {
	ctx := context.Background()
	tenant, owner := fresh("acme"), "42/alice"
	now := epoch
	var mu sync.Mutex
	var ids []string
	var wg sync.WaitGroup
	granted := 0
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, ok, err := s.BeginTurn(ctx, now, tenant, owner, 2, time.Minute)
			if err != nil {
				t.Errorf("begin: %v", err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if ok {
				granted++
				ids = append(ids, id)
			}
		}()
	}
	wg.Wait()
	if granted != 2 {
		t.Fatalf("granted %d concurrent turns, want 2", granted)
	}
	if _, ok, _ := s.BeginTurn(ctx, now, tenant, "43/bob", 2, time.Minute); !ok {
		t.Error("another user was refused")
	}
	if err := s.EndTurn(ctx, tenant, ids[0]); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.BeginTurn(ctx, now, tenant, owner, 2, time.Minute); !ok {
		t.Error("an ended turn did not free its slot")
	}
	if _, ok, _ := s.BeginTurn(ctx, now, tenant, owner, 2, time.Minute); ok {
		t.Error("cap not enforced after refill")
	}
	if _, ok, _ := s.BeginTurn(ctx, now.Add(2*time.Minute), tenant, owner, 2, time.Minute); !ok {
		t.Error("expired leases did not free their slots")
	}
}

func providerBlocks(t *testing.T, s conv.Store) {
	ctx := context.Background()
	tenant, owner := fresh("acme"), "42/alice"
	c := newConv(t, s, tenant, owner, epoch)
	blocks := json.RawMessage(`[{"type":"thinking","thinking":"x","signature":"sig"},{"type":"text","text":"hi"}]`)
	m := conv.Message{
		Role: provider.RoleAssistant, ProviderBlocks: blocks, Model: "m1", TokensIn: 12, TokensOut: 3, CreatedAt: epoch,
		Parts: []conv.Part{
			{Type: conv.PartText, Text: "hi"},
			{Type: conv.PartToolCall, CallID: "c1", Tool: "list_runs", Input: json.RawMessage(`{"repo":"o/r"}`)},
		},
	}
	if _, err := s.Append(ctx, tenant, owner, c.ID, m); err != nil {
		t.Fatal(err)
	}
	msgs, err := s.Messages(ctx, tenant, owner, c.ID)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("messages = %+v, %v", msgs, err)
	}
	got := msgs[0]
	var a, b any
	if json.Unmarshal(got.ProviderBlocks, &a) != nil || json.Unmarshal(blocks, &b) != nil || !jsonEqual(a, b) {
		t.Errorf("provider blocks = %s", got.ProviderBlocks)
	}
	if got.Model != "m1" || got.TokensIn != 12 || got.TokensOut != 3 || len(got.Parts) != 2 || got.Parts[1].CallID != "c1" {
		t.Errorf("message = %+v", got)
		return
	}
	var in, wantIn any
	if json.Unmarshal(got.Parts[1].Input, &in) != nil || json.Unmarshal([]byte(`{"repo":"o/r"}`), &wantIn) != nil || !jsonEqual(in, wantIn) {
		t.Errorf("tool call input = %s", got.Parts[1].Input)
	}
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func messageCap(t *testing.T, s conv.Store) {
	ctx := context.Background()
	tenant, owner := fresh("acme"), "42/alice"
	c := newConv(t, s, tenant, owner, epoch)
	for i := range conv.MaxMessages {
		if _, err := s.Append(ctx, tenant, owner, c.ID, text(provider.RoleUser, "x", epoch.Add(time.Duration(i)*time.Second))); err != nil {
			t.Fatalf("append %d: %v", i, err)
		}
	}
	if _, err := s.Append(ctx, tenant, owner, c.ID, text(provider.RoleUser, "x", epoch)); !errors.Is(err, conv.ErrFull) {
		t.Errorf("append past the cap = %v", err)
	}
}
