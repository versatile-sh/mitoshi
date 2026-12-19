package retrieval

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

var epoch = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func hit(repo string, seq int, text string) Hit {
	return Hit{ChunkRef: ChunkRef{Repo: repo, RunID: 1, Attempt: 1, JobID: 10, Seq: seq, T: epoch.Add(time.Duration(seq) * time.Second)}, Text: text}
}

func texts(hits []Hit) string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.Text
	}
	return strings.Join(out, ",")
}

func TestFuseOrdersAKnownFixtureByReciprocalRank(t *testing.T) {
	t.Parallel()
	lex := []Hit{hit("acme/a", 1, "A"), hit("acme/a", 2, "B"), hit("acme/a", 3, "C"), hit("acme/a", 4, "D")}
	vec := []Hit{hit("acme/a", 3, "C"), hit("acme/a", 5, "E"), hit("acme/a", 2, "B"), hit("acme/a", 1, "A")}
	got := Fuse(10, lex, vec)
	if want := "C,A,B,E,D"; texts(got) != want {
		t.Fatalf("order = %s, want %s", texts(got), want)
	}
	byText := map[string]Hit{}
	for _, h := range got {
		byText[h.Text] = h
	}
	if !slices.Equal(byText["C"].Sources, []Source{Lexical, Vector}) || !slices.Equal(byText["D"].Sources, []Source{Lexical}) || !slices.Equal(byText["E"].Sources, []Source{Vector}) {
		t.Fatalf("sources = %+v", byText)
	}
	if byText["C"].Score <= byText["A"].Score {
		t.Fatalf("C (ranks 3 and 1) must outscore A (ranks 1 and 4): %v <= %v", byText["C"].Score, byText["A"].Score)
	}
	if top := Fuse(2, lex, vec); texts(top) != "C,A" {
		t.Fatalf("top 2 = %s", texts(top))
	}
}

func TestFuseOfOneListKeepsItsOrderAndBreaksTiesByRecency(t *testing.T) {
	t.Parallel()
	lex := []Hit{hit("acme/a", 2, "second"), hit("acme/a", 1, "first")}
	if got := Fuse(5, lex); texts(got) != "second,first" {
		t.Fatalf("order = %s", texts(got))
	}
	a, b := hit("acme/a", 1, "old"), hit("acme/a", 9, "new")
	if got := Fuse(5, []Hit{a}, []Hit{b}); texts(got) != "old,new" {
		t.Fatalf("a tie keeps the earlier list first: %s", texts(got))
	}
}

func TestNormalizeRefusesTheWildcardTenantAndForeignRepositories(t *testing.T) {
	t.Parallel()
	for _, tenant := range []string{"", "*", "_system", "Acme Corp", "a/b"} {
		if _, err := (Query{Tenant: tenant, Repos: []string{"acme/a"}, Text: "x"}).Normalize(); !errors.Is(err, ErrTenant) {
			t.Errorf("tenant %q: err = %v", tenant, err)
		}
	}
	if _, err := (Query{Tenant: "acme", Repos: []string{"acme/a", "other/b"}, Text: "x"}).Normalize(); !errors.Is(err, ErrRepoOutsideTenant) {
		t.Fatalf("a repository of another tenant must be refused, got %v", err)
	}
	q, err := (Query{Tenant: " ACME ", Repos: []string{"Acme/a", "Acme/a"}, Text: "  boom  ", K: 1000}).Normalize()
	if err != nil || q.Tenant != "acme" || len(q.Repos) != 1 || q.Text != "boom" || q.K != MaxK {
		t.Fatalf("Normalize = %+v, %v", q, err)
	}
	if q, _ := (Query{Tenant: "acme", Text: "x"}).Normalize(); q.K != DefaultK {
		t.Fatalf("default K = %d", q.K)
	}
}

type fakeStore struct {
	mu      sync.Mutex
	lexical []Hit
	vector  []Hit
	lexQ    []Query
	vecQ    []Query
	vecRef  []ModelRef
	vecErr  error
}

