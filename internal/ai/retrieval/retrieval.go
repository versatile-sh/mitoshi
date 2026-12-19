// Package retrieval ranks indexed log lines for the assistant: lexical search always, vector search when an embedder is set, fused by reciprocal rank.
// The tenant and the readable repositories reach the store as SQL predicates, so nothing the caller cannot read is ranked, limited or returned.
package retrieval

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/redact"
)

const (
	// DefaultK is the number of hits returned when a query names none.
	DefaultK = 10
	// MaxK is the most hits one search returns.
	MaxK = 100

	rrfConstant   = 60
	candidateMult = 4
	maxCandidates = 400
	maxQueryBytes = 512
)

var (
	// ErrTenant reports a missing, malformed or wildcard tenant.
	ErrTenant = errors.New("retrieval: a concrete tenant is required")
	// ErrRepoOutsideTenant reports a repository that does not belong to the tenant of the query.
	ErrRepoOutsideTenant = errors.New("retrieval: repository belongs to another tenant")

	tenantPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)
)

// Source names the list a hit came from.
type Source string

// The lists a hit can come from.
const (
	Lexical Source = "lexical"
	Vector  Source = "vector"
)

// ChunkRef identifies one indexed log line.
type ChunkRef struct {
	Repo    string
	RunID   int64
	Attempt int
	JobID   int64
	Seq     int
	T       time.Time
}

type chunkKey struct {
	repo    string
	runID   int64
	attempt int
	jobID   int64
	seq     int
	t       int64
}

func (c ChunkRef) key() chunkKey {
	return chunkKey{c.Repo, c.RunID, c.Attempt, c.JobID, c.Seq, c.T.UnixNano()}
}

// Hit is one ranked log line; Score is the fused reciprocal-rank score and Sources lists the lists that returned it.
type Hit struct {
	ChunkRef
	Workflow string
	Job      string
	Step     string
	Level    string
	Text     string
	Score    float64
	Sources  []Source
}

// Query asks for the best K lines of Repos inside Tenant; Since and Until bound the line time when set.
type Query struct {
	Tenant string
	Repos  []string
	Text   string
	K      int
	Since  time.Time
	Until  time.Time
}

// ModelRef names the embedding model and vector size a search or an index works in; rows of another pair are never read.
type ModelRef struct {
	Model string
	Dim   int
}

// Store runs the two searches; every implementation applies Tenant and Repos in SQL before ranking and limiting.
type Store interface {
	LexicalSearch(ctx context.Context, q Query, limit int) ([]Hit, error)
	VectorSearch(ctx context.Context, q Query, ref ModelRef, vec []float32, limit int) ([]Hit, error)
}

// Mode says how a search was answered.
type Mode string

// The ways a search can be answered.
const (
	ModeLexical         Mode = "lexical"
	ModeHybrid          Mode = "hybrid"
	ModeLexicalFallback Mode = "lexical_fallback"
)

// Result is the fused hits and how they were produced.
type Result struct {
	Hits []Hit
	Mode Mode
}

// Searcher answers queries; a nil Embedder makes it lexical only, and so does a Gate that refuses the tenant.
type Searcher struct {
	Store    Store
	Embedder provider.Embedder
	Ref      ModelRef
	Redact   func(string) string
	Gate     func(ctx context.Context, tenant string) bool
}

// Normalize validates q and applies the defaults; the tenant must be concrete and every repository must belong to it.
func (q Query) Normalize() (Query, error) {
	q.Tenant = strings.ToLower(strings.TrimSpace(q.Tenant))
	if !tenantPattern.MatchString(q.Tenant) {
		return Query{}, ErrTenant
	}
	repos := make([]string, 0, len(q.Repos))
	for _, r := range q.Repos {
		owner, name, ok := strings.Cut(r, "/")
		if !ok || owner == "" || name == "" || strings.ToLower(owner) != q.Tenant {
			return Query{}, fmt.Errorf("%w: %q", ErrRepoOutsideTenant, r)
		}
		if !slices.Contains(repos, r) {
			repos = append(repos, r)
		}
	}
	q.Repos = repos
	q.Text = strings.TrimSpace(q.Text)
	if len(q.Text) > maxQueryBytes {
		q.Text = q.Text[:maxQueryBytes]
	}
	switch {
	case q.K <= 0:
		q.K = DefaultK
	case q.K > MaxK:
		q.K = MaxK
	}
	return q, nil
}

