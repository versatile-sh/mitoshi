package server

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func postgresStatesForTest(t *testing.T, dsn string) *state.Stores {
	t.Helper()
	st, err := store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	pool, ok := store.PostgresPool(st)
	if !ok {
		t.Fatal("not a postgres store")
	}
	sealer, err := state.NewSealer([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	return state.NewPostgres(pool, sealer, state.NewLocalNotifier())
}
