package conv_test

import (
	"context"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/ai/conv/convtest"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
)

func TestMemoryStoreHonoursTheContract(t *testing.T) {
	t.Parallel()
	convtest.Run(t, func(*testing.T) conv.Store { return conv.NewMemory() })
}

func TestFileStoreHonoursTheContract(t *testing.T) {
	t.Parallel()
	convtest.Run(t, func(t *testing.T) conv.Store {
		f, err := conv.NewFile(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return f
	})
}

func TestFileStoreSurvivesARestart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ctx := context.Background()
	first, err := conv.NewFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	c := conv.Conversation{ID: conv.NewID(), Tenant: "acme", Owner: "42/alice", Title: "t", CreatedAt: at, UpdatedAt: at}
	if err := first.Create(ctx, c); err != nil {
		t.Fatal(err)
	}
	m := conv.Message{Role: provider.RoleAssistant, Parts: []conv.Part{{Type: conv.PartText, Text: "hi"}}, ProviderBlocks: []byte(`[{"type":"text"}]`), CreatedAt: at}
	if _, err := first.Append(ctx, "acme", "42/alice", c.ID, m); err != nil {
		t.Fatal(err)
	}
	if err := first.Add(ctx, conv.Usage{Tenant: "acme", User: "42/alice", Day: at, Model: "m", CostMicroUSD: 9}); err != nil {
		t.Fatal(err)
	}
	second, err := conv.NewFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	msgs, err := second.Messages(ctx, "acme", "42/alice", c.ID)
	if err != nil || len(msgs) != 1 || string(msgs[0].ProviderBlocks) != `[{"type":"text"}]` {
		t.Fatalf("messages after restart = %+v, %v", msgs, err)
	}
	if got, _ := second.Spent(ctx, "acme", "42/alice", at); got.UserMicroUSD != 9 {
		t.Errorf("spent after restart = %+v", got)
	}
	if _, ok, _ := second.Get(ctx, "acme", "43/bob", c.ID); ok {
		t.Error("owner scoping lost after restart")
	}
}

func TestTitleCutsOnARuneBoundary(t *testing.T) {
	t.Parallel()
	long := ""
	for range 200 {
		long += "é"
	}
	got := conv.Title("line one\nline two " + long)
	if len(got) > conv.MaxTitle || got[:8] != "line one" || got[8] != ' ' {
		t.Errorf("title = %q (%d bytes)", got, len(got))
	}
	for _, r := range got {
		if r == '�' {
			t.Fatal("title cut inside a rune")
		}
	}
}
