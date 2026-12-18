package settings_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/settings"
	"github.com/versatile-sh/mitoshi/internal/store"
)

var seq atomic.Int64

func uid(prefix string) string {
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), seq.Add(1))
}

type backend struct {
	name string
	mk   func(t *testing.T) settings.Store
}

func postgresStore(t *testing.T) settings.Store {
	t.Helper()
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	st, err := store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	pool, ok := store.PostgresPool(st)
	if !ok {
		t.Fatal("not a postgres store")
	}
	return settings.NewPostgres(pool)
}

func backends() []backend {
	return []backend{
		{"memory", func(*testing.T) settings.Store { return settings.NewMemory(nil) }},
		{"postgres", postgresStore},
	}
}

func eachBackend(t *testing.T, fn func(t *testing.T, s settings.Store)) {
	t.Helper()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) { fn(t, b.mk(t)) })
	}
}

func scope() string { return uid("tenant") }

func TestEditInsertsTheNextVersion(t *testing.T) {
	eachBackend(t, func(t *testing.T, s settings.Store) {
		ctx, sc := context.Background(), scope()
		if _, ok, _ := s.Get(ctx, sc, settings.KeyAI); ok {
			t.Fatal("a document exists before any edit")
		}
		r1, err := s.Put(ctx, settings.Write{Scope: sc, Key: settings.KeyAI, Expected: 0, Body: []byte(`{"enabled":false}`), Actor: "alice"})
		if err != nil || r1.Version != 1 || r1.Actor != "alice" || r1.Digest == "" {
			t.Fatalf("first edit = %+v, %v", r1, err)
		}
		r2, err := s.Put(ctx, settings.Write{Scope: sc, Key: settings.KeyAI, Expected: 1, Body: []byte(`{"enabled":true}`), Actor: "bob"})
		if err != nil || r2.Version != 2 || r2.Digest == r1.Digest {
			t.Fatalf("second edit = %+v, %v", r2, err)
		}
		got, ok, _ := s.Get(ctx, sc, settings.KeyAI)
		if !ok || got.Version != 2 || !strings.Contains(string(got.Body), "true") {
			t.Fatalf("Get = %+v", got)
		}
		hist, _ := s.History(ctx, sc, settings.KeyAI, 0)
		if len(hist) != 2 || hist[0].Version != 2 || hist[1].Version != 1 {
			t.Fatalf("history = %+v", hist)
		}
		v, _ := s.Versions(ctx, sc, settings.KeyAI, settings.KeyPolling)
		if v[settings.KeyAI] != 2 || v[settings.KeyPolling] != 0 {
			t.Fatalf("versions = %v", v)
		}
	})
}

func TestStaleEditIsAConflict(t *testing.T) {
	eachBackend(t, func(t *testing.T, s settings.Store) {
		ctx, sc := context.Background(), scope()
		_, _ = s.Put(ctx, settings.Write{Scope: sc, Key: settings.KeyAI, Body: []byte(`{"a":1}`), Actor: "a"})
		if _, err := s.Put(ctx, settings.Write{Scope: sc, Key: settings.KeyAI, Expected: 0, Body: []byte(`{"a":2}`), Actor: "b"}); !errors.Is(err, settings.ErrConflict) {
			t.Fatalf("stale edit = %v", err)
		}
		if _, err := s.Put(ctx, settings.Write{Scope: sc, Key: settings.KeyAI, Expected: 5, Body: []byte(`{"a":2}`), Actor: "b"}); !errors.Is(err, settings.ErrConflict) {
			t.Fatalf("future edit = %v", err)
		}
	})
}

func TestTwoConcurrentEditsWithTheSameExpectedVersionHaveOneWinner(t *testing.T) {
	eachBackend(t, func(t *testing.T, s settings.Store) {
		ctx, sc := context.Background(), scope()
		var wins, conflicts atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 6; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := s.Put(ctx, settings.Write{Scope: sc, Key: settings.KeyPolling, Expected: 0, Body: []byte(fmt.Sprintf(`{"fast_s":%d}`, i+1)), Actor: "x"})
				switch {
				case err == nil:
					wins.Add(1)
				case errors.Is(err, settings.ErrConflict):
					conflicts.Add(1)
				default:
					t.Errorf("unexpected error: %v", err)
				}
			}()
		}
		wg.Wait()
		if wins.Load() != 1 || conflicts.Load() != 5 {
			t.Fatalf("wins=%d conflicts=%d, want 1 and 5", wins.Load(), conflicts.Load())
		}
	})
}

