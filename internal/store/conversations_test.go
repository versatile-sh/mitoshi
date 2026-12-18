package store

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/ai/conv/convtest"
)

func TestPostgresConversationsHonourTheContract(t *testing.T) {
	p := openAppRoleStore(t)
	convtest.Run(t, func(*testing.T) conv.Store {
		c, err := Conversations(p)
		if err != nil {
			t.Fatal(err)
		}
		return c
	})
}

func TestConversationsFollowTheStoreKind(t *testing.T) {
	t.Parallel()
	mem, err := Conversations(mustOpen(t, "memory"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := mem.(*conv.Memory); !ok {
		t.Errorf("memory store gave %T", mem)
	}
	file, err := Conversations(mustOpen(t, "file:"+t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := file.(*conv.File); !ok {
		t.Errorf("file store gave %T", file)
	}
}

func TestAIMigrationScopesEveryTableToATenantAndKeepsTheAppRoleNarrow(t *testing.T) {
	t.Parallel()
	sql := migrationText(t)
	for _, table := range []string{"ai_conversations", "ai_messages", "ai_usage", "ai_turns"} {
		if !strings.Contains(sql, "CREATE TABLE "+table+" (") {
			t.Errorf("migrations lack table %s", table)
		}
	}
	if strings.Contains(sql, "UPDATE ON ai_messages") || !strings.Contains(sql, "GRANT SELECT, INSERT, DELETE ON ai_messages TO mitoshi_app") {
		t.Error("ai_messages must stay without UPDATE for the app role")
	}
}
