package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func preferenceStores(t *testing.T) map[string]Preferences {
	t.Helper()
	out := map[string]Preferences{}
	for name, dsn := range map[string]string{"memory": "memory", "file": "file:" + t.TempDir()} {
		p, ok := mustOpen(t, dsn).(Preferences)
		if !ok {
			t.Fatalf("%s store has no preferences", name)
		}
		out[name] = p
	}
	return out
}

func TestPreferencesRoundTripPerUser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for name, p := range preferenceStores(t) {
		t.Run(name, func(t *testing.T) {
			if _, found, err := p.GetPreferences(ctx, "github\x00alice"); err != nil || found {
				t.Fatalf("empty store: found=%v err=%v", found, err)
			}
			must(t, p.PutPreferences(ctx, "github\x00alice", []byte(`{"org":"a"}`)))
			must(t, p.PutPreferences(ctx, "github\x00bob", []byte(`{"org":"b"}`)))
			a, found, err := p.GetPreferences(ctx, "github\x00alice")
			if err != nil || !found || string(a) != `{"org":"a"}` {
				t.Fatalf("alice: %q found=%v err=%v", a, found, err)
			}
			b, _, _ := p.GetPreferences(ctx, "github\x00bob")
			if string(b) != `{"org":"b"}` {
				t.Fatalf("bob: %q", b)
			}
			if _, found, _ := p.GetPreferences(ctx, "github\x00carol"); found {
				t.Fatal("a user who saved nothing must see nothing")
			}
			must(t, p.PutPreferences(ctx, "github\x00alice", []byte(`{"org":"c"}`)))
			a, _, _ = p.GetPreferences(ctx, "github\x00alice")
			if string(a) != `{"org":"c"}` {
				t.Fatalf("overwrite: %q", a)
			}
		})
	}
}

func TestPreferencesRefuseBadUsersAndDocuments(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for name, p := range preferenceStores(t) {
		t.Run(name, func(t *testing.T) {
			if err := p.PutPreferences(ctx, "", []byte(`{}`)); err != ErrInvalidUser {
				t.Fatalf("empty user: %v", err)
			}
			if _, _, err := p.GetPreferences(ctx, strings.Repeat("u", maxUserLen+1)); err != ErrInvalidUser {
				t.Fatalf("long user: %v", err)
			}
			for _, doc := range []string{``, `[]`, `null`, `"x"`, `{`, `{"a":"` + strings.Repeat("x", 70<<10) + `"}`} {
				if err := p.PutPreferences(ctx, "u", []byte(doc)); err != ErrInvalidPreferences {
					t.Fatalf("doc %.20q: %v", doc, err)
				}
			}
		})
	}
}

func TestPreferencesFileNeverNamesTheUser(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p, ok := mustOpen(t, "file:"+dir).(Preferences)
	if !ok {
		t.Fatal("file store has no preferences")
	}
	must(t, p.PutPreferences(context.Background(), "github\x00../../etc/passwd", []byte(`{}`)))
	entries, err := os.ReadDir(filepath.Join(dir, preferencesDir))
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %v err = %v", entries, err)
	}
	key, _ := UserKey("github\x00../../etc/passwd")
	if entries[0].Name() != key+".json" || strings.Contains(entries[0].Name(), "passwd") {
		t.Fatalf("file = %s", entries[0].Name())
	}
}

func TestPreferencesDirectoryDoesNotCountAsARepository(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	st := mustOpen(t, "file:"+dir)
	p, ok := st.(Preferences)
	if !ok {
		t.Fatal("file store has no preferences")
	}
	must(t, p.PutPreferences(context.Background(), "u", []byte(`{}`)))
	if n, err := st.Prune(context.Background(), base); err != nil || n != 0 {
		t.Fatalf("prune = %d, %v", n, err)
	}
}

func TestUserKeyIsOpaqueAndStable(t *testing.T) {
	t.Parallel()
	a, err := UserKey("github\x00alice")
	if err != nil || len(a) != 64 || strings.Contains(a, "alice") {
		t.Fatalf("key = %q err = %v", a, err)
	}
	b, _ := UserKey("github\x00alice")
	c, _ := UserKey("github\x00bob")
	if a != b || a == c {
		t.Fatal("keys must be deterministic and distinct per user")
	}
}

func TestPostgresUserACannotReadUserB(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	a, b := freshOwner(), freshOwner()
	must(t, p.PutPreferences(ctx, a, []byte(`{"org":"a"}`)))
	must(t, p.PutPreferences(ctx, b, []byte(`{"org":"b"}`)))
	keyA, _ := UserKey(a)
	keyB, _ := UserKey(b)
	n := -1
	must(t, p.withUser(ctx, keyA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(*) FROM user_preferences").Scan(&n)
	}))
	if n != 1 {
		t.Fatalf("user A sees %d rows, want only their own", n)
	}
	must(t, p.withUser(ctx, keyA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(*) FROM user_preferences WHERE user_key = $1", keyB).Scan(&n)
	}))
	if n != 0 {
		t.Fatalf("user A sees %d rows of user B", n)
	}
}

func TestPostgresNoUserSeesNothingAndCannotWrite(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	must(t, p.PutPreferences(ctx, freshOwner(), []byte(`{}`)))
	n := -1
	must(t, p.pool.QueryRow(ctx, "SELECT count(*) FROM user_preferences").Scan(&n))
	if n != 0 {
		t.Fatalf("a session with no user sees %d rows", n)
	}
	key, _ := UserKey("someone")
	other, _ := UserKey("someone-else")
	err := p.withUser(ctx, key, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO user_preferences (user_key, data) VALUES ($1, '{}')", other)
		return err
	})
	if err == nil {
		t.Fatal("writing another user's row must be rejected by row-level security")
	}
}

func TestEveryStoreImplementsPreferences(t *testing.T) {
	t.Parallel()
	var _ Preferences = (*memory)(nil)
	var _ Preferences = (*fileStore)(nil)
	var _ Preferences = (*postgres)(nil)
}
