package retrieval

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/ai/provider"
)

const (
	// MaxDimensions is the largest vector the HNSW index accepts.
	MaxDimensions = 2000

	defaultBatch      = 64
	defaultMaxBatches = 20
)

var modelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]*$`)

// ErrDimension reports an embedding whose size is not the configured dimension.
var ErrDimension = errors.New("retrieval: embedding size does not match the configured dimensions")

// Chunk is one indexed line waiting for its embedding.
type Chunk struct {
	ChunkRef
	Text string
}

// Embedding is the vector of one chunk.
type Embedding struct {
	ChunkRef
	Vector []float32
}

// IndexStore reads the chunks that lack an embedding for a model and writes the vectors, always inside one tenant.
type IndexStore interface {
	EnsureIndex(ctx context.Context, ref ModelRef) error
	PendingChunks(ctx context.Context, tenant string, ref ModelRef, limit int) ([]Chunk, error)
	PutEmbeddings(ctx context.Context, tenant string, ref ModelRef, rows []Embedding) error
	PurgeStale(ctx context.Context, tenant string, ref ModelRef) (int, error)
	Tenants(ctx context.Context, limit int) ([]string, error)
}

// Indexer embeds the chunks of one tenant in bounded batches; it is the body of the re-embedding queue job.
type Indexer struct {
	Store      IndexStore
	Embedder   provider.Embedder
	Ref        ModelRef
	Batch      int
	MaxBatches int
	Redact     func(string) string
	Allow      func(ctx context.Context, tenant string) bool

	mu      sync.Mutex
	indexed bool
}

// ValidateRef checks a model and a dimension against what the index supports.
func ValidateRef(ref ModelRef) error {
	if len(ref.Model) > 128 || !modelPattern.MatchString(ref.Model) {
		return fmt.Errorf("retrieval: invalid embedding model %q", ref.Model)
	}
	if ref.Dim < 1 || ref.Dim > MaxDimensions {
		return fmt.Errorf("retrieval: dimensions must be between 1 and %d", MaxDimensions)
	}
	return nil
}

func checkFinite(v []float32) error {
	for _, f := range v {
		if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
			return errors.New("retrieval: embedding holds a non-finite value")
		}
	}
	return nil
}

// VectorLiteral renders v as the text form pgvector reads, for example "[0.1,0.2]"; vectors travel as text, so no driver extension is needed.
func VectorLiteral(v []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(f), 'g', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}

// EmbedTenant embeds up to MaxBatches batches of the pending chunks of tenant and reports whether more remain; when none remain it purges the rows of other models and of lines that were retired.
func (ix *Indexer) EmbedTenant(ctx context.Context, tenant string) (bool, error) {
	if !tenantPattern.MatchString(tenant) {
		return false, ErrTenant
	}
	if err := ValidateRef(ix.Ref); err != nil {
		return false, err
	}
	if ix.Allow != nil && !ix.Allow(ctx, tenant) {
		return false, nil
	}
	if err := ix.ensureIndex(ctx); err != nil {
		return false, err
	}
	batch, maxBatches := ix.Batch, ix.MaxBatches
	if batch <= 0 {
		batch = defaultBatch
	}
	if maxBatches <= 0 {
		maxBatches = defaultMaxBatches
	}
	for range maxBatches {
		chunks, err := ix.Store.PendingChunks(ctx, tenant, ix.Ref, batch)
		if err != nil {
			return false, err
		}
		if len(chunks) == 0 {
			_, err := ix.Store.PurgeStale(ctx, tenant, ix.Ref)
			return false, err
		}
		if err := ix.embed(ctx, tenant, chunks); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (ix *Indexer) ensureIndex(ctx context.Context) error {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if ix.indexed {
		return nil
	}
	if err := ix.Store.EnsureIndex(ctx, ix.Ref); err != nil {
		return err
	}
	ix.indexed = true
	return nil
}

func (ix *Indexer) embed(ctx context.Context, tenant string, chunks []Chunk) error {
	redact := ix.Redact
	if redact == nil {
		redact = redactDefault
	}
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = redact(c.Text)
	}
	vecs, err := ix.Embedder.Embed(ctx, ix.Ref.Model, texts)
	if err != nil {
		return err
	}
	if len(vecs) != len(chunks) {
		return ErrDimension
	}
	rows := make([]Embedding, len(chunks))
	for i, v := range vecs {
		if len(v) != ix.Ref.Dim {
			return ErrDimension
		}
		if err := checkFinite(v); err != nil {
			return err
		}
		rows[i] = Embedding{ChunkRef: chunks[i].ChunkRef, Vector: v}
	}
	return ix.Store.PutEmbeddings(ctx, tenant, ix.Ref, rows)
}
