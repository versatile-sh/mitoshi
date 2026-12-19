package store

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/retrieval"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/blob/file"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
)

func TestBuildLexicalAppliesTenantAndRepositoriesBeforeRankingAndNeverInlinesAValue(t *testing.T) {
	t.Parallel()
	q := retrieval.Query{Tenant: "acme", Repos: []string{"acme/web"}, Text: "x'; DROP TABLE log_chunks; --", Since: logStamp, Until: logStamp.Add(time.Hour)}
	sql, args := buildLexical(q, 40)
	for _, banned := range []string{"DROP", "acme"} {
		if strings.Contains(sql, banned) {
			t.Errorf("the SQL inlines %q: %s", banned, sql)
		}
	}
	where, rank, ok := strings.Cut(sql, ") m ORDER BY")
	if !ok || !strings.Contains(where, "c.tenant = $2") || !strings.Contains(where, "c.repo = ANY($3::text[])") || !strings.Contains(where, "LIMIT 5000") {
		t.Fatalf("the authorization predicate is not applied inside the candidate query: %s", sql)
	}
	if strings.Contains(rank, "tenant") || strings.Contains(rank, "repo =") {
		t.Fatalf("authorization must not move to the ranking step: %s", rank)
	}
	if args[0] != q.Text || args[1] != "acme" || args[len(args)-1] != 40 {
		t.Fatalf("args = %v", args)
	}
}

func TestBuildVectorReadsOnlyTheConfiguredModelAndFiltersInSQL(t *testing.T) {
	t.Parallel()
	q := retrieval.Query{Tenant: "acme", Repos: []string{"acme/web"}}
	sql, args, err := buildVector(q, retrieval.ModelRef{Model: "text-embedding-3-small", Dim: 3}, []float32{1, 2, 3}, 25)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"e.tenant = $1", "e.repo = ANY($2::text[])", "e.model = 'text-embedding-3-small'", "e.dim = 3",
		"e.embedding::vector(3)) <=> $3::text::vector(3)", "LIMIT $4", "c.tenant = $1",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("missing %q in %s", want, sql)
		}
	}
	if args[0] != "acme" || args[2] != "[1,2,3]" {
		t.Fatalf("args = %v", args)
	}
	if _, _, err := buildVector(q, retrieval.ModelRef{Model: "m'; DROP", Dim: 3}, nil, 1); err == nil {
		t.Fatal("a model with a quote reached the SQL builder")
	}
}

func retrievalFixture(t *testing.T) (*postgres, string, model.Run, model.Run, model.Run) {
	t.Helper()
	p := openAppRoleStore(t)
	ctx := context.Background()
	a, b := freshOwner(), freshOwner()
	blobs, err := file.New(t.TempDir())
	must(t, err)
	svc := &logs.Service{Blobs: blobs, Index: p, Mode: logs.ModeFailed, Now: func() time.Time { return logStamp }}
	readable, hidden := failingRun2(a+"/open", 11, 110), failingRun2(a+"/hidden", 12, 120)
	foreign, _ := failingRun(b+"/open", 13, 130)
	needle := "RetrievalNeedle" + strings.ReplaceAll(a, "-", "x")
	for _, r := range []model.Run{readable, hidden, foreign} {
		text := logText(needle)
		if r.Repo == hidden.Repo {
			text = logText(needle + " " + needle + " " + needle)
		}
		stored, err := svc.Ingest(ctx, r, r.Jobs[0], model.JobLog{Text: text})
		must(t, err)
		if !stored {
			t.Fatalf("run %d not stored", r.ID)
		}
	}
	return p, needle, readable, hidden, foreign
}

func failingRun2(repo string, id, jobID int64) model.Run {
	run, _ := failingRun(repo, id, jobID)
	return run
}

