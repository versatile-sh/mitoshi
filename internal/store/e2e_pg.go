package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type specMediaRow struct {
	Key   string           `json:"key"`
	Media []model.E2EMedia `json:"media"`
}

const e2eRunWhere = " WHERE provider = $1 AND repo = $2 AND run_id = $3 AND attempt = $4"

type e2eRows struct {
	tenant             string
	ref                model.RunRef
	runs, tests, media [][]any
}

func rowsOfE2E(ctx context.Context, rec model.E2ERecord) (e2eRows, error) {
	if err := validRef(rec.Ref); err != nil {
		return e2eRows{}, err
	}
	tenant, err := tenantForRepo(ctx, rec.Ref.Repo)
	if err != nil {
		return e2eRows{}, err
	}
	ref := rec.Ref
	var runs, tests, media [][]any
	coverage, err := json.Marshal(rec.Report().Coverage)
	if err != nil {
		return e2eRows{}, err
	}
	addMedia := func(m model.E2EMedia) error {
		raw, err := json.Marshal(m)
		if err != nil {
			return err
		}
		loc, err := json.Marshal(m.Loc)
		media = append(media, []any{tenant, ref.Provider, ref.Repo, ref.ID, ref.Attempt, m.ID, rec.At, raw, loc})
		return err
	}
	for _, r := range rec.Runs {
		for _, t := range r.Tests {
			row, err := json.Marshal(t.Test)
			if err != nil {
				return e2eRows{}, err
			}
			attempts, err := json.Marshal(t.Attempts)
			if err != nil {
				return e2eRows{}, err
			}
			tests = append(tests, []any{tenant, ref.Provider, ref.Repo, ref.ID, ref.Attempt, t.Test.ID, r.Run.Framework, rec.At, row, attempts})
			for _, a := range t.Attempts {
				for _, m := range a.Media {
					if err := addMedia(m); err != nil {
						return e2eRows{}, err
					}
				}
			}
		}
		spec := []specMediaRow{}
		for key, list := range r.SpecMedia {
			spec = append(spec, specMediaRow{key, list})
			for _, m := range list {
				if err := addMedia(m); err != nil {
					return e2eRows{}, err
				}
			}
		}
		specRaw, err := json.Marshal(spec)
		if err != nil {
			return e2eRows{}, err
		}
		n := len(r.Run.Tests)
		r.Run.Tests = nil
		report, err := json.Marshal(r.Run)
		if err != nil {
			return e2eRows{}, err
		}
		runs = append(runs, []any{
			tenant, ref.Provider, ref.Repo, ref.ID, ref.Attempt, r.Run.Framework, rec.At, rec.RunNumber, rec.Workflow, rec.Branch, rec.SHA, rec.RefClass,
			n, report, specRaw, coverage,
		})
	}
	return e2eRows{tenant, ref, runs, tests, media}, nil
}

func (r e2eRows) write(ctx context.Context, tx pgx.Tx) error {
	for _, table := range []string{"e2e_runs", "e2e_tests", "e2e_media"} {
		if _, err := tx.Exec(ctx, "DELETE FROM "+table+e2eRunWhere, r.ref.Provider, r.ref.Repo, r.ref.ID, r.ref.Attempt); err != nil {
			return err
		}
	}
	key := []string{"tenant", "provider", "repo", "run_id", "attempt"}
	for _, c := range []struct {
		table string
		cols  []string
		rows  [][]any
	}{
		{"e2e_runs", append(key[:5:5], "framework", "at", "run_number", "workflow", "branch", "sha", "ref_class", "tests", "report", "spec_media", "coverage"), r.runs},
		{"e2e_tests", append(key[:5:5], "test_id", "framework", "at", "test", "attempts"), r.tests},
		{"e2e_media", append(key[:5:5], "media_id", "at", "media", "location"), r.media},
	} {
		if err := insertRows(ctx, tx, c.table, c.cols, c.rows); err != nil {
			return err
		}
	}
	return nil
}

func lockE2E(ctx context.Context, tx pgx.Tx, repo string) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 28))", repo)
	return err
}

