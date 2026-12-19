package state_test

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func TestPostgresHoldsNoPlaintextTokenOrSessionID(t *testing.T) {
	s := postgresStores(t)
	ctx := context.Background()
	id, token := uid("sid-plain"), "gho_"+uid("token")
	sess := session(id)
	sess.Token = token
	if err := s.Sessions.Put(ctx, sess); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, os.Getenv("MITOSHI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	rows, err := conn.Query(ctx, `SELECT id, token_enc, data::text FROM sessions WHERE id = $1`, state.HashID(id))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var n int
	for rows.Next() {
		var rowID string
		var enc []byte
		var data string
		if err := rows.Scan(&rowID, &enc, &data); err != nil {
			t.Fatal(err)
		}
		n++
		if rowID == id || bytes.Contains(enc, []byte(token)) || bytes.Contains([]byte(data), []byte(token)) {
			t.Fatal("the sessions table holds a plaintext token or session id")
		}
	}
	if n != 1 {
		t.Fatalf("found %d rows by the hashed id", n)
	}
	var plain int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM sessions WHERE id = $1 OR position($2 in encode(token_enc, 'escape')) > 0`, id, token).Scan(&plain); err != nil || plain != 0 {
		t.Fatalf("plaintext rows = %d, %v", plain, err)
	}
}

func TestTwoReplicasShareOneDatabase(t *testing.T) {
	a, b := postgresStores(t), postgresStores(t)
	ctx := context.Background()
	id := uid("sid-shared")
	if err := a.Sessions.Put(ctx, session(id)); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := b.Sessions.Get(ctx, id, epoch); !ok {
		t.Fatal("a session created on replica A is unknown to replica B")
	}
	if _, ok, _ := b.Sessions.Delete(ctx, id); !ok {
		t.Fatal("delete on B failed")
	}
	if _, ok, _ := a.Sessions.Get(ctx, id, epoch); ok {
		t.Fatal("a session revoked on replica B is still valid on replica A")
	}
	delivery := uid("delivery")
	first, _ := a.Deliveries.Claim(ctx, delivery, epoch)
	second, _ := b.Deliveries.Claim(ctx, delivery, epoch)
	if !first || second {
		t.Fatalf("a duplicate delivery was applied on both replicas: %v %v", first, second)
	}
	sub, login := uid("sub"), uid("login")
	if err := a.Links.Bind(ctx, sub, login); err != nil {
		t.Fatal(err)
	}
	if err := b.Links.Bind(ctx, uid("sub"), login); err == nil {
		t.Fatal("replica B accepted a login already linked on A")
	}
}

func TestPostgresMCPCapIsEnforcedInSQL(t *testing.T) {
	s := postgresStores(t)
	ctx := context.Background()
	st, err := store.Open(os.Getenv("MITOSHI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	pool, _ := store.PostgresPool(st)
	if err := pool.InTx(ctx, "_system", func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM mcp_sessions`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	opened := 0
	for i := 0; i < 5; i++ {
		ok, err := s.MCP.Open(ctx, state.MCPSession{ID: uid("cap"), Owner: "o", ConnectedAt: at, Seen: at}, 3, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			opened++
		}
	}
	if opened != 3 {
		t.Fatalf("opened %d sessions under a cap of 3", opened)
	}
}
