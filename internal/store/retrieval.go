package store

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/ai/retrieval"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
	"github.com/versatile-sh/mitoshi/internal/reach"
)

//go:embed migrations_vector/*.sql
var vectorMigrationFS embed.FS

const (
	lexicalCandidates = 5000
	tenantListCap     = 10000
)

// RetrievalStore is the Postgres side of retrieval: the two searches and the embedding index.
type RetrievalStore interface {
	retrieval.Store
	retrieval.IndexStore
}

var _ RetrievalStore = (*postgres)(nil)

// Retrieval returns the retrieval store of st; only the Postgres store has one.
func Retrieval(st model.Store) (RetrievalStore, bool) {
	p, ok := st.(*postgres)
	if !ok {
		return nil, false
	}
	return p, true
}

func vectorSource() (fs.FS, error) { return fs.Sub(vectorMigrationFS, "migrations_vector") }

// VectorVersions lists the migration versions that only exist when embeddings are enabled; they share schema_migrations with the main ones.
func VectorVersions() ([]string, error) {
	src, err := vectorSource()
	if err != nil {
		return nil, err
	}
	return pg.Versions(src)
}

// MigrateVector applies the pgvector migrations, the ones that need the extension, with the schema-owner credential and returns the versions it applied.
func MigrateVector(ctx context.Context, dsn, directDSN string) ([]string, error) {
	if !isPostgres(dsn) {
		return nil, fmt.Errorf("store: vector migrate needs a postgres:// store")
	}
	src, err := vectorSource()
	if err != nil {
		return nil, err
	}
	return pg.Migrate(ctx, migrationDSN(dsn, Options{DirectDSN: directDSN}), src)
}

type retrievalSQL struct {
	where []string
	args  []any
}

func (b *retrievalSQL) arg(v any) string {
	b.args = append(b.args, v)
	return "$" + strconv.Itoa(len(b.args))
}

func (b *retrievalSQL) base(alias string, q retrieval.Query) {
	b.where = append(b.where, alias+".tenant = "+b.arg(q.Tenant), alias+".repo = ANY("+b.arg(q.Repos)+"::text[])")
	if !q.Since.IsZero() {
		b.where = append(b.where, alias+".t >= "+b.arg(q.Since.UTC()))
	}
	if !q.Until.IsZero() {
		b.where = append(b.where, alias+".t <= "+b.arg(q.Until.UTC()))
	}
}

func buildLexical(q retrieval.Query, limit int) (string, []any) {
	b := &retrievalSQL{}
	tq := b.arg(q.Text)
	b.base("c", q)
	b.where = append(b.where, "c.tsv @@ websearch_to_tsquery('simple', "+tq+")")
	sql := "SELECT repo, run_id, attempt, job_id, seq, t, workflow, job, step, level, text FROM (" +
		"SELECT c.*, ts_rank_cd(c.tsv, websearch_to_tsquery('simple', " + tq + ")) AS rank FROM log_chunks c WHERE " +
		strings.Join(b.where, " AND ") + " ORDER BY c.t DESC LIMIT " + strconv.Itoa(lexicalCandidates) +
		") m ORDER BY rank DESC, t DESC LIMIT " + b.arg(limit)
	return sql, b.args
}

func buildVector(q retrieval.Query, ref retrieval.ModelRef, vec []float32, limit int) (string, []any, error) {
	if err := retrieval.ValidateRef(ref); err != nil {
		return "", nil, err
	}
	b := &retrievalSQL{}
	b.base("e", q)
	lit := b.arg(retrieval.VectorLiteral(vec))
	dim := strconv.Itoa(ref.Dim)
	b.where = append(b.where, "e.model = '"+ref.Model+"'", "e.dim = "+dim)
	dist := "(e.embedding::vector(" + dim + ")) <=> " + lit + "::text::vector(" + dim + ")"
	sql := "WITH nn AS (SELECT e.repo, e.run_id, e.attempt, e.job_id, e.seq, e.t, " + dist + " AS d FROM chunk_embeddings e WHERE " +
		strings.Join(b.where, " AND ") + " ORDER BY " + dist + " LIMIT " + b.arg(limit) + ") " +
		"SELECT c.repo, c.run_id, c.attempt, c.job_id, c.seq, c.t, c.workflow, c.job, c.step, c.level, c.text FROM nn " +
		"JOIN log_chunks c ON c.tenant = $1 AND c.repo = nn.repo AND c.run_id = nn.run_id AND c.attempt = nn.attempt " +
		"AND c.job_id = nn.job_id AND c.seq = nn.seq AND c.t = nn.t ORDER BY nn.d"
	return sql, b.args, nil
}