func (p *postgres) PutE2E(ctx context.Context, rec model.E2ERecord) error {
	rows, err := rowsOfE2E(ctx, rec)
	if err != nil {
		return err
	}
	return p.withTenant(ctx, rows.tenant, func(tx pgx.Tx) error {
		if err := lockE2E(ctx, tx, rec.Ref.Repo); err != nil {
			return err
		}
		return rows.write(ctx, tx)
	})
}

const insertBatch = 500

func insertRows(ctx context.Context, tx pgx.Tx, table string, cols []string, rows [][]any) error {
	query := "INSERT INTO " + table + " ("
	values := ") VALUES ("
	for i, c := range cols {
		if i > 0 {
			query += ", "
			values += ", "
		}
		query += c
		values += "$" + strconv.Itoa(i+1)
	}
	query += values + ") ON CONFLICT DO NOTHING"
	for len(rows) > 0 {
		n := min(len(rows), insertBatch)
		batch := &pgx.Batch{}
		for _, r := range rows[:n] {
			batch.Queue(query, r...)
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
		rows = rows[n:]
	}
	return nil
}

func scanE2ERun(rows pgx.Rows) (model.E2ERecord, model.E2ERunRecord, int, error) {
	var rec model.E2ERecord
	var run model.E2ERunRecord
	var report, spec, coverage []byte
	tests := 0
	err := rows.Scan(&rec.Ref.Provider, &rec.Ref.Repo, &rec.Ref.ID, &rec.Ref.Attempt, &rec.At, &rec.RunNumber, &rec.Workflow, &rec.Branch, &rec.SHA, &rec.RefClass,
		&tests, &report, &spec, &coverage)
	if err != nil {
		return rec, run, 0, err
	}
	rec.At = rec.At.UTC()
	var media []specMediaRow
	if err := errors.Join(json.Unmarshal(report, &run.Run), json.Unmarshal(spec, &media), json.Unmarshal(coverage, &rec.Coverage)); err != nil {
		return rec, run, 0, err
	}
	run.SpecMedia = map[string][]model.E2EMedia{}
	for _, m := range media {
		run.SpecMedia[m.Key] = m.Media
	}
	return rec, run, tests, nil
}

const e2eRunCols = "SELECT provider, repo, run_id, attempt, at, run_number, workflow, branch, sha, ref_class, tests, report, spec_media, coverage FROM e2e_runs"

func (p *postgres) e2eRecord(ctx context.Context, ref model.RunRef, testID string, attempts bool) (model.E2ERecord, bool, error) {
	if err := validRef(ref); err != nil {
		return model.E2ERecord{}, false, err
	}
	tenant, err := tenantForRepo(ctx, ref.Repo)
	if err != nil {
		return model.E2ERecord{}, false, err
	}
	var rec model.E2ERecord
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, e2eRunCols+e2eRunWhere+" ORDER BY framework", ref.Provider, ref.Repo, ref.ID, ref.Attempt)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			head, run, _, err := scanE2ERun(rows)
			if err != nil {
				return err
			}
			run.Run.Tests = []model.E2ETest{}
			head.Runs = append(rec.Runs, run)
			rec = head
		}
		if rows.Err() != nil || len(rec.Runs) == 0 {
			return rows.Err()
		}
		column := "NULL::json"
		if attempts {
			column = "attempts"
		}
		list, err := tx.Query(ctx, "SELECT framework, test, "+column+" FROM e2e_tests"+e2eRunWhere+" AND ($5 = '' OR test_id = $5)", ref.Provider, ref.Repo, ref.ID, ref.Attempt, testID)
		if err != nil {
			return err
		}
		defer list.Close()
		for list.Next() {
			var framework string
			var test, detail []byte
			if err := list.Scan(&framework, &test, &detail); err != nil {
				return err
			}
			var t model.E2ETestRecord
			if err := json.Unmarshal(test, &t.Test); err != nil {
				return err
			}
			if attempts {
				if err := json.Unmarshal(detail, &t.Attempts); err != nil {
					return err
				}
			}
			for i := range rec.Runs {
				if rec.Runs[i].Run.Framework == framework {
					rec.Runs[i].Run.Tests = append(rec.Runs[i].Run.Tests, t.Test)
					rec.Runs[i].Tests = append(rec.Runs[i].Tests, t)
				}
			}
		}
		for i := range rec.Runs {
			slices.SortFunc(rec.Runs[i].Run.Tests, compareE2ETests)
			slices.SortFunc(rec.Runs[i].Tests, func(a, b model.E2ETestRecord) int { return compareE2ETests(a.Test, b.Test) })
		}
		return list.Err()
	})
	return rec, err == nil && len(rec.Runs) > 0, err
}