func (f *fakeStore) LexicalSearch(_ context.Context, q Query, _ int) ([]Hit, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lexQ = append(f.lexQ, q)
	return f.lexical, nil
}

func (f *fakeStore) VectorSearch(_ context.Context, q Query, ref ModelRef, _ []float32, _ int) ([]Hit, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.vecQ, f.vecRef = append(f.vecQ, q), append(f.vecRef, ref)
	return f.vector, f.vecErr
}

type fakeEmbedder struct {
	mu    sync.Mutex
	dim   int
	err   error
	calls [][]string
}

func (f *fakeEmbedder) ID() string            { return "fake-embed" }
func (f *fakeEmbedder) Dimensions(string) int { return f.dim }
func (f *fakeEmbedder) Embed(_ context.Context, _ string, in []string) ([][]float32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, slices.Clone(in))
	if f.err != nil {
		return nil, f.err
	}
	out := make([][]float32, len(in))
	for i := range in {
		out[i] = make([]float32, f.dim)
		out[i][0] = float32(i + 1)
	}
	return out, nil
}

func TestSearchWithoutAnEmbedderIsLexicalOnly(t *testing.T) {
	t.Parallel()
	st := &fakeStore{lexical: []Hit{hit("acme/a", 1, "A")}, vector: []Hit{hit("acme/a", 2, "never")}}
	s := &Searcher{Store: st}
	res, err := s.Search(context.Background(), Query{Tenant: "acme", Repos: []string{"acme/a"}, Text: "boom"})
	if err != nil || res.Mode != ModeLexical || texts(res.Hits) != "A" || len(st.vecQ) != 0 {
		t.Fatalf("res = %+v, err = %v, vector calls = %d", res, err, len(st.vecQ))
	}
}

func TestSearchPassesTheConversationTenantAndNeverTheWildcard(t *testing.T) {
	t.Parallel()
	st := &fakeStore{}
	s := &Searcher{Store: st}
	if _, err := s.Search(context.Background(), Query{Tenant: "*", Repos: []string{"acme/a"}, Text: "x"}); !errors.Is(err, ErrTenant) {
		t.Fatalf("err = %v", err)
	}
	if _, err := s.Search(context.Background(), Query{Tenant: "acme", Repos: []string{"evil/a"}, Text: "x"}); !errors.Is(err, ErrRepoOutsideTenant) {
		t.Fatalf("err = %v", err)
	}
	if len(st.lexQ) != 0 {
		t.Fatal("a refused query reached the store")
	}
	if _, err := s.Search(context.Background(), Query{Tenant: "acme", Repos: []string{"acme/a"}, Text: "x"}); err != nil {
		t.Fatal(err)
	}
	if got := st.lexQ[0]; got.Tenant != "acme" || !slices.Equal(got.Repos, []string{"acme/a"}) {
		t.Fatalf("store query = %+v", got)
	}
}

func TestSearchWithNoReadableRepositoryAnswersNothingWithoutTouchingTheStore(t *testing.T) {
	t.Parallel()
	st := &fakeStore{lexical: []Hit{hit("acme/a", 1, "A")}}
	res, err := (&Searcher{Store: st}).Search(context.Background(), Query{Tenant: "acme", Text: "x"})
	if err != nil || len(res.Hits) != 0 || len(st.lexQ) != 0 {
		t.Fatalf("res = %+v err = %v calls = %d", res, err, len(st.lexQ))
	}
}

