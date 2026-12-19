package platformrt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync/atomic"

	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/ai/retrieval"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
	"github.com/versatile-sh/mitoshi/internal/platform/queue"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	kindEmbedTenant = "retrieval.embed"
	kindEmbedFanout = "retrieval.fanout"
	maxEmbedRounds  = 100000
)

var errPolicyNotReady = errors.New("retrieval: tenant policy is not ready")

type embedPayload struct {
	Model string `json:"model"`
	Dim   int    `json:"dim"`
	Round int    `json:"round"`
}

// RetrievalRuntime enqueues and runs the embedding jobs of the AI retrieval index.
type RetrievalRuntime struct {
	Searcher *retrieval.Searcher
	indexer  *retrieval.Indexer
	store    store.RetrievalStore
	queue    queue.Queue
	entry    provider.Entry
	policy   atomic.Pointer[policy.Store]
	log      *slog.Logger
}

// NewRetrieval builds the retrieval runtime and registers its queue handlers.
func NewRetrieval(cfg policy.Operator, set *provider.Set, st store.RetrievalStore, q queue.Queue, log *slog.Logger) (*RetrievalRuntime, error) {
	rt := &RetrievalRuntime{store: st, queue: q, log: log}
	rt.Searcher = &retrieval.Searcher{Store: st}
	emb := cfg.Retrieval.Embeddings
	if !emb.Enabled {
		return rt, nil
	}
	embedder, ok := set.Embedder(emb.Provider)
	if !ok {
		return nil, fmt.Errorf("config: ai.retrieval.embeddings.provider %q cannot embed", emb.Provider)
	}
	entry, _ := cfg.Provider(emb.Provider)
	ref := retrieval.ModelRef{Model: emb.Model, Dim: emb.Dimensions}
	rt.entry = entry
	rt.Searcher.Embedder, rt.Searcher.Ref, rt.Searcher.Gate = embedder, ref, rt.allowTenant
	rt.indexer = &retrieval.Indexer{Store: st, Embedder: embedder, Ref: ref, Allow: rt.allowTenant}
	if q == nil {
		return nil, fmt.Errorf("config: ai.retrieval.embeddings needs platform.queue.enabled")
	}
	for kind, h := range map[string]queue.Handler{kindEmbedTenant: rt.handleEmbed, kindEmbedFanout: rt.handleFanout} {
		if err := q.Handle(kind, h); err != nil {
			return nil, fmt.Errorf("retrieval jobs: %w", err)
		}
	}
	return rt, nil
}

// SetPolicy swaps the tenant policy store the jobs consult.
func (rt *RetrievalRuntime) SetPolicy(s policy.Store) { rt.policy.Store(&s) }

func (rt *RetrievalRuntime) allowTenant(ctx context.Context, tenant string) bool {
	p := rt.policy.Load()
	if p == nil {
		return false
	}
	v, err := (*p).Get(ctx, tenant)
	if err != nil {
		return false
	}
	set := v.Setting.Normalized()
	if !set.Enabled {
		return false
	}
	return rt.entry.Locality == provider.Private || slices.Contains(set.Classes, policy.ClassLogExcerpts)
}

func (rt *RetrievalRuntime) current(in embedPayload) bool {
	ref := rt.indexer.Ref
	return in.Model == ref.Model && in.Dim == ref.Dim
}

func (rt *RetrievalRuntime) enqueueTenant(ctx context.Context, tenant string, round int) {
	if rt == nil || rt.indexer == nil {
		return
	}
	ref := rt.indexer.Ref
	raw, err := json.Marshal(embedPayload{Model: ref.Model, Dim: ref.Dim, Round: round})
	if err != nil {
		return
	}
	spec := queue.Spec{
		Tenant: tenant, Kind: kindEmbedTenant, Payload: raw,
		DedupeKey: fmt.Sprintf("embed:%s:%s:%d:%d", tenant, ref.Model, ref.Dim, round),
	}
	if _, err := rt.queue.Enqueue(ctx, spec); err != nil {
		rt.log.WarnContext(ctx, "enqueue embedding job failed", "tenant", tenant, "err", err.Error())
	}
}

// EnqueueFanout schedules one embedding fan-out over every tenant.
func (rt *RetrievalRuntime) EnqueueFanout(ctx context.Context) {
	if rt == nil || rt.indexer == nil {
		return
	}
	ref := rt.indexer.Ref
	raw, err := json.Marshal(embedPayload{Model: ref.Model, Dim: ref.Dim})
	if err != nil {
		return
	}
	spec := queue.Spec{Tenant: queue.SystemTenant, Kind: kindEmbedFanout, Payload: raw, DedupeKey: fmt.Sprintf("fanout:%s:%d", ref.Model, ref.Dim)}
	if _, err := rt.queue.Enqueue(ctx, spec); err != nil {
		rt.log.WarnContext(ctx, "enqueue embedding fan-out failed", "err", err.Error())
	}
}

// AfterIngest schedules embedding for the tenant of repo after an ingest.
func (rt *RetrievalRuntime) AfterIngest(repo string) {
	if rt == nil || rt.indexer == nil {
		return
	}
	tenant, err := logs.TenantOf(repo)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), enqueueTimeout)
	defer cancel()
	rt.enqueueTenant(ctx, tenant, 0)
}

func (rt *RetrievalRuntime) handleFanout(ctx context.Context, j queue.Job) error {
	var in embedPayload
	if err := json.Unmarshal(j.Payload, &in); err != nil {
		return queue.Permanent(err)
	}
	if !rt.current(in) {
		return nil
	}
	if rt.policy.Load() == nil {
		return errPolicyNotReady
	}
	tenants, err := rt.store.Tenants(ctx, 0)
	if err != nil {
		return err
	}
	for _, t := range tenants {
		rt.enqueueTenant(ctx, t, 0)
	}
	return nil
}

func (rt *RetrievalRuntime) handleEmbed(ctx context.Context, j queue.Job) error {
	var in embedPayload
	if err := json.Unmarshal(j.Payload, &in); err != nil {
		return queue.Permanent(err)
	}
	if !rt.current(in) {
		return nil
	}
	if rt.policy.Load() == nil {
		return errPolicyNotReady
	}
	more, err := rt.indexer.EmbedTenant(ctx, j.Tenant)
	if err != nil {
		return err
	}
	if more && in.Round < maxEmbedRounds {
		rt.enqueueTenant(ctx, j.Tenant, in.Round+1)
	}
	return nil
}