func TestRollbackCopiesAnOlderBodyAsANewVersion(t *testing.T) {
	eachBackend(t, func(t *testing.T, s settings.Store) {
		ctx, sc := context.Background(), scope()
		_, _ = s.Put(ctx, settings.Write{Scope: sc, Key: settings.KeyAI, Body: []byte(`{"v":"one"}`), Actor: "a"})
		_, _ = s.Put(ctx, settings.Write{Scope: sc, Key: settings.KeyAI, Expected: 1, Body: []byte(`{"v":"two"}`), Actor: "a"})
		var audited []int
		r, err := s.Rollback(ctx, sc, settings.KeyAI, 1, settings.Write{Expected: 2, Actor: "carol", Record: func(before, after settings.Record) error {
			audited = append(audited, before.Version, after.Version)
			return nil
		}})
		if err != nil || r.Version != 3 || !strings.Contains(string(r.Body), "one") || r.Actor != "carol" {
			t.Fatalf("Rollback = %+v, %v", r, err)
		}
		if len(audited) != 2 || audited[0] != 2 || audited[1] != 3 {
			t.Fatalf("audit hook saw %v", audited)
		}
		if _, err := s.Rollback(ctx, sc, settings.KeyAI, 9, settings.Write{Expected: 3}); !errors.Is(err, settings.ErrNotFound) {
			t.Fatalf("rollback to a missing version = %v", err)
		}
		if _, err := s.Rollback(ctx, sc, settings.KeyAI, 1, settings.Write{Expected: 1}); !errors.Is(err, settings.ErrConflict) {
			t.Fatalf("rollback on a stale version = %v", err)
		}
	})
}

func TestFailedAuditAbandonsTheEdit(t *testing.T) {
	eachBackend(t, func(t *testing.T, s settings.Store) {
		ctx, sc := context.Background(), scope()
		boom := errors.New("audit down")
		_, err := s.Put(ctx, settings.Write{Scope: sc, Key: settings.KeyAI, Body: []byte(`{"a":1}`), Actor: "a", Record: func(_, _ settings.Record) error { return boom }})
		if !errors.Is(err, boom) {
			t.Fatalf("Put = %v", err)
		}
		if _, ok, _ := s.Get(ctx, sc, settings.KeyAI); ok {
			t.Fatal("an edit outlived its failed audit")
		}
	})
}

func TestInvalidBodyIsRefusedByTheRegisteredValidator(t *testing.T) {
	eachBackend(t, func(t *testing.T, s settings.Store) {
		bad := errors.New("fast_s must be positive")
		s = settings.WithValidation(s, map[string]func(string, []byte) error{
			settings.KeyPolling: func(_ string, body []byte) error {
				if strings.Contains(string(body), `"fast_s":0`) {
					return bad
				}
				return nil
			},
		})
		ctx, sc := context.Background(), scope()
		if _, err := s.Put(ctx, settings.Write{Scope: sc, Key: settings.KeyPolling, Body: []byte(`{"fast_s":0}`), Actor: "a"}); !errors.Is(err, bad) {
			t.Fatalf("invalid body = %v", err)
		}
		if _, err := s.Put(ctx, settings.Write{Scope: sc, Key: settings.KeyPolling, Body: []byte(`[1]`), Actor: "a"}); err == nil {
			t.Fatal("a non-object body was accepted")
		}
		if _, err := s.Put(ctx, settings.Write{Scope: sc, Key: settings.KeyPolling, Body: []byte(`{"fast_s":2}`), Actor: "a"}); err != nil {
			t.Fatalf("valid body = %v", err)
		}
	})
}

