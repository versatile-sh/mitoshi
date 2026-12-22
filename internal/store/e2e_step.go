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

func (m *memory) E2EStep(ctx context.Context, repo string, do func(context.Context, model.E2ETx) error) error {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return err
	}
	m.e2eStep.Lock()
	defer m.e2eStep.Unlock()
	return do(ctx, m)
}

func (f *fileStore) E2EStep(ctx context.Context, repo string, do func(context.Context, model.E2ETx) error) error {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return err
	}
	f.e2eStep.Lock()
	defer f.e2eStep.Unlock()
	return do(ctx, f)
}

type e2eTx struct{ tx pgx.Tx }

func (p *postgres) inE2E(ctx context.Context, repo string, do func(e2eTx) error) error {
	tenant, err := tenantForRepo(ctx, repo)
	if err != nil {
		return err
	}
	return p.withTenant(ctx, tenant, func(tx pgx.Tx) error { return do(e2eTx{tx}) })
}

func (p *postgres) E2EStep(ctx context.Context, repo string, do func(context.Context, model.E2ETx) error) error {
	return p.inE2E(ctx, repo, func(t e2eTx) error {
		if _, err := t.tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended(lower($1), 28))", repo); err != nil {
			return err
		}
		return do(ctx, t)
	})
}

func (p *postgres) PutE2E(ctx context.Context, rec model.E2ERecord) error {
	return p.E2EStep(ctx, rec.Ref.Repo, func(ctx context.Context, tx model.E2ETx) error { return tx.PutE2E(ctx, rec) })
}

func (p *postgres) E2ERuns(ctx context.Context, repo string, w model.E2EWindow) (out []model.E2ERunSummary, more bool, err error) {
	err = p.inE2E(ctx, repo, func(t e2eTx) error {
		out, more, err = t.E2ERuns(ctx, repo, w)
		return err
	})
	return out, more, err
}

func (p *postgres) E2EFacts(ctx context.Context, repo string, w model.E2EWindow) (out []model.E2ETestFact, more bool, err error) {
	err = p.inE2E(ctx, repo, func(t e2eTx) error {
		out, more, err = t.E2EFacts(ctx, repo, w)
		return err
	})
	return out, more, err
}
