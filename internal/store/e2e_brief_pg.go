package store

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func e2eWindowBriefs(ctx context.Context, tx pgx.Tx, repo string, w model.E2EWindow, groups bool) (r briefReader, complete bool, err error) {
	r = briefReader{limit: briefLimit(w), groups: groups}
	rows, err := tx.Query(ctx, "SELECT brief FROM e2e_runs"+e2eWindowWhere+" ORDER BY at DESC, run_id DESC, attempt DESC, framework LIMIT $7",
		append(e2eWindowArgs(repo, w), 2*r.limit+1)...)
	if err != nil {
		return r, false, err
	}
	defer rows.Close()
	var last e2eBrief
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return r, false, err
		}
		b, ok := decodeBrief(raw)
		if !ok || len(b.Runs) == 0 {
			return r, false, nil
		}
		if len(last.Runs) > 0 {
			if a, c := last.Runs[0].Run, b.Runs[0].Run; a.RunID == c.RunID && a.RunAttempt == c.RunAttempt {
				last.Runs = append(last.Runs, b.Runs...)
				continue
			}
			if !r.add(last) {
				return r, true, nil
			}
		}
		last = b
	}
	if len(last.Runs) > 0 {
		r.add(last)
	}
	return r, true, rows.Err()
}

func (p *postgres) e2eBriefs(ctx context.Context, repo string, w model.E2EWindow, groups bool) ([]model.E2ERunFailures, bool, error) {
	tenant, err := tenantForRepo(ctx, repo)
	if err != nil {
		return nil, false, err
	}
	var out []model.E2ERunFailures
	more := false
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		r, complete, err := e2eWindowBriefs(ctx, tx, repo, w, groups)
		if err != nil {
			return err
		}
		if out, more = r.out, r.more; complete {
			return nil
		}
		runs, cut, err := e2eWindowRuns(ctx, tx, repo, w)
		out, more = nil, cut
		for _, row := range runs {
			out = append(out, briefOf(row.rec, row.run).Runs...)
		}
		return err
	})
	return out, more, err
}

func (p *postgres) E2ERuns(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ERunSummary, bool, error) {
	return summariesOf(p.e2eBriefs(ctx, repo, w, false))
}

func (p *postgres) E2EFailures(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ERunFailures, bool, error) {
	return p.e2eBriefs(ctx, repo, w, true)
}