// Search returns the best K lines of q; with an embedder it fuses the lexical and the vector list, and an embedding failure degrades to the lexical list and says so in Mode.
func (s *Searcher) Search(ctx context.Context, q Query) (Result, error) {
	q, err := q.Normalize()
	if err != nil {
		return Result{}, err
	}
	if len(q.Repos) == 0 || q.Text == "" {
		return Result{Mode: ModeLexical}, nil
	}
	limit := min(q.K*candidateMult, maxCandidates)
	lex, err := s.Store.LexicalSearch(ctx, q, limit)
	if err != nil {
		return Result{}, err
	}
	if s.Embedder == nil || (s.Gate != nil && !s.Gate(ctx, q.Tenant)) {
		return Result{Hits: Fuse(q.K, lex), Mode: ModeLexical}, nil
	}
	vec, err := s.embedQuery(ctx, q.Text)
	if err != nil {
		return Result{Hits: Fuse(q.K, lex), Mode: ModeLexicalFallback}, nil
	}
	vh, err := s.Store.VectorSearch(ctx, q, s.Ref, vec, limit)
	if err != nil {
		return Result{Hits: Fuse(q.K, lex), Mode: ModeLexicalFallback}, nil
	}
	return Result{Hits: Fuse(q.K, lex, vh), Mode: ModeHybrid}, nil
}

func (s *Searcher) embedQuery(ctx context.Context, text string) ([]float32, error) {
	redact := s.Redact
	if redact == nil {
		redact = redactDefault
	}
	vecs, err := s.Embedder.Embed(ctx, s.Ref.Model, []string{redact(text)})
	if err != nil {
		return nil, err
	}
	if len(vecs) != 1 || len(vecs[0]) != s.Ref.Dim {
		return nil, ErrDimension
	}
	if err := checkFinite(vecs[0]); err != nil {
		return nil, err
	}
	return vecs[0], nil
}

func redactDefault(s string) string { return redact.Redact(s) }

// Fuse merges the lexical list and then the vector list by reciprocal rank fusion and returns the best k hits; ties keep the earlier list, then the newer line.
func Fuse(k int, lists ...[]Hit) []Hit {
	type entry struct {
		hit   Hit
		first int
	}
	merged := map[chunkKey]*entry{}
	var order []chunkKey
	for li, list := range lists {
		src := Lexical
		if li == 1 {
			src = Vector
		}
		for rank, h := range list {
			key := h.key()
			e, ok := merged[key]
			if !ok {
				h.Score, h.Sources = 0, nil
				e = &entry{hit: h, first: li}
				merged[key] = e
				order = append(order, key)
			}
			e.hit.Score += 1 / float64(rrfConstant+rank+1)
			if !slices.Contains(e.hit.Sources, src) {
				e.hit.Sources = append(e.hit.Sources, src)
			}
		}
	}
	out := make([]*entry, 0, len(order))
	for _, key := range order {
		out = append(out, merged[key])
	}
	slices.SortStableFunc(out, func(a, b *entry) int {
		switch {
		case a.hit.Score > b.hit.Score:
			return -1
		case a.hit.Score < b.hit.Score:
			return 1
		case a.first != b.first:
			return a.first - b.first
		}
		return b.hit.T.Compare(a.hit.T)
	})
	if k > 0 && len(out) > k {
		out = out[:k]
	}
	hits := make([]Hit, len(out))
	for i, e := range out {
		hits[i] = e.hit
	}
	return hits
}
