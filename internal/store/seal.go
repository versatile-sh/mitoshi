package store

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxChunkBytes     = 256 << 20
	sealScanLimit     = 500
	sealLockNamespace = "seal:"
)

// SampleSealer packs the samples of finished jobs into one compressed chunk per job.
type SampleSealer interface {
	SealRun(ctx context.Context, ref model.RunRef) (int, error)
	SealIdle(ctx context.Context, now time.Time, idle time.Duration) (int, error)
}

func encodeChunk(samples []model.Sample) ([]byte, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	enc := json.NewEncoder(zw)
	for _, s := range samples {
		if err := enc.Encode(s); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func decodeChunk(payload []byte) ([]model.Sample, error) {
	zr, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("store: sample chunk: %w", err)
	}
	defer func() { _ = zr.Close() }()
	var out []model.Sample
	sc := bufio.NewScanner(io.LimitReader(zr, maxChunkBytes))
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for sc.Scan() {
		var s model.Sample
		if err := json.Unmarshal(sc.Bytes(), &s); err != nil {
			return nil, fmt.Errorf("store: sample chunk: %w", err)
		}
		out = append(out, s)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("store: sample chunk: %w", err)
	}
	return out, nil
}

func mergeSamples(lists ...[]model.Sample) []model.Sample {
	seen := map[sampleKey]struct{}{}
	var out []model.Sample
	for _, l := range lists {
		for _, s := range l {
			k := keyOf(s)
			if _, dup := seen[k]; dup {
				continue
			}
			seen[k] = struct{}{}
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b model.Sample) int {
		if c := a.T.Compare(b.T); c != 0 {
			return c
		}
		switch {
		case a.Seq < b.Seq:
			return -1
		case a.Seq > b.Seq:
			return 1
		}
		return 0
	})
	return out
}

func chunkSamples(ctx context.Context, tx pgx.Tx, ref model.RunRef, jobID int64) ([]model.Sample, error) {
	rows, err := tx.Query(ctx, `SELECT payload FROM sample_chunks
		WHERE provider = $1 AND repo = $2 AND run_id = $3 AND attempt = $4 AND ($5 < 0 OR job_id = $5)`,
		ref.Provider, ref.Repo, ref.ID, ref.Attempt, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Sample
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		ss, err := decodeChunk(payload)
		if err != nil {
			return nil, err
		}
		out = append(out, ss...)
	}
	return out, rows.Err()
}

func jobLockKey(ref model.RunRef, jobID int64) string {
	return fmt.Sprintf("%s%s:%s:%d:%d:%d", sealLockNamespace, ref.Provider, ref.Repo, ref.ID, ref.Attempt, jobID)
}

func (p *postgres) hotJobs(ctx context.Context, tenant string, ref model.RunRef) ([]int64, error) {
	var jobs []int64
	err := p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT DISTINCT job_id FROM samples
			WHERE provider = $1 AND repo = $2 AND run_id = $3 AND attempt = $4 ORDER BY job_id`,
			ref.Provider, ref.Repo, ref.ID, ref.Attempt)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			jobs = append(jobs, id)
		}
		return rows.Err()
	})
	return jobs, err
}

// SealRun seals every job of the run that still has hot rows and returns how many it sealed.
func (p *postgres) SealRun(ctx context.Context, ref model.RunRef) (int, error) {
	if err := validRef(ref); err != nil {
		return 0, err
	}
	tenant, err := tenantForRepo(ctx, ref.Repo)
	if err != nil {
		return 0, err
	}
	jobs, err := p.hotJobs(ctx, tenant, ref)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range jobs {
		sealed, err := p.sealJob(ctx, tenant, ref, id)
		if err != nil {
			return n, err
		}
		if sealed {
			n++
		}
	}
	return n, nil
}

type idleJob struct {
	ref model.RunRef
	job int64
}

// SealIdle seals the jobs whose newest hot row is older than idle at now, up to a bounded batch, and returns how many it sealed.
func (p *postgres) SealIdle(ctx context.Context, now time.Time, idle time.Duration) (int, error) {
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
	cutoff := now.Add(-idle).UTC()
	var found []idleJob
	err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT provider, repo, run_id, attempt, job_id FROM samples
			WHERE t < $1 GROUP BY provider, repo, run_id, attempt, job_id HAVING max(t) < $1 LIMIT $2`, cutoff, sealScanLimit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var j idleJob
			if err := rows.Scan(&j.ref.Provider, &j.ref.Repo, &j.ref.ID, &j.ref.Attempt, &j.job); err != nil {
				return err
			}
			found = append(found, j)
		}
		return rows.Err()
	})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, j := range found {
		owner, _, err := splitRepo(j.ref.Repo)
		if err != nil {
			continue
		}
		sealed, err := p.sealJob(ctx, owner, j.ref, j.job)
		if err != nil {
			return n, err
		}
		if sealed {
			n++
		}
	}
	return n, nil
}

func (p *postgres) firstHot(ctx context.Context, tenant string, ref model.RunRef, jobID int64) (time.Time, bool, error) {
	var first *time.Time
	err := p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT min(t) FROM samples
			WHERE provider = $1 AND repo = $2 AND run_id = $3 AND attempt = $4 AND job_id = $5`,
			ref.Provider, ref.Repo, ref.ID, ref.Attempt, jobID).Scan(&first)
	})
	if err != nil || first == nil {
		return time.Time{}, false, err
	}
	return *first, true, nil
}

func (p *postgres) sealJob(ctx context.Context, tenant string, ref model.RunRef, jobID int64) (bool, error) {
	first, found, err := p.firstHot(ctx, tenant, ref, jobID)
	if err != nil || !found {
		return false, err
	}
	if err := p.ensureChunkDay(ctx, first); err != nil {
		return false, err
	}
	sealed := false
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		sealed = false
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", jobLockKey(ref, jobID)); err != nil {
			return err
		}
		hot, err := takeHot(ctx, tx, ref, jobID)
		if err != nil || len(hot) == 0 {
			return err
		}
		existing, err := chunkSamples(ctx, tx, ref, jobID)
		if err != nil {
			return err
		}
		merged := mergeSamples(existing, hot)
		payload, err := encodeChunk(merged)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sample_chunks
			WHERE provider = $1 AND repo = $2 AND run_id = $3 AND attempt = $4 AND job_id = $5`,
			ref.Provider, ref.Repo, ref.ID, ref.Attempt, jobID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO sample_chunks
			(tenant, provider, repo, run_id, attempt, job_id, t_from, t_to, n, payload)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			tenant, ref.Provider, ref.Repo, ref.ID, ref.Attempt, jobID,
			merged[0].T.UTC(), merged[len(merged)-1].T.UTC(), len(merged), payload); err != nil {
			return err
		}
		sealed = true
		return nil
	})
	return sealed, err
}

func takeHot(ctx context.Context, tx pgx.Tx, ref model.RunRef, jobID int64) ([]model.Sample, error) {
	rows, err := tx.Query(ctx, `WITH d AS (
			DELETE FROM samples
			WHERE provider = $1 AND repo = $2 AND run_id = $3 AND attempt = $4 AND job_id = $5
			RETURNING data)
		SELECT data FROM d`, ref.Provider, ref.Repo, ref.ID, ref.Attempt, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Sample
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var s model.Sample
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