func TestSearchFusesBothListsAndEmbedsRedactedQueryText(t *testing.T) {
	t.Parallel()
	st := &fakeStore{
		lexical: []Hit{hit("acme/a", 1, "A"), hit("acme/a", 2, "B")},
		vector:  []Hit{hit("acme/a", 2, "B"), hit("acme/a", 3, "C")},
	}
	emb := &fakeEmbedder{dim: 3}
	s := &Searcher{Store: st, Embedder: emb, Ref: ModelRef{Model: "m1", Dim: 3}}
	res, err := s.Search(context.Background(), Query{Tenant: "acme", Repos: []string{"acme/a"}, Text: "deploy failed token=ghp_abcdefghijklmnopqrstuvwxyz0123456789", K: 3})
	if err != nil || res.Mode != ModeHybrid || texts(res.Hits) != "B,A,C" {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if len(emb.calls) != 1 || strings.Contains(emb.calls[0][0], "ghp_") {
		t.Fatalf("the embedder saw an unredacted query: %v", emb.calls)
	}
	if st.vecRef[0] != (ModelRef{Model: "m1", Dim: 3}) {
		t.Fatalf("vector search ref = %+v", st.vecRef[0])
	}
}

func TestSearchFallsBackToLexicalWhenEmbeddingOrVectorSearchFails(t *testing.T) {
	t.Parallel()
	lex := []Hit{hit("acme/a", 1, "A")}
	cases := map[string]*Searcher{
		"embedder error":  {Store: &fakeStore{lexical: lex}, Embedder: &fakeEmbedder{dim: 3, err: errors.New("down")}, Ref: ModelRef{Model: "m", Dim: 3}},
		"wrong dimension": {Store: &fakeStore{lexical: lex}, Embedder: &fakeEmbedder{dim: 2}, Ref: ModelRef{Model: "m", Dim: 3}},
		"vector error":    {Store: &fakeStore{lexical: lex, vecErr: errors.New("no extension")}, Embedder: &fakeEmbedder{dim: 3}, Ref: ModelRef{Model: "m", Dim: 3}},
	}
	for name, s := range cases {
		res, err := s.Search(context.Background(), Query{Tenant: "acme", Repos: []string{"acme/a"}, Text: "x"})
		if err != nil || res.Mode != ModeLexicalFallback || texts(res.Hits) != "A" {
			t.Errorf("%s: res = %+v, err = %v", name, res, err)
		}
	}
}

func TestVectorLiteralRendersPgvectorText(t *testing.T) {
	t.Parallel()
	if got := VectorLiteral([]float32{0.5, -1, 3}); got != "[0.5,-1,3]" {
		t.Fatalf("literal = %s", got)
	}
	if got := VectorLiteral(nil); got != "[]" {
		t.Fatalf("empty literal = %s", got)
	}
}

func TestValidateRefBoundsTheModelAndTheDimension(t *testing.T) {
	t.Parallel()
	for _, ref := range []ModelRef{{"", 3}, {"m'; DROP", 3}, {"m", 0}, {"m", MaxDimensions + 1}, {strings.Repeat("a", 129), 3}} {
		if ValidateRef(ref) == nil {
			t.Errorf("%+v accepted", ref)
		}
	}
	if err := ValidateRef(ModelRef{Model: "text-embedding-3-small", Dim: 1536}); err != nil {
		t.Fatal(err)
	}
}

func TestSearchNeverEmbedsTheQueryOfATenantTheGateRefuses(t *testing.T) {
	t.Parallel()
	st := &fakeStore{lexical: []Hit{hit("acme/a", 1, "A")}, vector: []Hit{hit("acme/a", 2, "never")}}
	emb := &fakeEmbedder{dim: 3}
	s := &Searcher{Store: st, Embedder: emb, Ref: ModelRef{Model: "m", Dim: 3}, Gate: func(context.Context, string) bool { return false }}
	res, err := s.Search(context.Background(), Query{Tenant: "acme", Repos: []string{"acme/a"}, Text: "x"})
	if err != nil || res.Mode != ModeLexical || texts(res.Hits) != "A" || len(emb.calls) != 0 || len(st.vecQ) != 0 {
		t.Fatalf("res = %+v, err = %v, embed calls = %d, vector calls = %d", res, err, len(emb.calls), len(st.vecQ))
	}
}
