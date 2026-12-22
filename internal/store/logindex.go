package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
)

const (
	logInsertBatch = 5000
	logSearchCap   = 200000
)

var _ logs.Index = (*postgres)(nil)

// LogIndex returns the job log index of st; only the Postgres store has one.
func LogIndex(st model.Store) (logs.Index, bool) {
	p, ok := st.(*postgres)
	if !ok {
		return nil, false
	}
	return p, true
}

// PutJobLog writes the blob reference, the job record and its indexed lines in one transaction and reports false when the job was already stored.
func (p *postgres) PutJobLog(ctx context.Context, in logs.Put) (bool, error) {
	if err := validRef(in.Ref); err != nil {
		return false, err
	}
	tenant, err := tenantForRepo(ctx, in.Ref.Repo)
	if err != nil {
		return false, err
	}
	if in.Blob.Tenant != tenant {
		return false, ErrTenantMismatch
	}
	days := map[time.Time]struct{}{}
	for _, l := range in.Lines {
		days[utcDay(l.T)] = struct{}{}
	}
	for d := range days {
		if err := p.ensureLogDay(ctx, d); err != nil {
			return false, err
		}
	}
	stored := false
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		stored = false
		if err := putBlobRefTx(ctx, tx, in.Blob); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO job_logs
			(tenant, provider, repo, run_id, attempt, job_id, blob_key, size, skipped_lines, truncated, indexed)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (provider, repo, run_id, attempt, job_id) DO NOTHING`,
			tenant, in.Ref.Provider, in.Ref.Repo, in.Ref.ID, in.Ref.Attempt, in.JobID,
			in.Blob.Key, in.Blob.Size, in.SkippedLines, in.Truncated, in.Indexed)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		stored = true
		for from := 0; from < len(in.Lines); from += logInsertBatch {
			if err := insertLogLines(ctx, tx, tenant, in, in.Lines[from:min(from+logInsertBatch, len(in.Lines))]); err != nil {
				return err
			}
		}
		return nil
	})
	return stored, err
}

func insertLogLines(ctx context.Context, tx pgx.Tx, tenant string, in logs.Put, lines []logs.Line) error {
	steps := make([]string, len(lines))
	seqs := make([]int32, len(lines))
	ts := make([]time.Time, len(lines))
	levels := make([]string, len(lines))
	texts := make([]string, len(lines))
	for i, l := range lines {
		steps[i], seqs[i], ts[i], levels[i], texts[i] = l.Step, int32(l.Seq), l.T, l.Level, l.Text
	}
	_, err := tx.Exec(ctx, `INSERT INTO log_chunks
		(tenant, repo, run_id, attempt, workflow, job_id, job, step, seq, t, level, text)
		SELECT $1, $2, $3, $4, $5, $6, $7, u.step, u.seq, u.t, u.level, u.text
		FROM unnest($8::text[], $9::int[], $10::timestamptz[], $11::text[], $12::text[]) AS u(step, seq, t, level, text)
		ON CONFLICT DO NOTHING`,
		tenant, in.Ref.Repo, in.Ref.ID, in.Ref.Attempt, in.Workflow, in.JobID, in.Job, steps, seqs, ts, levels, texts)
	return err
}

// JobLog returns the stored-log record of a job.
func (p *postgres) JobLog(ctx context.Context, ref model.RunRef, jobID int64) (logs.Record, bool, error) {
	if err := validRef(ref); err != nil {
		return logs.Record{}, false, err
	}
	tenant, err := tenantForRepo(ctx, ref.Repo)
	if err != nil {
		return logs.Record{}, false, err
	}
	rec := logs.Record{Ref: ref, JobID: jobID}
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT blob_key, size, skipped_lines, truncated, indexed, stored_at FROM job_logs
			WHERE provider = $1 AND repo = $2 AND run_id = $3 AND attempt = $4 AND job_id = $5`,
			ref.Provider, ref.Repo, ref.ID, ref.Attempt, jobID).
			Scan(&rec.BlobKey, &rec.Size, &rec.SkippedLines, &rec.Truncated, &rec.Indexed, &rec.StoredAt)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return logs.Record{}, false, nil
	}
	if err != nil {
		return logs.Record{}, false, err
	}
	return rec, true, nil
}