func TestPostgresLexicalSearchNeverReturnsAnUnauthorizedRepositoryEvenWhenItMatchesBest(t *testing.T) {
	p, needle, readable, hidden, foreign := retrievalFixture(t)
	ctx := context.Background()
	tenant, _ := logs.TenantOf(readable.Repo)
	hits, err := p.LexicalSearch(ctx, retrieval.Query{Tenant: tenant, Repos: []string{readable.Repo}, Text: needle}, 50)
	must(t, err)
	if len(hits) == 0 {
		t.Fatal("the readable repository is not searchable")
	}
	for _, h := range hits {
		if h.Repo != readable.Repo || !slices.Equal(h.Sources, []retrieval.Source{retrieval.Lexical}) {
			t.Fatalf("hit outside the caller's repositories: %+v", h)
		}
	}
	if _, err := p.LexicalSearch(ctx, retrieval.Query{Tenant: tenant, Repos: []string{foreign.Repo}, Text: needle}, 50); !errors.Is(err, retrieval.ErrRepoOutsideTenant) {
		t.Fatalf("a foreign repository was not refused: %v", err)
	}
	if _, err := p.LexicalSearch(ctx, retrieval.Query{Tenant: "*", Repos: []string{readable.Repo}, Text: needle}, 50); !errors.Is(err, retrieval.ErrTenant) {
		t.Fatalf("the wildcard tenant was not refused: %v", err)
	}
	for _, h := range hits {
		if h.Repo == hidden.Repo {
			t.Fatal("the unreadable repository appeared")
		}
	}
}

func TestPostgresLexicalSearchStaysInsideTheConversationTenant(t *testing.T) {
	p, needle, readable, _, foreign := retrievalFixture(t)
	ctx := WithTenant(context.Background(), "someone-else")
	tenant, _ := logs.TenantOf(readable.Repo)
	if _, err := p.LexicalSearch(ctx, retrieval.Query{Tenant: tenant, Repos: []string{readable.Repo}, Text: needle}, 50); !errors.Is(err, ErrTenantMismatch) {
		t.Fatalf("a context scoped to another tenant searched this one: %v", err)
	}
	foreignTenant, _ := logs.TenantOf(foreign.Repo)
	hits, err := p.LexicalSearch(context.Background(), retrieval.Query{Tenant: foreignTenant, Repos: []string{foreign.Repo}, Text: needle}, 50)
	must(t, err)
	if len(hits) == 0 {
		t.Fatal("the foreign tenant cannot search its own repository")
	}
	for _, h := range hits {
		if h.Repo != foreign.Repo {
			t.Fatalf("a search for tenant %s returned a line of %s: %+v", foreignTenant, tenant, h)
		}
	}
}

func vectorStore(t *testing.T) *postgres {
	t.Helper()
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	ctx := context.Background()
	must(t, mustOpen(t, dsn).Close())
	if _, err := MigrateVector(ctx, dsn, ""); err != nil {
		t.Skipf("pgvector is not available: %v", err)
	}
	return openAppRoleStore(t)
}

func putVectors(t *testing.T, p *postgres, tenant string, ref retrieval.ModelRef, chunks []retrieval.Chunk, vec func(i int) []float32) {
	t.Helper()
	rows := make([]retrieval.Embedding, len(chunks))
	for i, c := range chunks {
		rows[i] = retrieval.Embedding{ChunkRef: c.ChunkRef, Vector: vec(i)}
	}
	must(t, p.PutEmbeddings(context.Background(), tenant, ref, rows))
}

