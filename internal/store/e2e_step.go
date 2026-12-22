package store

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	_ model.E2EStepper = (*memory)(nil)
	_ model.E2EStepper = (*fileStore)(nil)
	_ model.E2EStepper = (*postgres)(nil)
)

func (m *memory) E2EStep(ctx context.Context, _ string, do func(context.Context, model.E2ETx) error) error {
	m.e2eStep.Lock()
	defer m.e2eStep.Unlock()
	return do(ctx, m)
}

func (f *fileStore) E2EStep(ctx context.Context, _ string, do func(context.Context, model.E2ETx) error) error {
	f.e2eStep.Lock()
	defer f.e2eStep.Unlock()
	return do(ctx, f)
}

type e2eTx struct{ tx pgx.Tx }

func (p *postgres) E2EStep(ctx context.Context, repo string, do func(context.Context, model.E2ETx) error) error {
	tenant, err := tenantForRepo(ctx, repo)
	if err != nil {
		return err
	}
	return p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		if err := lockE2E(ctx, tx, repo); err != nil {
			return err
		}
		return do(ctx, e2eTx{tx})
	})
}

func (t e2eTx) PutE2E(ctx context.Context, rec model.E2ERecord) error {
	rows, err := rowsOfE2E(ctx, rec)
	if err != nil {
		return err
	}
	return rows.write(ctx, t.tx)
}

func (t e2eTx) E2ERuns(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ERunSummary, bool, error) {
	return e2eSummaries(ctx, t.tx, repo, w)
}

func (t e2eTx) E2EFacts(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ETestFact, bool, error) {
	return e2eFacts(ctx, t.tx, repo, w)
}