func scanHits(rows pgx.Rows, src retrieval.Source) ([]retrieval.Hit, error) {
	defer rows.Close()
	var out []retrieval.Hit
	for rows.Next() {
		var h retrieval.Hit
		if err := rows.Scan(&h.Repo, &h.RunID, &h.Attempt, &h.JobID, &h.Seq, &h.T, &h.Workflow, &h.Job, &h.Step, &h.Level, &h.Text); err != nil {
			return nil, err
		}
		h.T = h.T.UTC()
		h.Sources = []retrieval.Source{src}
		out = append(out, h)
	}
	return out, rows.Err()
}

func retrievalScope(ctx context.Context, q retrieval.Query) (retrieval.Query, error) {
	q, err := q.Normalize()
	if err != nil {
		return q, err
	}
	return q, guardRepos(ctx, q.Tenant, q.Repos)
}

// LexicalSearch ranks the lines of q.Repos inside q.Tenant by full-text rank; the tenant and the repositories are SQL predicates applied before ranking and LIMIT.
func (p *postgres) LexicalSearch(ctx context.Context, q retrieval.Query, limit int) ([]retrieval.Hit, error) {
	q, err := retrievalScope(ctx, q)
	if err != nil || len(q.Repos) == 0 || q.Text == "" {
		return nil, err
	}
	sql, args := buildLexical(q, limit)
	var out []retrieval.Hit
	err = p.withTenant(ctx, q.Tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		out, err = scanHits(rows, retrieval.Lexical)
		return err
	})
	return out, err
}

// VectorSearch ranks the embedded lines of q.Repos inside q.Tenant by cosine distance to vec, reading only rows of ref; iterative HNSW scans keep a selective repository filter from starving the result.
func (p *postgres) VectorSearch(ctx context.Context, q retrieval.Query, ref retrieval.ModelRef, vec []float32, limit int) ([]retrieval.Hit, error) {
	q, err := retrievalScope(ctx, q)
	if err != nil || len(q.Repos) == 0 {
		return nil, err
	}
	if len(vec) != ref.Dim {
		return nil, retrieval.ErrDimension
	}
	sql, args, err := buildVector(q, ref, vec, limit)
	if err != nil {
		return nil, err
	}
	var out []retrieval.Hit
	err = p.withTenant(ctx, q.Tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('hnsw.iterative_scan', 'relaxed_order', true)"); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		out, err = scanHits(rows, retrieval.Vector)
		return err
	})
	return out, err
}

// EnsureIndex creates the partial HNSW index of ref when it does not exist.
func (p *postgres) EnsureIndex(ctx context.Context, ref retrieval.ModelRef) error {
	if err := reach.All(ctx); err != nil {
		return err
	}
	if err := retrieval.ValidateRef(ref); err != nil {
		return err
	}
	return p.db.InTx(ctx, adminTenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "SELECT chunk_embeddings_ensure_index($1, $2)", ref.Model, ref.Dim)
		return err
	})
}

