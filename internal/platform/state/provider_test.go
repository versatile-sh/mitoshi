package state_test

import (
	"context"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func providerSession(id, provider, sid, sub string, opened time.Time) state.Session {
	s := session(id)
	s.Provider, s.ProviderSID, s.Sub, s.Opened, s.Hint = provider, sid, sub, opened, "id-token-"+id
	return s
}

func TestSessionKeepsTheProviderSessionAndItsToken(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		id, next := uid("p"), uid("n")
		in := providerSession(id, "okta", "sid-1", "sub-1", epoch)
		if err := s.Sessions.Put(ctx, in); err != nil {
			t.Fatal(err)
		}
		same := func(got state.Session) bool {
			return got.Provider == "okta" && got.ProviderSID == "sid-1" && got.Hint == in.Hint && got.Opened.Equal(epoch)
		}
		if got, ok, err := s.Sessions.Get(ctx, id, epoch); err != nil || !ok || !same(got) {
			t.Fatalf("Get = %+v, %v, %v", got, ok, err)
		}
		moved := in
		moved.ID = next
		if ok, err := s.Sessions.Rotate(ctx, id, moved, epoch.Add(time.Minute)); err != nil || !ok {
			t.Fatalf("Rotate = %v, %v", ok, err)
		}
		if got, ok, _ := s.Sessions.Get(ctx, id, epoch); !ok || got.ID != next || !same(got) {
			t.Fatalf("after the rotation = %+v, %v", got, ok)
		}
		rows, err := s.Sessions.List(ctx, epoch)
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(rows, func(r state.Session) bool { return r.Hint != "" || r.Token != "" }) {
			t.Fatal("the list hands out a token")
		}
		if gone, ok, _ := s.Sessions.Delete(ctx, next); !ok || gone.Hint != "" || gone.Token != "" {
			t.Fatalf("Delete = %+v, %v", gone, ok)
		}
	})
}

func TestEndAtProvider(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		okta, sub := uid("okta"), uid("sub")
		rows := map[string]state.Session{
			"phone":       providerSession(uid("a"), okta, "sid-phone", sub, epoch),
			"laptop":      providerSession(uid("b"), okta, "sid-laptop", sub, epoch),
			"no sid":      providerSession(uid("c"), okta, "", sub, epoch),
			"later":       providerSession(uid("d"), okta, "sid-phone", sub, epoch.Add(time.Hour)),
			"other":       providerSession(uid("e"), okta, "sid-other", uid("other"), epoch),
			"elsewhere":   providerSession(uid("f"), uid("google"), "sid-phone", sub, epoch),
			"for a token": providerSession(uid("g"), "", "", sub, epoch),
		}
		live := func() string {
			var names []string
			for name, row := range rows {
				if _, ok, err := s.Sessions.Get(ctx, row.ID, epoch); err != nil {
					t.Fatal(err)
				} else if ok {
					names = append(names, name)
				}
			}
			slices.Sort(names)
			return strings.Join(names, ", ")
		}
		end := func(e state.ProviderEnd, want int, left string) {
			t.Helper()
			gone, err := s.Sessions.EndAtProvider(ctx, e)
			if err != nil || len(gone) != want {
				t.Fatalf("%+v ended %d sessions, want %d (%v)", e, len(gone), want, err)
			}
			if got := live(); got != left {
				t.Fatalf("%+v left %q, want %q", e, got, left)
			}
		}
		for _, row := range rows {
			row.Exp = epoch.Add(3 * time.Hour)
			if err := s.Sessions.Put(ctx, row); err != nil {
				t.Fatal(err)
			}
		}
		all := "elsewhere, for a token, laptop, later, no sid, other, phone"
		end(state.ProviderEnd{}, 0, all)
		end(state.ProviderEnd{SID: "sid-phone", Subject: sub, Before: epoch}, 0, all)
		end(state.ProviderEnd{Provider: okta, Before: epoch}, 0, all)
		end(state.ProviderEnd{Provider: okta, SID: "sid-phone", Subject: sub, Before: epoch}, 2, "elsewhere, for a token, laptop, later, other")
		end(state.ProviderEnd{Provider: okta, Subject: sub, Before: epoch}, 1, "elsewhere, for a token, later, other")
	})
}

func TestLoginStateCarriesItsTarget(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		id := uid("logout")
		want := state.LoginState{Kind: "logout", Target: "https://idp.example.com/logout?id_token_hint=x"}
		if err := s.Logins.Put(ctx, id, want, epoch.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		if got, ok, err := s.Logins.Take(ctx, id, epoch); err != nil || !ok || got != want {
			t.Fatalf("Take = %+v, %v, %v", got, ok, err)
		}
	})
}

