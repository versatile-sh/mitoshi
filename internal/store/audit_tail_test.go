package store

import (
	"context"
	"testing"
	"time"
)

func tailOf(t *testing.T, s any) AuditTail {
	t.Helper()
	tail, ok := s.(AuditTail)
	if !ok {
		t.Fatal("the backend is no AuditTail")
	}
	return tail
}

func TestAuditTailNamesTheEndOfEveryChain(t *testing.T) {
	t.Parallel()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			s := b.open(t)
			defer func() { _ = s.Close() }()
			tail, ctx := tailOf(t, s), context.Background()
			one, two := freshOwner(), freshOwner()
			seedAudit(t, s, one, 3, base)
			seedAudit(t, s, two, 5, base)
			heads, err := tail.AuditHeads(ctx)
			must(t, err)
			for tenant, n := range map[string]int{one: 3, two: 5} {
				rows, err := tail.ScanAudit(ctx, tenant, 0, false, 10)
				must(t, err)
				if len(rows) != n || heads[tenant].Seq != rows[n-1].Seq || heads[tenant].Hash != rows[n-1].Hash {
					t.Fatalf("%s: head = %+v, last of %d rows = %+v", tenant, heads[tenant], len(rows), rows[len(rows)-1])
				}
				late, err := tail.AuditBacklog(ctx, tenant, rows[0].Seq)
				must(t, err)
				if late.Rows != n-1 || !late.Oldest.Equal(rows[1].T) {
					t.Fatalf("%s: backlog = %+v", tenant, late)
				}
				none, err := tail.AuditBacklog(ctx, tenant, heads[tenant].Seq)
				must(t, err)
				if none.Rows != 0 || !none.Oldest.IsZero() {
					t.Fatalf("%s: backlog at the end = %+v", tenant, none)
				}
			}
		})
	}
}

func TestAuditMarksMoveOnlyFromWhereTheyStand(t *testing.T) {
	t.Parallel()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			s := b.open(t)
			defer func() { _ = s.Close() }()
			tail, ctx := tailOf(t, s), context.Background()
			stream, other, at := freshOwner(), freshOwner(), base.Truncate(time.Microsecond)
			mark := func(stream string, was, seq int64) bool {
				t.Helper()
				ok, err := tail.MarkAudit(ctx, stream, "acme", was, AuditMark{Seq: seq, Hash: "h", At: at, Note: "n"})
				must(t, err)
				return ok
			}
			if !mark(stream, 0, 10) || !mark(stream, 10, 20) {
				t.Fatal("a mark that moves on is refused")
			}
			if mark(stream, 10, 30) {
				t.Fatal("a writer that is late moved the mark")
			}
			if !mark(other, 0, 1) {
				t.Fatal("two streams share a mark")
			}
			got, err := tail.AuditMarks(ctx, stream)
			must(t, err)
			if len(got) != 1 || got["acme"].Seq != 20 || got["acme"].Hash != "h" || got["acme"].Note != "n" || !got["acme"].At.Equal(at) {
				t.Fatalf("marks = %+v", got)
			}
			if !mark(stream, 20, 0) {
				t.Fatal("a mark cannot go back to the start")
			}
		})
	}
}

func TestFileAuditMarksSurviveAReopen(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	first := mustOpen(t, "file:"+dir)
	if ok, err := tailOf(t, first).MarkAudit(context.Background(), "siem", "acme", 0, AuditMark{Seq: 7, Hash: "h"}); err != nil || !ok {
		t.Fatal(ok, err)
	}
	must(t, first.Close())
	again, err := tailOf(t, mustOpen(t, "file:"+dir)).AuditMarks(context.Background(), "siem")
	if err != nil || again["acme"].Seq != 7 {
		t.Fatalf("marks = %+v, %v", again, err)
	}
}