// PendingChunks returns up to limit lines of tenant that have no embedding of ref, newest first.
func (p *postgres) PendingChunks(ctx context.Context, tenant string, ref retrieval.ModelRef, limit int) ([]retrieval.Chunk, error) {
	if err := guardTenant(ctx, tenant); err != nil {
		return nil, err
	}
	var out []retrieval.Chunk
	err := p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT c.repo, c.run_id, c.attempt, c.job_id, c.seq, c.t, c.text FROM log_chunks c
			WHERE c.tenant = $1 AND NOT EXISTS (
				SELECT 1 FROM chunk_embeddings e
				WHERE e.tenant = c.tenant AND e.repo = c.repo AND e.run_id = c.run_id AND e.attempt = c.attempt
				  AND e.job_id = c.job_id AND e.seq = c.seq AND e.t = c.t AND e.model = $2 AND e.dim = $3)
			ORDER BY c.t DESC LIMIT $4`, tenant, ref.Model, ref.Dim, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c retrieval.Chunk
			if err := rows.Scan(&c.Repo, &c.RunID, &c.Attempt, &c.JobID, &c.Seq, &c.T, &c.Text); err != nil {
				return err
			}
			c.T = c.T.UTC()
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

// PutEmbeddings stores the vectors of ref for tenant; a row already stored for the same line and model is kept.
func (p *postgres) PutEmbeddings(ctx context.Context, tenant string, ref retrieval.ModelRef, rows []retrieval.Embedding) error {
	if err := guardTenant(ctx, tenant); err != nil {
		return err
	}
	if err := retrieval.ValidateRef(ref); err != nil || len(rows) == 0 {
		return err
	}
	repos := make([]string, len(rows))
	runs := make([]int64, len(rows))
	attempts := make([]int32, len(rows))
	jobs := make([]int64, len(rows))
	seqs := make([]int32, len(rows))
	ts := make([]time.Time, len(rows))
	vecs := make([]string, len(rows))
	for i, r := range rows {
		if len(r.Vector) != ref.Dim {
			return retrieval.ErrDimension
		}
		repos[i], runs[i], attempts[i], jobs[i], seqs[i], ts[i] = r.Repo, r.RunID, int32(r.Attempt), r.JobID, int32(r.Seq), r.T
		vecs[i] = retrieval.VectorLiteral(r.Vector)
	}
	return p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO chunk_embeddings (tenant, repo, run_id, attempt, job_id, seq, t, model, dim, embedding)
			SELECT $1::text, u.repo, u.run_id, u.attempt, u.job_id, u.seq, u.t, $2::text, $3::int, u.v::vector
			FROM unnest($4::text[], $5::bigint[], $6::int[], $7::bigint[], $8::int[], $9::timestamptz[], $10::text[])
			     AS u(repo, run_id, attempt, job_id, seq, t, v)
			ON CONFLICT DO NOTHING`, tenant, ref.Model, ref.Dim, repos, runs, attempts, jobs, seqs, ts, vecs)
		return err
	})
}

// PurgeStale deletes the embeddings of tenant that belong to another model or dimension than ref, or to lines that retention removed.
func (p *postgres) PurgeStale(ctx context.Context, tenant string, ref retrieval.ModelRef) (int, error) {
	if err := guardTenant(ctx, tenant); err != nil {
		return 0, err
	}
	n := 0
	err := p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM chunk_embeddings e WHERE e.tenant = $1 AND (e.model <> $2 OR e.dim <> $3 OR NOT EXISTS (
			SELECT 1 FROM log_chunks c WHERE c.tenant = e.tenant AND c.repo = e.repo AND c.run_id = e.run_id
			  AND c.attempt = e.attempt AND c.job_id = e.job_id AND c.seq = e.seq AND c.t = e.t))`,
			tenant, ref.Model, ref.Dim)
		n = int(tag.RowsAffected())
		return err
	})
	return n, err
}

// Tenants lists the tenants with indexed job logs or stored embeddings, for the job that fans re-embedding out.
func (p *postgres) Tenants(ctx context.Context, limit int) ([]string, error) {
	if _, scoped := scopedTenant(ctx); scoped {
		return nil, ErrTenantMismatch
	}
	if err := reach.All(ctx); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > tenantListCap {
		limit = tenantListCap
	}
	var out []string
	err := p.db.InTx(ctx, adminTenant, func(tx pgx.Tx) error {
		out = nil
		rows, err := tx.Query(ctx, "SELECT tenant FROM (SELECT tenant FROM job_logs WHERE indexed UNION SELECT tenant FROM chunk_embeddings) t ORDER BY tenant LIMIT $1", limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t string
			if err := rows.Scan(&t); err != nil {
				return err
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}