// IndexedJobs returns which jobs of the given runs have their lines in the index.
func (p *postgres) IndexedJobs(ctx context.Context, tenant string, repos []string, runIDs []int64) (map[logs.JobKey]bool, error) {
	if err := guardRepos(ctx, tenant, repos); err != nil {
		return nil, err
	}
	out := map[logs.JobKey]bool{}
	if len(repos) == 0 || len(runIDs) == 0 {
		return out, nil
	}
	err := p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT repo, run_id, attempt, job_id FROM job_logs
			WHERE repo = ANY($1) AND run_id = ANY($2) AND indexed`, repos, runIDs)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k logs.JobKey
			if err := rows.Scan(&k.Repo, &k.RunID, &k.Attempt, &k.JobID); err != nil {
				return err
			}
			out[k] = true
		}
		return rows.Err()
	})
	return out, err
}

type logQueryBuilder struct {
	where []string
	args  []any
}

func (b *logQueryBuilder) arg(v any) string {
	b.args = append(b.args, v)
	return "$" + strconv.Itoa(len(b.args))
}

func lowered(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(s)
	}
	return out
}

func (b *logQueryBuilder) substring(col string, f logs.Filter) {
	if len(f.Include) > 0 {
		b.where = append(b.where, fmt.Sprintf("EXISTS (SELECT 1 FROM unnest(%s::text[]) AS u(v) WHERE position(u.v IN lower(%s)) > 0)", b.arg(lowered(f.Include)), col))
	}
	if len(f.Exclude) > 0 {
		b.where = append(b.where, fmt.Sprintf("NOT EXISTS (SELECT 1 FROM unnest(%s::text[]) AS u(v) WHERE position(u.v IN lower(%s)) > 0)", b.arg(lowered(f.Exclude)), col))
	}
}

func (b *logQueryBuilder) exact(expr string, f logs.Filter) {
	if len(f.Include) > 0 {
		b.where = append(b.where, expr+" = ANY("+b.arg(lowered(f.Include))+"::text[])")
	}
	if len(f.Exclude) > 0 {
		b.where = append(b.where, expr+" <> ALL("+b.arg(lowered(f.Exclude))+"::text[])")
	}
}

func buildLogSearch(q logs.Query) (string, []any) {
	b := &logQueryBuilder{}
	b.where = append(b.where, "tenant = "+b.arg(q.Tenant), "repo = ANY("+b.arg(q.Repos)+"::text[])")
	if len(q.RunIDs) > 0 {
		b.where = append(b.where, "run_id = ANY("+b.arg(q.RunIDs)+"::bigint[])")
	}
	if !q.Since.IsZero() {
		b.where = append(b.where, "t >= "+b.arg(q.Since.UTC()))
	}
	if !q.Until.IsZero() {
		b.where = append(b.where, "t <= "+b.arg(q.Until.UTC()))
	}
	if strings.TrimSpace(q.Text) != "" {
		b.where = append(b.where, "tsv @@ websearch_to_tsquery('simple', "+b.arg(q.Text)+")")
	}
	b.substring("repo", q.Repo)
	b.substring("workflow", q.Workflow)
	b.substring("job", q.Job)
	b.substring("step", q.Step)
	b.exact("level", q.Level)
	b.exact("run_id::text", q.Run)
	limit := logSearchCap
	if q.Limit > 0 {
		limit = min(q.Limit, logSearchCap)
	}
	sql := "SELECT t, repo, workflow, run_id, attempt, job, job_id, step, level, text FROM log_chunks WHERE " +
		strings.Join(b.where, " AND ") + " ORDER BY t DESC, seq DESC LIMIT " + strconv.Itoa(limit)
	return sql, b.args
}

// SearchLogs streams the lines of q, newest first, to fn until fn returns false or the cap is reached.
func (p *postgres) SearchLogs(ctx context.Context, q logs.Query, fn func(model.LogLine) bool) error {
	if err := guardRepos(ctx, q.Tenant, q.Repos); err != nil {
		return err
	}
	if len(q.Repos) == 0 {
		return nil
	}
	sql, args := buildLogSearch(q)
	return p.withTenant(ctx, q.Tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var l model.LogLine
			if err := rows.Scan(&l.T, &l.Repo, &l.Workflow, &l.RunID, &l.Attempt, &l.Job, &l.JobID, &l.Step, &l.Level, &l.Text); err != nil {
				return err
			}
			l.T = l.T.UTC()
			if !fn(l) {
				break
			}
		}
		return rows.Err()
	})
}