func (p *postgres) E2ERun(ctx context.Context, ref model.RunRef) (model.E2ERunReport, bool, error) {
	rec, ok, err := p.e2eRecord(ctx, ref, "", false)
	if err != nil || !ok {
		return model.E2ERunReport{}, false, err
	}
	return rec.Report(), true, nil
}

func (p *postgres) E2ETest(ctx context.Context, ref model.RunRef, testID string) (model.E2ETestDetail, bool, error) {
	if testID == "" {
		return model.E2ETestDetail{}, false, nil
	}
	rec, _, err := p.e2eRecord(ctx, ref, testID, true)
	if err != nil {
		return model.E2ETestDetail{}, false, err
	}
	for _, r := range rec.Runs {
		for _, t := range r.Tests {
			return r.Detail(t), true, nil
		}
	}
	return model.E2ETestDetail{}, false, nil
}

func (p *postgres) E2EAttempts(ctx context.Context, ref model.RunRef) ([]model.E2ETestDetail, error) {
	rec, _, err := p.e2eRecord(ctx, ref, "", true)
	var out []model.E2ETestDetail
	for _, r := range rec.Runs {
		for _, t := range r.Tests {
			out = append(out, r.Detail(t))
		}
	}
	return out, err
}

func (p *postgres) E2EMedia(ctx context.Context, ref model.RunRef, mediaID string) (model.E2EMedia, bool, error) {
	if err := validRef(ref); err != nil {
		return model.E2EMedia{}, false, err
	}
	tenant, err := tenantForRepo(ctx, ref.Repo)
	if err != nil {
		return model.E2EMedia{}, false, err
	}
	var m model.E2EMedia
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		var raw, loc []byte
		if err := tx.QueryRow(ctx, "SELECT media, location FROM e2e_media"+e2eRunWhere+" AND media_id = $5", ref.Provider, ref.Repo, ref.ID, ref.Attempt, mediaID).Scan(&raw, &loc); err != nil {
			return err
		}
		return errors.Join(json.Unmarshal(raw, &m), json.Unmarshal(loc, &m.Loc))
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.E2EMedia{}, false, nil
	}
	return m, err == nil, err
}

const e2eWindowWhere = ` WHERE lower(repo) = lower($1) AND ($2::timestamptz IS NULL OR at >= $2) AND ($3::timestamptz IS NULL OR at < $3)
	AND ($4 = '' OR lower(workflow) = lower($4)) AND ($5 = '' OR ref_class = $5) AND ($6 = '' OR sha = $6)`

func e2eWindowArgs(repo string, w model.E2EWindow) []any {
	at := func(t time.Time) any {
		if t.IsZero() {
			return nil
		}
		return t
	}
	return []any{repo, at(w.Since), at(w.Until), w.Workflow, w.RefClass, w.SHA}
}

type e2eRunRow struct {
	rec   model.E2ERecord
	run   model.E2ERunRecord
	tests int
}