func TestPutAllIsAtomic(t *testing.T) {
	eachBackend(t, func(t *testing.T, s settings.Store) {
		ctx, sc := context.Background(), scope()
		_, _ = s.Put(ctx, settings.Write{Scope: sc, Key: settings.KeyPolling, Body: []byte(`{"fast_s":1}`), Actor: "a"})
		_, err := s.PutAll(ctx, []settings.Write{
			{Scope: sc, Key: settings.KeyDetectors, Expected: 0, Body: []byte(`{"disable":[]}`), Actor: "a"},
			{Scope: sc, Key: settings.KeyPolling, Expected: 7, Body: []byte(`{"fast_s":2}`), Actor: "a"},
		})
		if !errors.Is(err, settings.ErrConflict) {
			t.Fatalf("PutAll = %v", err)
		}
		if _, ok, _ := s.Get(ctx, sc, settings.KeyDetectors); ok {
			t.Fatal("the first write of a failed batch was kept")
		}
	})
}

func TestTenantScopesAreIsolatedFromEachOther(t *testing.T) {
	eachBackend(t, func(t *testing.T, s settings.Store) {
		ctx := context.Background()
		a, b := scope(), scope()
		_, _ = s.Put(ctx, settings.Write{Scope: a, Key: settings.KeyAI, Body: []byte(`{"enabled":true}`), Actor: "a"})
		if _, ok, _ := s.Get(ctx, b, settings.KeyAI); ok {
			t.Fatal("tenant B read tenant A's setting")
		}
	})
}

func TestFileDocumentKeepsTheBindingsFileFormat(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "sub", "bindings.json")
	s := settings.NewFileDocument(path, settings.KeyBindings, nil)
	if _, ok, _ := s.Get(ctx, settings.GlobalScope, settings.KeyBindings); ok {
		t.Fatal("a missing file reported a document")
	}
	r, err := s.Put(ctx, settings.Write{Scope: settings.GlobalScope, Key: settings.KeyBindings, Body: []byte(`{"bindings":[{"provider":"github","role":"admin","github_org":"acme"}]}`), Actor: "a"})
	if err != nil || r.Version != 1 {
		t.Fatalf("Put = %+v, %v", r, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(raw), "{\n  \"bindings\": [") || !strings.HasSuffix(string(raw), "}\n") {
		t.Fatalf("file = %q, %v", raw, err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode = %v", info.Mode().Perm())
	}
	reopened := settings.NewFileDocument(path, settings.KeyBindings, nil)
	got, ok, err := reopened.Get(ctx, settings.GlobalScope, settings.KeyBindings)
	if err != nil || !ok || got.Version != 1 {
		t.Fatalf("reopened = %+v, %v, %v", got, ok, err)
	}
	if _, err := reopened.Put(ctx, settings.Write{Scope: settings.GlobalScope, Key: settings.KeyBindings, Expected: 0, Body: []byte(`{"bindings":[]}`)}); !errors.Is(err, settings.ErrConflict) {
		t.Fatalf("stale edit of a file = %v", err)
	}
	if _, err := reopened.History(ctx, settings.GlobalScope, settings.KeyBindings, 0); !errors.Is(err, settings.ErrUnsupported) {
		t.Fatalf("history of a file = %v", err)
	}
}

func TestAIPolicyStoreVersionsPerTenant(t *testing.T) {
	eachBackend(t, func(t *testing.T, s settings.Store) {
		ctx, tenant := context.Background(), scope()
		ps := settings.AIPolicy(s, func(context.Context) string { return "alice" })
		if cur, err := ps.Get(ctx, tenant); err != nil || cur.Version != 0 {
			t.Fatalf("default = %+v, %v", cur, err)
		}
		digest := func(set policy.Setting) string { return "d-" + set.Model }
		saved, err := ps.Put(ctx, tenant, 0, policy.Setting{Enabled: true, Provider: "p", Model: "m"}, digest, nil)
		if err != nil || saved.Version != 1 || saved.Digest != "d-m" || !saved.Setting.Enabled {
			t.Fatalf("Put = %+v, %v", saved, err)
		}
		if _, err := ps.Put(ctx, tenant, 0, policy.Setting{}, digest, nil); !errors.Is(err, policy.ErrConflict) {
			t.Fatalf("stale Put = %v", err)
		}
		boom := errors.New("audit down")
		if _, err := ps.Put(ctx, tenant, 1, policy.Setting{Model: "x"}, digest, func(_, _ policy.Versioned) error { return boom }); !errors.Is(err, boom) {
			t.Fatalf("failed record = %v", err)
		}
		if cur, _ := ps.Get(ctx, tenant); cur.Version != 1 {
			t.Fatalf("a write outlived its failed audit: %+v", cur)
		}
	})
}
