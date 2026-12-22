package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const e2eShortCols = `summary, CASE WHEN summary IS NULL THEN report END, CASE WHEN summary IS NULL THEN coverage END,
	CASE WHEN summary IS NULL THEN (SELECT count(DISTINCT s ->> 'path') FROM json_array_elements(report -> 'specs') s) ELSE 0 END`

const e2eCausesOf = `SELECT framework, COALESCE(failures, json_build_object('groups', report -> 'failure_groups', 'tests', (
	SELECT COALESCE(json_agg(t.test), '[]') FROM e2e_tests t
	WHERE t.provider = r.provider AND t.repo = r.repo AND t.run_id = r.run_id AND t.attempt = r.attempt AND t.framework = r.framework
		AND t.test_id IN (SELECT json_array_elements_text(g -> 'tests') FROM json_array_elements(r.report -> 'failure_groups') g))))
	FROM e2e_runs r` + e2eRunWhere

type e2eShortRun struct {
	ref       model.RunRef
	tools     []e2eShort
	hasCauses bool
}

func e2eShorts(ctx context.Context, tx pgx.Tx, repo string, w model.E2EWindow) (runs []e2eShortRun, more bool, err error) {
	var summary, report, coverage []byte
	specs := 0
	more, err = e2eWindow(ctx, tx, repo, w, maxE2EBriefs, e2eShortCols, func(rec model.E2ERecord) error {
		var short e2eShort
		if summary != nil {
			if err := json.Unmarshal(summary, &short); err != nil {
				return err
			}
		} else {
			run, err := listedE2E(report)
			if err := errors.Join(err, json.Unmarshal(coverage, &rec.Coverage)); err != nil {
				return err
			}
			short = e2eShort{rec.Summary(run), true}
			short.Specs = specs
		}
		if len(runs) == 0 || runs[len(runs)-1].ref != rec.Ref {
			runs = append(runs, e2eShortRun{ref: rec.Ref})
		}
		last := &runs[len(runs)-1]
		last.tools, last.hasCauses = append(last.tools, short), last.hasCauses || short.HasCauses
		return nil
	}, &summary, &report, &coverage, &specs)
	return runs, more, err
}

func (p *postgres) E2ERuns(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ERunSummary, bool, error) {
	tenant, err := tenantForRepo(ctx, repo)
	if err != nil {
		return nil, false, err
	}
	var out []model.E2ERunSummary
	more := false
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		runs, cut, err := e2eShorts(ctx, tx, repo, w)
		for _, r := range runs {
			for _, tool := range r.tools {
				if !tool.OnlyKept() {
					out = append(out, tool.E2ERunSummary)
				}
			}
		}
		more = cut
		return err
	})
	return out, more, err
}

func (p *postgres) E2EFailures(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ERunFailures, bool, error) {
	tenant, err := tenantForRepo(ctx, repo)
	if err != nil {
		return nil, false, err
	}
	var list e2eCauseList
	more := false
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		runs, cut, err := e2eShorts(ctx, tx, repo, w)
		if err != nil {
			return err
		}
		for size := 1; len(runs) > 0 && !list.full(); size = min(2*size, maxE2EBatch) {
			read, err := readE2ECauses(ctx, tx, runs, size, &list)
			if err != nil {
				return err
			}
			runs = runs[read:]
		}
		more = cut || len(runs) > 0
		return nil
	})
	return list.out, more, err
}

func readE2ECauses(ctx context.Context, tx pgx.Tx, runs []e2eShortRun, size int, list *e2eCauseList) (read int, err error) {
	batch, asked := &pgx.Batch{}, 0
	for _, r := range runs {
		if r.hasCauses {
			if batch.Len() == size {
				break
			}
			batch.Queue(e2eCausesOf, r.ref.Provider, r.ref.Repo, r.ref.ID, r.ref.Attempt)
		}
		asked++
	}
	var results pgx.BatchResults
	if batch.Len() > 0 {
		results = tx.SendBatch(ctx, batch)
		defer func() { err = errors.Join(err, results.Close()) }()
	}
	for _, r := range runs[:asked] {
		if list.full() {
			break
		}
		causes := map[string]e2eCauses{}
		if r.hasCauses {
			rows, err := results.Query()
			if err != nil {
				return read, err
			}
			var framework string
			var raw []byte
			if _, err := pgx.ForEachRow(rows, []any{&framework, &raw}, func() error {
				var c e2eCauses
				err := json.Unmarshal(raw, &c)
				causes[framework] = c
				return err
			}); err != nil {
				return read, err
			}
		}
		for _, tool := range r.tools {
			if !tool.OnlyKept() {
				list.add(tool.E2ERunSummary, causes[tool.Framework])
			}
		}
		read++
	}
	return read, nil
}
