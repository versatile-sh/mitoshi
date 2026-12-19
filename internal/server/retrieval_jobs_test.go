package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/ai/retrieval"
	"github.com/versatile-sh/mitoshi/internal/platform/queue"
)

type embedProbe struct{ calls int }

func (e *embedProbe) ID() string            { return "probe" }
func (e *embedProbe) Dimensions(string) int { return 2 }
func (e *embedProbe) Embed(_ context.Context, _ string, in []string) ([][]float32, error) {
	e.calls++
	out := make([][]float32, len(in))
	for i := range out {
		out[i] = []float32{1, 2}
	}
	return out, nil
}

type emptyIndex struct{ ensured int }

func (e *emptyIndex) EnsureIndex(context.Context, retrieval.ModelRef) error { e.ensured++; return nil }
func (e *emptyIndex) PendingChunks(context.Context, string, retrieval.ModelRef, int) ([]retrieval.Chunk, error) {
	return nil, nil
}
func (e *emptyIndex) PutEmbeddings(context.Context, string, retrieval.ModelRef, []retrieval.Embedding) error {
	return nil
}
func (e *emptyIndex) PurgeStale(context.Context, string, retrieval.ModelRef) (int, error) {
	return 0, nil
}
func (e *emptyIndex) Tenants(context.Context, int) ([]string, error) { return []string{"acme"}, nil }

func testRetrievalRuntime(locality provider.Locality) (*retrievalRuntime, *emptyIndex) {
	idx := &emptyIndex{}
	ref := retrieval.ModelRef{Model: "m1", Dim: 2}
	rt := &retrievalRuntime{
		queue: queue.NewLocal(queue.Config{}),
		entry: provider.Entry{ID: "emb", Locality: locality},
		log:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	rt.indexer = &retrieval.Indexer{Store: idx, Embedder: &embedProbe{}, Ref: ref, Allow: rt.allowTenant}
	return rt, idx
}

func TestEmbeddingNeedsTheTenantToOptInAndAnExternalProviderNeedsTheLogExcerptsClass(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	put := func(st policy.Store, s policy.Setting) {
		t.Helper()
		if _, err := st.Put(ctx, "acme", 0, s, func(policy.Setting) string { return "d" }, nil); err != nil {
			t.Fatal(err)
		}
	}
	external, _ := testRetrievalRuntime(provider.External)
	if external.allowTenant(ctx, "acme") {
		t.Fatal("embedding ran before the tenant policy store was ready")
	}
	st := policy.NewMemoryStore()
	external.setPolicy(st)
	if external.allowTenant(ctx, "acme") {
		t.Fatal("a tenant that never opted in was embedded")
	}
	put(st, policy.Setting{Enabled: true, Provider: "emb", Model: "m1"})
	if external.allowTenant(ctx, "acme") {
		t.Fatal("log text left the network without the log_excerpts class")
	}
	st2 := policy.NewMemoryStore()
	external.setPolicy(st2)
	put(st2, policy.Setting{Enabled: true, Provider: "emb", Model: "m1", Classes: []policy.Class{policy.ClassLogExcerpts}})
	if !external.allowTenant(ctx, "acme") {
		t.Fatal("a tenant that ticked log_excerpts was refused")
	}
	private, _ := testRetrievalRuntime(provider.Private)
	st3 := policy.NewMemoryStore()
	private.setPolicy(st3)
	put(st3, policy.Setting{Enabled: true, Provider: "emb", Model: "m1"})
	if !private.allowTenant(ctx, "acme") {
		t.Fatal("a private provider needs no class")
	}
}

func TestEmbedJobsWaitForThePolicyStoreAndIgnoreAStaleModel(t *testing.T) {
	t.Parallel()
	rt, idx := testRetrievalRuntime(provider.Private)
	raw := func(model string, dim int) queue.Job {
		b, _ := json.Marshal(embedPayload{Model: model, Dim: dim})
		return queue.Job{Tenant: "acme", Payload: b}
	}
	if err := rt.handleEmbed(context.Background(), raw("m1", 2)); !errors.Is(err, errPolicyNotReady) {
		t.Fatalf("err = %v, want a retryable not-ready error", err)
	}
	if err := rt.handleFanout(context.Background(), raw("m1", 2)); !errors.Is(err, errPolicyNotReady) {
		t.Fatalf("fan-out err = %v", err)
	}
	rt.setPolicy(policy.NewMemoryStore())
	if err := rt.handleEmbed(context.Background(), raw("old-model", 9)); err != nil || idx.ensured != 0 {
		t.Fatalf("a job of a replaced model ran: err=%v ensured=%d", err, idx.ensured)
	}
	if err := rt.handleEmbed(context.Background(), queue.Job{Tenant: "acme", Payload: []byte("{")}); !queue.IsPermanent(err) {
		t.Fatalf("a malformed payload must not retry: %v", err)
	}
}