func TestPostgresSealsTheHintAndFollowsTheKeyRing(t *testing.T) {
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	st, err := store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	pool, _ := store.PostgresPool(st)
	oldKey, newKey := []byte(strings.Repeat("o", 32)), []byte(strings.Repeat("n", 32))
	ring := [][]byte{oldKey}
	seal, err := state.NewRingSealer(func() [][]byte { return ring })
	if err != nil {
		t.Fatal(err)
	}
	s := state.NewPostgres(pool, seal, state.NewLocalNotifier())
	ctx := context.Background()
	id := uid("ring")
	if err := s.Sessions.Put(ctx, providerSession(id, "okta", "sid", "sub", epoch)); err != nil {
		t.Fatal(err)
	}
	read := func(want bool, when string) {
		t.Helper()
		got, ok, err := s.Sessions.Get(ctx, id, epoch)
		if err != nil || ok != want || (want && (got.Token != "gho_"+id || got.Hint != "id-token-"+id)) {
			t.Fatalf("%s: found=%v err=%v", when, ok, err)
		}
	}
	read(true, "before the rotation")
	ring = [][]byte{newKey, oldKey}
	read(true, "with both keys")
	if err := s.Sessions.Put(ctx, providerSession(id, "okta", "sid", "sub", epoch)); err != nil {
		t.Fatal(err)
	}
	ring = [][]byte{newKey}
	read(true, "sealed again under the new key")
	ring = [][]byte{[]byte(strings.Repeat("x", 32))}
	read(false, "without its key")
}

func TestAChangedKeyTakesOverWhatNobodyUsed(t *testing.T) {
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	st, err := store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	pool, _ := store.PostgresPool(st)
	key := func(c string) []byte { return []byte(strings.Repeat(c, 32)) }
	ring := [][]byte{key("o")}
	seal, err := state.NewRingSealer(func() [][]byte { return ring })
	if err != nil {
		t.Fatal(err)
	}
	s := state.NewPostgres(pool, seal, state.NewLocalNotifier())
	const many = 205
	base := uid("unused")
	name := func(i int) string { return base + "-" + strconv.Itoa(i) }
	for i := range many {
		if err := s.Sessions.Put(t.Context(), providerSession(name(i), "okta", "sid", "sub", epoch)); err != nil {
			t.Fatal(err)
		}
	}
	bare := uid("without")
	if err := s.Sessions.Put(t.Context(), state.Session{ID: bare, Login: "bare", Exp: epoch.Add(time.Hour), Seen: epoch}); err != nil {
		t.Fatal(err)
	}
	broken := uid("broken")
	if err := s.Sessions.Put(t.Context(), providerSession(broken, "okta", "sid", "sub", epoch)); err != nil {
		t.Fatal(err)
	}
	if err := pool.InTx(t.Context(), "_system", func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), "UPDATE sessions SET token_enc = set_byte(token_enc, 30, get_byte(token_enc, 30) # 1) WHERE id = $1", state.HashID(broken))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	found := func(id string) (state.Session, bool) {
		got, ok, err := s.Sessions.Get(t.Context(), id, epoch)
		if err != nil {
			t.Fatal(err)
		}
		return got, ok
	}

	ring = [][]byte{key("n"), key("o")}
	for range 2 {
		if _, err := s.Sessions.Sweep(t.Context(), epoch); err != nil {
			t.Fatal(err)
		}
	}
	left := -1
	if err := pool.InTx(t.Context(), "_system", func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), "SELECT count(*) FROM sessions WHERE id = $1", state.HashID(broken)).Scan(&left)
	}); err != nil || left != 0 {
		t.Errorf("a session whose token cannot be read stays in the way of the others: %d rows, %v", left, err)
	}
	ring = [][]byte{key("n")}
	for i := range many {
		if got, ok := found(name(i)); !ok || got.Token != "gho_"+name(i) || got.Hint != "id-token-"+name(i) {
			t.Fatalf("the access %d of %d went with the old key: found=%v", i, many, ok)
		}
	}
	if got, ok := found(bare); !ok || got.Token != "" {
		t.Errorf("a session without a token: found=%v", ok)
	}
	if _, ok := found(broken); ok {
		t.Error("a session whose token was changed in the database is served")
	}
}
