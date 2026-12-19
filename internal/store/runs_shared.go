package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const mergedRunData = `CASE WHEN EXCLUDED.data ? 'jobs' OR NOT runs.data ? 'jobs' THEN EXCLUDED.data
	ELSE EXCLUDED.data || jsonb_build_object('jobs', runs.data->'jobs') END`

var _ model.RevisionedRuns = (*postgres)(nil)

// UpsertRun writes r unless the stored run has a newer GitHub update, keeping the stored jobs when r carries none; the revision grows only when the run changed.
func (p *postgres) UpsertRun(ctx context.Context, r model.Run) (model.RunWrite, error) {
	if err := validRef(r.RunRef); err != nil {
		return model.RunWrite{}, err
	}
	tenant, err := tenantForRepo(ctx, r.Repo)
	if err != nil {
		return model.RunWrite{}, err
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return model.RunWrite{}, err
	}
	var rev int64
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO runs
			(tenant, provider, repo, run_id, attempt, workflow, workflow_path, branch, status, created_at, data, github_updated_at, rev)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,1)
			ON CONFLICT (provider, repo, run_id, attempt) DO UPDATE SET
			workflow = EXCLUDED.workflow, workflow_path = EXCLUDED.workflow_path, branch = EXCLUDED.branch,
			status = EXCLUDED.status, created_at = EXCLUDED.created_at,
			data = `+mergedRunData+`,
			github_updated_at = EXCLUDED.github_updated_at, rev = runs.rev + 1
			WHERE EXCLUDED.github_updated_at >= runs.github_updated_at
			AND (`+mergedRunData+` - 'observed_at') IS DISTINCT FROM (runs.data - 'observed_at')
			RETURNING rev`,
			tenant, r.Provider, r.Repo, r.ID, r.Attempt, r.Workflow, r.WorkflowPath, r.Branch, string(r.Status), r.CreatedAt, raw, r.UpdatedAt).Scan(&rev)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.RunWrite{}, nil
	}
	if err != nil {
		return model.RunWrite{}, err
	}
	return model.RunWrite{Rev: rev, Applied: true}, nil
}

// GetRunRev returns a run with its persisted revision; attempt zero selects the latest attempt.
func (p *postgres) GetRunRev(ctx context.Context, ref model.RunRef) (model.Run, int64, bool, error) {
	if err := validRef(ref); err != nil {
		return model.Run{}, 0, false, err
	}
	tenant, err := tenantForRepo(ctx, ref.Repo)
	if err != nil {
		return model.Run{}, 0, false, err
	}
	var raw []byte
	var rev int64
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT data, rev FROM runs
			WHERE provider = $1 AND repo = $2 AND run_id = $3 AND ($4 = 0 OR attempt = $4)
			ORDER BY attempt DESC LIMIT 1`,
			ref.Provider, ref.Repo, ref.ID, ref.Attempt).Scan(&raw, &rev)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Run{}, 0, false, nil
	}
	if err != nil {
		return model.Run{}, 0, false, err
	}
	var r model.Run
	if err := json.Unmarshal(raw, &r); err != nil {
		return model.Run{}, 0, false, err
	}
	return r, rev, true, nil
}

var _ model.CompletionClaims = (*postgres)(nil)

// Claim records the completion of ref once; it is true only for the caller that inserted the row.
func (p *postgres) Claim(ctx context.Context, ref model.RunRef) (bool, error) {
	if err := validRef(ref); err != nil {
		return false, err
	}
	tenant, err := tenantForRepo(ctx, ref.Repo)
	if err != nil {
		return false, err
	}
	var one int
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO run_completions (tenant, provider, repo, run_id, attempt)
			VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING RETURNING 1`,
			tenant, ref.Provider, ref.Repo, ref.ID, ref.Attempt).Scan(&one)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
