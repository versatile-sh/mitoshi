package retrieval

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
)

type memIndex struct {
	mu       sync.Mutex
	chunks   []Chunk
	rows     map[string]ModelRef
	vectors  map[string][]float32
	purged   []ModelRef
	ensured  []ModelRef
	tenants  []string
	putCalls int
}

func newMemIndex(chunks ...Chunk) *memIndex {
	return &memIndex{chunks: chunks, rows: map[string]ModelRef{}, vectors: map[string][]float32{}}
}

func chunkID(c ChunkRef, ref ModelRef) string {
	return strings.Join([]string{c.Repo, string(rune('a' + c.Seq)), ref.Model}, "|")
}

func (m *memIndex) EnsureIndex(_ context.Context, ref ModelRef) error {
	m.ensured = append(m.ensured, ref)
	return nil
}

func (m *memIndex) PendingChunks(_ context.Context, _ string, ref ModelRef, limit int) ([]Chunk, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Chunk
	for _, c := range m.chunks {
		if _, done := m.rows[chunkID(c.ChunkRef, ref)]; !done && len(out) < limit {
			out = append(out, c)
		}
	}
	return out, nil
}

func (m *memIndex) PutEmbeddings(_ context.Context, _ string, ref ModelRef, rows []Embedding) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.putCalls++
	for _, r := range rows {
		m.rows[chunkID(r.ChunkRef, ref)] = ref
		m.vectors[chunkID(r.ChunkRef, ref)] = r.Vector
	}
	return nil
}

func (m *memIndex) PurgeStale(_ context.Context, _ string, ref ModelRef) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.purged = append(m.purged, ref)
	n := 0
	for id, r := range m.rows {
		if r != ref {
			delete(m.rows, id)
			delete(m.vectors, id)
			n++
		}
	}
	return n, nil
}

func (m *memIndex) Tenants(context.Context, int) ([]string, error) { return m.tenants, nil }

func chunks(n int) []Chunk {
	out := make([]Chunk, n)
	for i := range out {
		out[i] = Chunk{ChunkRef: ChunkRef{Repo: "acme/a", RunID: 1, Attempt: 1, JobID: 1, Seq: i, T: epoch}, Text: "line " + strings.Repeat("x", i)}
	}
	return out
}

func TestEmbedTenantEmbedsRedactedTextOnly(t *testing.T) {
	t.Parallel()
	secret := "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	idx := newMemIndex(Chunk{ChunkRef: ChunkRef{Repo: "acme/a", Seq: 1, T: epoch}, Text: "push failed token=" + secret})
	emb := &fakeEmbedder{dim: 4}
	ix := &Indexer{Store: idx, Embedder: emb, Ref: ModelRef{Model: "m1", Dim: 4}}
	more, err := ix.EmbedTenant(context.Background(), "acme")
	if err != nil || more {
		t.Fatalf("more = %v, err = %v", more, err)
	}
	for _, call := range emb.calls {
		for _, text := range call {
			if strings.Contains(text, secret) {
				t.Fatalf("the embedder received the raw secret: %q", text)
			}
		}
	}
	if len(idx.rows) != 1 || len(idx.ensured) != 1 || len(idx.purged) != 1 {
		t.Fatalf("rows=%d ensured=%d purged=%d", len(idx.rows), len(idx.ensured), len(idx.purged))
	}
}

func TestEmbedTenantStopsAfterMaxBatchesAndReportsMore(t *testing.T) {
	t.Parallel()
	idx := newMemIndex(chunks(10)...)
	ix := &Indexer{Store: idx, Embedder: &fakeEmbedder{dim: 2}, Ref: ModelRef{Model: "m", Dim: 2}, Batch: 3, MaxBatches: 2}
	more, err := ix.EmbedTenant(context.Background(), "acme")
	if err != nil || !more || len(idx.rows) != 6 {
		t.Fatalf("more = %v err = %v rows = %d", more, err, len(idx.rows))
	}
	for range 2 {
		if _, err := ix.EmbedTenant(context.Background(), "acme"); err != nil {
			t.Fatal(err)
		}
	}
	if len(idx.rows) != 10 || len(idx.ensured) != 1 {
		t.Fatalf("rows = %d, EnsureIndex calls = %d", len(idx.rows), len(idx.ensured))
	}
}

func TestEmbedTenantRefusesAWrongDimensionAndStoresNothing(t *testing.T) {
	t.Parallel()
	idx := newMemIndex(chunks(3)...)
	ix := &Indexer{Store: idx, Embedder: &fakeEmbedder{dim: 5}, Ref: ModelRef{Model: "m", Dim: 4}}
	if _, err := ix.EmbedTenant(context.Background(), "acme"); !errors.Is(err, ErrDimension) {
		t.Fatalf("err = %v", err)
	}
	if idx.putCalls != 0 || len(idx.rows) != 0 {
		t.Fatalf("a vector of the wrong size was stored: %d rows", len(idx.rows))
	}
}

func TestAModelChangeReEmbedsEverythingAndNeverMixesDimensions(t *testing.T) {
	t.Parallel()
	idx := newMemIndex(chunks(4)...)
	old := &Indexer{Store: idx, Embedder: &fakeEmbedder{dim: 3}, Ref: ModelRef{Model: "old", Dim: 3}}
	if _, err := old.EmbedTenant(context.Background(), "acme"); err != nil {
		t.Fatal(err)
	}
	next := &Indexer{Store: idx, Embedder: &fakeEmbedder{dim: 6}, Ref: ModelRef{Model: "new", Dim: 6}}
	pending, _ := idx.PendingChunks(context.Background(), "acme", next.Ref, 100)
	if len(pending) != 4 {
		t.Fatalf("after a model change %d chunks are pending, want all 4", len(pending))
	}
	if _, err := next.EmbedTenant(context.Background(), "acme"); err != nil {
		t.Fatal(err)
	}
	for id, v := range idx.vectors {
		ref := idx.rows[id]
		if ref != next.Ref || len(v) != 6 {
			t.Fatalf("row %s keeps ref %+v with %d dimensions", id, ref, len(v))
		}
	}
	if len(idx.rows) != 4 || idx.purged[len(idx.purged)-1] != next.Ref {
		t.Fatalf("rows = %d, last purge = %+v", len(idx.rows), idx.purged)
	}
}

func TestEmbedTenantHonoursTheTenantGateAndRefusesBadTenants(t *testing.T) {
	t.Parallel()
	idx := newMemIndex(chunks(2)...)
	emb := &fakeEmbedder{dim: 2}
	ix := &Indexer{Store: idx, Embedder: emb, Ref: ModelRef{Model: "m", Dim: 2}, Allow: func(context.Context, string) bool { return false }}
	if more, err := ix.EmbedTenant(context.Background(), "acme"); err != nil || more || len(emb.calls) != 0 {
		t.Fatalf("a denied tenant was embedded: more=%v err=%v calls=%d", more, err, len(emb.calls))
	}
	for _, tenant := range []string{"*", "", "_system"} {
		if _, err := ix.EmbedTenant(context.Background(), tenant); !errors.Is(err, ErrTenant) {
			t.Errorf("tenant %q: err = %v", tenant, err)
		}
	}
}