func TestPostgresVectorSearchFiltersRepositoriesInSQLAndReadsOnlyTheConfiguredModel(t *testing.T) {
	p := vectorStore(t)
	ctx := context.Background()
	a := freshOwner()
	blobs, err := file.New(t.TempDir())
	must(t, err)
	svc := &logs.Service{Blobs: blobs, Index: p, Mode: logs.ModeFailed, Now: func() time.Time { return logStamp }}
	open := failingRun2(a+"/open", 21, 210)
	secret := failingRun2(a+"/hidden", 22, 220)
	for _, r := range []model.Run{open, secret} {
		_, err := svc.Ingest(ctx, r, r.Jobs[0], model.JobLog{Text: logText("VecNeedle")})
		must(t, err)
	}
	v1 := retrieval.ModelRef{Model: "m1", Dim: 3}
	must(t, p.EnsureIndex(ctx, v1))
	chunks, err := p.PendingChunks(ctx, a, v1, 100)
	must(t, err)
	if len(chunks) < 2 {
		t.Fatalf("%d chunks pending", len(chunks))
	}
	putVectors(t, p, a, v1, chunks, func(i int) []float32 {
		if chunks[i].Repo == secret.Repo {
			return []float32{1, 0, 0}
		}
		return []float32{0, 1, float32(i) / 10}
	})
	hits, err := p.VectorSearch(ctx, retrieval.Query{Tenant: a, Repos: []string{open.Repo}, Text: "x"}, v1, []float32{1, 0, 0}, 50)
	must(t, err)
	if len(hits) == 0 {
		t.Fatal("the vector search returned nothing for a readable repository")
	}
	for _, h := range hits {
		if h.Repo != open.Repo {
			t.Fatalf("the nearest vector belongs to an unreadable repository and leaked: %+v", h)
		}
	}
	none, err := p.VectorSearch(ctx, retrieval.Query{Tenant: a, Repos: []string{open.Repo}, Text: "x"}, retrieval.ModelRef{Model: "m2", Dim: 3}, []float32{1, 0, 0}, 50)
	must(t, err)
	if len(none) != 0 {
		t.Fatalf("rows of another model were read: %d", len(none))
	}
}

func TestPostgresModelChangeReEmbedsAndNeverMixesDimensions(t *testing.T) {
	p := vectorStore(t)
	ctx := context.Background()
	a := freshOwner()
	blobs, err := file.New(t.TempDir())
	must(t, err)
	svc := &logs.Service{Blobs: blobs, Index: p, Mode: logs.ModeFailed, Now: func() time.Time { return logStamp }}
	run := failingRun2(a+"/app", 31, 310)
	_, err = svc.Ingest(ctx, run, run.Jobs[0], model.JobLog{Text: logText("SwitchNeedle")})
	must(t, err)
	oldRef, newRef := retrieval.ModelRef{Model: "old", Dim: 3}, retrieval.ModelRef{Model: "new", Dim: 4}
	must(t, p.EnsureIndex(ctx, oldRef))
	must(t, p.EnsureIndex(ctx, newRef))
	chunks, err := p.PendingChunks(ctx, a, oldRef, 100)
	must(t, err)
	putVectors(t, p, a, oldRef, chunks, func(int) []float32 { return []float32{1, 2, 3} })
	if left, _ := p.PendingChunks(ctx, a, oldRef, 100); len(left) != 0 {
		t.Fatalf("%d chunks still pending for the old model", len(left))
	}
	pending, err := p.PendingChunks(ctx, a, newRef, 100)
	must(t, err)
	if len(pending) != len(chunks) {
		t.Fatalf("a model change left %d of %d chunks pending", len(pending), len(chunks))
	}
	if err := p.PutEmbeddings(ctx, a, newRef, []retrieval.Embedding{{ChunkRef: pending[0].ChunkRef, Vector: []float32{1, 2, 3}}}); !errors.Is(err, retrieval.ErrDimension) {
		t.Fatalf("a vector of the wrong size was stored: %v", err)
	}
	putVectors(t, p, a, newRef, pending, func(int) []float32 { return []float32{1, 2, 3, 4} })
	q := retrieval.Query{Tenant: a, Repos: []string{run.Repo}, Text: "x"}
	if hits, err := p.VectorSearch(ctx, q, oldRef, []float32{1, 2, 3}, 10); err != nil || len(hits) == 0 {
		t.Fatalf("old model search = %d hits, %v", len(hits), err)
	}
	purged, err := p.PurgeStale(ctx, a, newRef)
	must(t, err)
	if purged != len(chunks) {
		t.Fatalf("purged %d rows, want %d", purged, len(chunks))
	}
	if hits, _ := p.VectorSearch(ctx, q, oldRef, []float32{1, 2, 3}, 10); len(hits) != 0 {
		t.Fatalf("%d rows of the replaced model survived the purge", len(hits))
	}
	if hits, err := p.VectorSearch(ctx, q, newRef, []float32{1, 2, 3, 4}, 10); err != nil || len(hits) == 0 {
		t.Fatalf("new model search = %d hits, %v", len(hits), err)
	}
}