func e2eWindowRuns(ctx context.Context, tx pgx.Tx, repo string, w model.E2EWindow) ([]e2eRunRow, bool, error) {
	limit := e2eLimit(w)
	rows, err := tx.Query(ctx, e2eRunCols+e2eWindowWhere+" ORDER BY at DESC, run_id DESC, attempt DESC, framework LIMIT $7", append(e2eWindowArgs(repo, w), 2*limit+1)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []e2eRunRow
	runs := 0
	for rows.Next() {
		rec, run, tests, err := scanE2ERun(rows)
		if err != nil {
			return nil, false, err
		}
		if len(out) == 0 || out[len(out)-1].rec.Ref != rec.Ref {
			if runs++; runs > limit {
				return out, true, nil
			}
		}
		out = append(out, e2eRunRow{rec, run, tests})
	}
	return out, false, rows.Err()
}

func e2eSummaries(ctx context.Context, tx pgx.Tx, repo string, w model.E2EWindow) ([]model.E2ERunSummary, bool, error) {
	runs, more, err := e2eWindowRuns(ctx, tx, repo, w)
	var out []model.E2ERunSummary
	for _, r := range runs {
		out = append(out, r.rec.Summary(r.run.Run))
	}
	return out, more, err
}

func (p *postgres) E2ERuns(ctx context.Context, repo string, w model.E2EWindow) (out []model.E2ERunSummary, more bool, err error) {
	tenant, err := tenantForRepo(ctx, repo)
	if err != nil {
		return nil, false, err
	}
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		out, more, err = e2eSummaries(ctx, tx, repo, w)
		return err
	})
	return out, more, err
}

func e2eFacts(ctx context.Context, tx pgx.Tx, repo string, w model.E2EWindow) ([]model.E2ETestFact, bool, error) {
	runs, more, err := e2eWindowRuns(ctx, tx, repo, w)
	if err != nil {
		return nil, false, err
	}
	type key struct {
		id      int64
		attempt int
	}
	order := map[key]int{}
	var heads []model.E2ERecord
	var ids []int64
	var attempts []int32
	tests := 0
	for _, r := range runs {
		k := key{r.rec.Ref.ID, r.rec.Ref.Attempt}
		tests += r.tests
		if _, seen := order[k]; seen {
			continue
		}
		if len(ids) > 0 && tests > maxE2EFacts {
			more = true
			break
		}
		order[k] = len(heads)
		heads = append(heads, r.rec)
		ids, attempts = append(ids, k.id), append(attempts, int32(k.attempt))
	}
	rows, err := tx.Query(ctx, `SELECT t.run_id, t.attempt, t.framework, t.test FROM e2e_tests t
		JOIN unnest($2::bigint[], $3::int[]) AS r(run_id, attempt) ON r.run_id = t.run_id AND r.attempt = t.attempt
		WHERE lower(t.repo) = lower($1) AND (cardinality($4::text[]) = 0 OR t.test_id = ANY($4))`, repo, ids, attempts, append([]string{}, w.Tests...))
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	perRun := make([][]model.E2ETestFact, len(heads))
	for rows.Next() {
		var k key
		var f model.E2ETestFact
		var raw []byte
		if err := rows.Scan(&k.id, &k.attempt, &f.Framework, &raw); err != nil {
			return nil, false, err
		}
		if err := json.Unmarshal(raw, &f.Test); err != nil {
			return nil, false, err
		}
		i := order[k]
		f.RefClass, f.Result = heads[i].RefClass, heads[i].Result(f.Test)
		perRun[i] = append(perRun[i], f)
	}
	var out []model.E2ETestFact
	for _, list := range perRun {
		out = append(out, list...)
	}
	return out, more, rows.Err()
}

func (p *postgres) E2EFacts(ctx context.Context, repo string, w model.E2EWindow) (out []model.E2ETestFact, more bool, err error) {
	tenant, err := tenantForRepo(ctx, repo)
	if err != nil {
		return nil, false, err
	}
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		out, more, err = e2eFacts(ctx, tx, repo, w)
		return err
	})
	return out, more, err
}

func (p *postgres) PruneE2E(ctx context.Context, before time.Time) (int, error) {
	n := 0
	err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		for _, table := range []string{"e2e_media", "e2e_tests", "e2e_runs"} {
			tag, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE at < $1", before)
			if err != nil {
				return err
			}
			n += int(tag.RowsAffected())
		}
		return nil
	})
	return n, err
}
