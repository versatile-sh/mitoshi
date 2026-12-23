package state_test

import (
	"bytes"
	"context"
	"errors"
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
	if err := a.Links.Bind(ctx, link("company", sub, login)); err != nil {
		t.Fatal(err)
	}
	if err := b.Links.Bind(ctx, link("company", uid("sub"), login)); err == nil {
		t.Fatal("replica B accepted a login already linked on A")
	}
}

func TestPostgresALinkFromBeforeItsIssuerKeepsItsPromise(t *testing.T) {
	s := postgresStores(t)
	ctx := context.Background()
	st, err := store.Open(os.Getenv("MITOSHI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	pool, _ := store.PostgresPool(st)
	sub, login := uid("sub"), uid("login")
	if err := pool.InTx(ctx, "_system", func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO identity_links (sub, login, created_at) VALUES ($1, $2, $3)`, sub, login, epoch)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, issuer := range []string{"company", "partner"} {
		if err := s.Links.Bind(ctx, link(issuer, sub, uid("other"))); !errors.Is(err, state.ErrSubjectLinked) {
			t.Fatalf("a second GitHub account through %s: %v", issuer, err)
		}
	}
	if err := s.Links.Bind(ctx, link("company", uid("sub"), login)); !errors.Is(err, state.ErrLoginTaken) {
		t.Fatalf("the account of an old link went to somebody else: %v", err)
	}
	if err := s.Links.Bind(ctx, link("company", sub, login)); err != nil {
		t.Fatalf("the person of an old link signs in again: %v", err)
	}
	list, err := s.Links.Find(ctx, state.LinkQuery{Login: login})
	if err != nil || len(list) != 1 || list[0].Issuer != "company" || !list[0].Since.Equal(epoch) {
		t.Fatalf("links = %+v %v, want the old one with its issuer", list, err)
	}
	if err := s.Links.Bind(ctx, link("partner", sub, uid("other"))); err != nil {
		t.Fatalf("the same subject at another provider: %v", err)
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
