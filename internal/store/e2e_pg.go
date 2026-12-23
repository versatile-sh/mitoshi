package store

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"iter"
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

func (t e2eTx) PutE2E(ctx context.Context, rec model.E2ERecord) error {
	if err := validRef(rec.Ref); err != nil {
		return err
	}
	tenant, err := tenantForRepo(ctx, rec.Ref.Repo)
	if err != nil {
		return err
	}
	ref := rec.Ref
	for _, table := range []string{"e2e_runs", "e2e_tests", "e2e_media"} {
		if _, err := t.tx.Exec(ctx, "DELETE FROM "+table+e2eRunWhere, ref.Provider, ref.Repo, ref.ID, ref.Attempt); err != nil {
			return err
		}
	}
	key := []any{tenant, ref.Provider, ref.Repo, ref.ID, ref.Attempt}
	for _, table := range []struct {
		name string
		cols []string
		rows iter.Seq2[[]any, error]
	}{
		{"e2e_runs", []string{"framework", "at", "run_number", "workflow", "branch", "sha", "ref_class", "tests", "report", "spec_media", "coverage", "summary", "failures"}, e2eRunRows(rec)},
		{"e2e_tests", []string{"test_id", "framework", "at", "test", "attempts"}, e2eTestRows(rec)},
		{"e2e_media", []string{"media_id", "at", "media", "location"}, e2eMediaRows(rec)},
	} {
		if err := insertRows(ctx, t.tx, table.name, table.cols, key, table.rows); err != nil {
			return err
		}
	}
	return nil
}

func asPlainJSON(values ...any) ([]any, error) {
	out := make([]any, len(values))
	for i, v := range values {
		raw, err := jsonv2.Marshal(v, plainJSON)
		if err != nil {
			return nil, err
		}
		out[i] = raw
	}
	return out, nil
}

func e2eRunRows(rec model.E2ERecord) iter.Seq2[[]any, error] {
	return func(yield func([]any, error) bool) {
		for _, r := range rec.Runs {
			media := []specMediaRow{}
			for key, list := range r.SpecMedia {
				media = append(media, specMediaRow{key, list})
			}
			short, causes := shortE2E(rec, r)
			n := len(r.Run.Tests)
			r.Run.Tests = nil
			raw, err := asPlainJSON(r.Run, media, rec.Report().Coverage, short, causes)
			if !yield(append([]any{r.Run.Framework, rec.At, rec.RunNumber, rec.Workflow, rec.Branch, rec.SHA, rec.RefClass, n}, raw...), err) {
				return
			}
		}
	}
}

func e2eTestRows(rec model.E2ERecord) iter.Seq2[[]any, error] {
	return func(yield func([]any, error) bool) {
		for _, r := range rec.Runs {
			for _, t := range r.Tests {
				raw, err := asPlainJSON(t.Test, t.Attempts)
				if !yield(append([]any{t.Test.ID, r.Run.Framework, rec.At}, raw...), err) {
					return
				}
			}
		}
	}
}

func e2eMediaRows(rec model.E2ERecord) iter.Seq2[[]any, error] {
	return func(yield func([]any, error) bool) {
		stopped := false
		rec.EachMedia(func(m *model.E2EMedia) {
			if stopped {
				return
			}
			raw, err := asPlainJSON(m, m.Loc)
			stopped = !yield(append([]any{m.ID, rec.At}, raw...), err)
		})
	}
}

const (
	insertBatch = 500
	insertBytes = 4 << 20
	maxE2EBatch = 64
)

func insertRows(ctx context.Context, tx pgx.Tx, table string, cols []string, key []any, rows iter.Seq2[[]any, error]) error {
	query := "INSERT INTO " + table + " (tenant, provider, repo, run_id, attempt"
	values := ") VALUES ($1, $2, $3, $4, $5"
	for i, c := range cols {
		query += ", " + c
		values += ", $" + strconv.Itoa(len(key)+i+1)
	}
	query += values + ") ON CONFLICT DO NOTHING"
	batch, size := &pgx.Batch{}, 0
	for r, err := range rows {
		if err != nil {
			return err
		}
		batch.Queue(query, append(key[:len(key):len(key)], r...)...)
		for _, v := range r {
			if raw, ok := v.([]byte); ok {
				size += len(raw)
			}
		}
		if batch.Len() < insertBatch && size < insertBytes {
			continue
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
		batch, size = &pgx.Batch{}, 0
	}
	if batch.Len() == 0 {
		return nil
	}
	return tx.SendBatch(ctx, batch).Close()
}

const e2eRunCols = "SELECT provider, repo, run_id, attempt, at, run_number, workflow, branch, sha, ref_class"

func scanE2EHead(rows pgx.Rows, rest ...any) (model.E2ERecord, error) {
	var rec model.E2ERecord
	err := rows.Scan(append([]any{
		&rec.Ref.Provider, &rec.Ref.Repo, &rec.Ref.ID, &rec.Ref.Attempt, &rec.At, &rec.RunNumber, &rec.Workflow, &rec.Branch, &rec.SHA, &rec.RefClass,
	}, rest...)...)
	rec.At = rec.At.UTC()
	return rec, err
}

func scanE2ERun(rows pgx.Rows) (model.E2ERecord, model.E2ERunRecord, error) {
	var run model.E2ERunRecord
	var report, spec, coverage []byte
	rec, err := scanE2EHead(rows, &report, &spec, &coverage)
	if err != nil {
		return rec, run, err
	}
	var media []specMediaRow
	if err := errors.Join(json.Unmarshal(report, &run.Run), json.Unmarshal(spec, &media), json.Unmarshal(coverage, &rec.Coverage)); err != nil {
		return rec, run, err
	}
	run.SpecMedia = map[string][]model.E2EMedia{}
	for _, m := range media {
		run.SpecMedia[m.Key] = m.Media
	}
	return rec, run, nil
}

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
		rows, err := tx.Query(ctx, e2eRunCols+", report, spec_media, coverage FROM e2e_runs"+e2eRunWhere+" ORDER BY framework", ref.Provider, ref.Repo, ref.ID, ref.Attempt)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			head, run, err := scanE2ERun(rows)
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
	AND ($4 = '' OR lower(workflow) = lower($4)) AND ($5 = '' OR ref_class = $5) AND ($6 = '' OR sha = $6)
	AND ($7 = '' OR branch = $7) AND ($8 = '' OR framework = $8) AND ($9 = '' OR lower(summary ->> 'actor') = lower($9))
	AND ($10 = '' OR EXISTS (SELECT 1 FROM json_array_elements_text(summary -> 'os') v WHERE v = $10))
	AND ($11 = '' OR EXISTS (SELECT 1 FROM json_array_elements_text(summary -> 'tags') v WHERE v = $11))
	AND ($12 = '' OR EXISTS (SELECT 1 FROM json_array_elements_text(summary -> 'projects') v WHERE v = $12)
		OR (summary IS NULL AND EXISTS (SELECT 1 FROM json_array_elements(report -> 'projects') v WHERE v ->> 'name' = $12)))`

func e2eWindowArgs(repo string, w model.E2EWindow) []any {
	at := func(t time.Time) any {
		if t.IsZero() {
			return nil
		}
		return t
	}
	return []any{repo, at(w.Since), at(w.Until), w.Workflow, w.RefClass, w.SHA, w.Branch, w.Framework, w.Actor, w.OS, w.Tag, w.Project}
}

func e2eWindow(ctx context.Context, tx pgx.Tx, repo string, w model.E2EWindow, most int, columns string, visit func(rec model.E2ERecord) error, values ...any) (more bool, err error) {
	limit := e2eLimit(w, most)
	rows, err := tx.Query(ctx, e2eRunCols+", "+columns+` FROM (
		SELECT *, dense_rank() OVER (ORDER BY at DESC, run_id DESC, attempt DESC) AS place FROM e2e_runs`+e2eWindowWhere+`
	) r WHERE place <= $13 ORDER BY place, framework`, append(e2eWindowArgs(repo, w), limit+1)...)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	var last model.RunRef
	runs := 0
	for rows.Next() {
		rec, err := scanE2EHead(rows, values...)
		if err != nil {
			return false, err
		}
		if rec.Ref != last {
			if runs++; runs > limit {
				return true, nil
			}
			last = rec.Ref
		}
		if err := visit(rec); err != nil {
			return false, err
		}
	}
	return false, rows.Err()
}

type e2eRunTests struct {
	rec   model.E2ERecord
	tests int
}

func (t e2eTx) E2EFacts(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ETestFact, bool, error) {
	var runs []e2eRunTests
	n := 0
	more, err := e2eWindow(ctx, t.tx, repo, w, maxE2ERuns, "tests", func(rec model.E2ERecord) error {
		if len(runs) == 0 || runs[len(runs)-1].rec.Ref != rec.Ref {
			runs = append(runs, e2eRunTests{rec: rec})
		}
		if len(w.Tests) > 0 {
			n = min(n, len(w.Tests))
		}
		runs[len(runs)-1].tests += n
		return nil
	}, &n)
	if err != nil {
		return nil, false, err
	}
	sum := 0
	for i, r := range runs {
		if sum += r.tests; i > 0 && sum > maxE2EFacts {
			runs, more = runs[:i], true
			break
		}
	}
	facts := e2eFacts{window: w}
	for size := 1; len(runs) > 0 && !facts.full(); size = min(2*size, maxE2EBatch) {
		read, err := readE2EFacts(ctx, t.tx, runs[:min(size, len(runs))], &facts)
		if err != nil {
			return nil, false, err
		}
		runs = runs[read:]
	}
	return facts.list, more || len(runs) > 0, nil
}

func readE2EFacts(ctx context.Context, tx pgx.Tx, runs []e2eRunTests, facts *e2eFacts) (read int, err error) {
	batch := &pgx.Batch{}
	for _, r := range runs {
		ref := r.rec.Ref
		batch.Queue("SELECT framework, test FROM e2e_tests"+e2eRunWhere+" AND (cardinality($5::text[]) = 0 OR test_id = ANY($5)) AND ($6 = '' OR framework = $6)",
			ref.Provider, ref.Repo, ref.ID, ref.Attempt, append([]string{}, facts.window.Tests...), facts.window.Framework)
	}
	results := tx.SendBatch(ctx, batch)
	defer func() { err = errors.Join(err, results.Close()) }()
	for _, r := range runs {
		if facts.full() {
			break
		}
		rows, err := results.Query()
		if err != nil {
			return read, err
		}
		var framework string
		var raw []byte
		if _, err := pgx.ForEachRow(rows, []any{&framework, &raw}, func() error {
			var t model.E2ETest
			err := json.Unmarshal(raw, &t)
			facts.add(r.rec, framework, t)
			return err
		}); err != nil {
			return read, err
		}
		read++
	}
	return read, nil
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
