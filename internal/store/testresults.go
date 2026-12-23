package store

import (
	"context"
	"encoding/json"
	"math"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	testResultsFile  = "testresults.jsonl"
	maxHistoryRows   = 300000
	maxMemoryResults = 50000
)

var (
	_ model.TestResultStore = (*memory)(nil)
	_ model.TestResultStore = (*fileStore)(nil)
	_ model.TestResultStore = (*postgres)(nil)
)

type resultKey struct {
	ref model.RunRef
	job int64
	seq int64
}

type storedResult struct {
	Provider string           `json:"provider"`
	RunID    int64            `json:"run_id"`
	Attempt  int              `json:"attempt"`
	JobID    int64            `json:"job_id"`
	Result   model.TestResult `json:"result"`
}

func (s storedResult) ref(repo string) model.RunRef {
	return model.RunRef{Provider: s.Provider, Repo: repo, ID: s.RunID, Attempt: s.Attempt}
}

func validResults(ref model.RunRef, jobID int64) error {
	if err := validRef(ref); err != nil || jobID < 0 {
		return ErrInvalidRef
	}
	return nil
}

func cleanResult(r model.TestResult, now time.Time) model.TestResult {
	if r.At.IsZero() {
		r.At = now
	}
	if len(r.Output) > model.MaxResultOutput {
		r.Output = r.Output[len(r.Output)-model.MaxResultOutput:]
	}
	for i, l := range r.Output {
		if len(l) > model.MaxOutputLine {
			r.Output[i] = l[:model.MaxOutputLine]
		}
	}
	r.DurationS = math.Max(r.DurationS, 0)
	return r
}

func rowOf(ref model.RunRef, job int64, r model.TestResult) model.TestHistoryRow {
	return model.TestHistoryRow{RunID: ref.ID, Attempt: ref.Attempt, JobID: job, Pkg: r.Pkg, Name: r.Name, Outcome: r.Outcome, DurationS: r.DurationS, At: r.At}
}

func nameOf(r model.Run) model.RunName {
	return model.RunName{RunNumber: r.Number, Workflow: r.Workflow, Branch: r.Branch, SHA: r.SHA}
}

type runIdent struct {
	id      int64
	attempt int
}

func latestRuns(rows []model.TestHistoryRow, runs int) []model.TestHistoryRow {
	last := map[runIdent]time.Time{}
	for _, r := range rows {
		k := runIdent{r.RunID, r.Attempt}
		if r.At.After(last[k]) {
			last[k] = r.At
		}
	}
	keys := make([]runIdent, 0, len(last))
	for k := range last {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return last[keys[i]].After(last[keys[j]]) })
	if len(keys) > runs {
		keys = keys[:runs]
	}
	keep := map[runIdent]bool{}
	for _, k := range keys {
		keep[k] = true
	}
	out := rows[:0:0]
	for _, r := range rows {
		if keep[runIdent{r.RunID, r.Attempt}] {
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, func(a, b model.TestHistoryRow) int { return b.At.Compare(a.At) })
	return out
}

func (m *memory) PutTestResults(ctx context.Context, ref model.RunRef, jobID int64, rs []model.TestResult) error {
	if err := validResults(ref, jobID); err != nil {
		return err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return err
	}
	now := time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.results == nil {
		m.results = map[resultKey]model.TestResult{}
	}
	for _, r := range rs {
		k := resultKey{ref, jobID, r.Seq}
		if _, dup := m.results[k]; !dup && len(m.results) < maxMemoryResults {
			m.results[k] = cleanResult(r, now)
		}
	}
	return nil
}

func (m *memory) RunTestResults(ctx context.Context, ref model.RunRef) (map[int64][]model.TestResult, error) {
	if err := validRef(ref); err != nil {
		return nil, err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := map[int64][]model.TestResult{}
	for k, r := range m.results {
		if k.ref == ref {
			out[k.job] = append(out[k.job], r)
		}
	}
	for _, list := range out {
		slices.SortFunc(list, func(a, b model.TestResult) int { return int(a.Seq - b.Seq) })
	}
	return out, nil
}

func (m *memory) TestHistory(ctx context.Context, repo string, runs int) ([]model.TestHistoryRow, error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return nil, err
	}
	m.mu.RLock()
	var rows []model.TestHistoryRow
	for k, r := range m.results {
		if strings.EqualFold(k.ref.Repo, repo) {
			rows = append(rows, rowOf(k.ref, k.job, r))
		}
	}
	m.mu.RUnlock()
	return latestRuns(rows, runs), nil
}

func (m *memory) RunNames(ctx context.Context, repo string, refs []model.RunRef) (map[model.RunRef]model.RunName, error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := map[model.RunRef]model.RunName{}
	for _, ref := range refs {
		held, ok := m.runs[ref]
		if !ok || ref.Repo != repo {
			continue
		}
		var r model.Run
		if err := json.Unmarshal(held.raw, &r); err != nil {
			return nil, err
		}
		out[ref] = nameOf(r)
	}
	return out, nil
}

func (m *memory) pruneTestResults(before time.Time) int {
	n := 0
	for k, r := range m.results {
		if r.At.Before(before) {
			delete(m.results, k)
			n++
		}
	}
	return n
}

func (f *fileStore) resultsPath(repo string) (string, error) {
	d, err := f.repoDir(repo)
	if err != nil {
		return "", err
	}
	return f.contained(filepath.Join(d, testResultsFile))
}

func (f *fileStore) PutTestResults(ctx context.Context, ref model.RunRef, jobID int64, rs []model.TestResult) error {
	if err := validResults(ref, jobID); err != nil {
		return err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return err
	}
	if len(rs) == 0 {
		return nil
	}
	path, err := f.resultsPath(ref.Repo)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	lines := make([][]byte, 0, len(rs))
	for _, r := range rs {
		raw, err := json.Marshal(storedResult{Provider: ref.Provider, RunID: ref.ID, Attempt: ref.Attempt, JobID: jobID, Result: cleanResult(r, now)})
		if err != nil {
			return err
		}
		lines = append(lines, raw)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return appendRaw(path, lines)
}

func (f *fileStore) readResults(repo string, fn func(storedResult)) error {
	path, err := f.resultsPath(repo)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	seen := map[resultKey]bool{}
	return readLines(path, func(line []byte) {
		var s storedResult
		if json.Unmarshal(line, &s) != nil {
			return
		}
		k := resultKey{s.ref(repo), s.JobID, s.Result.Seq}
		if !seen[k] {
			seen[k] = true
			fn(s)
		}
	})
}

func (f *fileStore) RunTestResults(ctx context.Context, ref model.RunRef) (map[int64][]model.TestResult, error) {
	if err := validRef(ref); err != nil {
		return nil, err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return nil, err
	}
	out := map[int64][]model.TestResult{}
	err := f.readResults(ref.Repo, func(s storedResult) {
		if s.ref(ref.Repo) == ref {
			out[s.JobID] = append(out[s.JobID], s.Result)
		}
	})
	for _, list := range out {
		slices.SortFunc(list, func(a, b model.TestResult) int { return int(a.Seq - b.Seq) })
	}
	return out, err
}

func (f *fileStore) TestHistory(ctx context.Context, repo string, runs int) ([]model.TestHistoryRow, error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return nil, err
	}
	var rows []model.TestHistoryRow
	err := f.readResults(repo, func(s storedResult) {
		rows = append(rows, rowOf(s.ref(repo), s.JobID, s.Result))
	})
	return latestRuns(rows, runs), err
}

func (f *fileStore) RunNames(ctx context.Context, repo string, refs []model.RunRef) (map[model.RunRef]model.RunName, error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	idx, err := f.index(repo)
	if err != nil {
		return nil, err
	}
	out := map[model.RunRef]model.RunName{}
	for _, ref := range refs {
		if r, ok := idx.runs[ref]; ok && ref.Repo == repo {
			out[ref] = nameOf(r)
		}
	}
	return out, nil
}

func (f *fileStore) pruneTestResults(dir string, before time.Time) (int, error) {
	return filterLines(filepath.Join(dir, testResultsFile), func(line []byte) bool {
		var s storedResult
		return json.Unmarshal(line, &s) != nil || !s.Result.At.Before(before)
	})
}

func (p *postgres) PutTestResults(ctx context.Context, ref model.RunRef, jobID int64, rs []model.TestResult) error {
	if err := validResults(ref, jobID); err != nil {
		return err
	}
	tenant, err := tenantForRepo(ctx, ref.Repo)
	if err != nil || len(rs) == 0 {
		return err
	}
	now := time.Now().UTC()
	return p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		batch := &pgx.Batch{}
		for _, r := range rs {
			r = cleanResult(r, now)
			batch.Queue(`INSERT INTO test_results
				(tenant, provider, repo, run_id, attempt, job_id, seq, pkg, name, outcome, duration_ms, finished_at, output)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
				ON CONFLICT (provider, repo, run_id, attempt, job_id, seq) DO NOTHING`,
				tenant, ref.Provider, ref.Repo, ref.ID, ref.Attempt, jobID, r.Seq, r.Pkg, r.Name, r.Outcome,
				int32(math.Min(r.DurationS*1000, math.MaxInt32)), r.At, strings.Join(r.Output, "\n"))
		}
		br := tx.SendBatch(ctx, batch)
		defer br.Close()
		for range rs {
			if _, err := br.Exec(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (p *postgres) RunTestResults(ctx context.Context, ref model.RunRef) (map[int64][]model.TestResult, error) {
	if err := validRef(ref); err != nil {
		return nil, err
	}
	tenant, err := tenantForRepo(ctx, ref.Repo)
	if err != nil {
		return nil, err
	}
	out := map[int64][]model.TestResult{}
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT job_id, seq, pkg, name, outcome, duration_ms, finished_at, output FROM test_results
			WHERE provider = $1 AND repo = $2 AND run_id = $3 AND attempt = $4 ORDER BY job_id, seq LIMIT $5`,
			ref.Provider, ref.Repo, ref.ID, ref.Attempt, maxHistoryRows)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var job int64
			var ms int32
			var output string
			var r model.TestResult
			if err := rows.Scan(&job, &r.Seq, &r.Pkg, &r.Name, &r.Outcome, &ms, &r.At, &output); err != nil {
				return err
			}
			r.DurationS = float64(ms) / 1000
			if output != "" {
				r.Output = strings.Split(output, "\n")
			}
			out[job] = append(out[job], r)
		}
		return rows.Err()
	})
	return out, err
}

func (p *postgres) TestHistory(ctx context.Context, repo string, runs int) ([]model.TestHistoryRow, error) {
	tenant, err := tenantForRepo(ctx, repo)
	if err != nil {
		return nil, err
	}
	var out []model.TestHistoryRow
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `WITH recent AS (
				SELECT run_id, attempt FROM test_results WHERE repo = $1 GROUP BY run_id, attempt ORDER BY max(finished_at) DESC LIMIT $2)
			SELECT t.run_id, t.attempt, t.job_id, t.pkg, t.name, t.outcome, t.duration_ms, t.finished_at
			FROM test_results t JOIN recent r ON r.run_id = t.run_id AND r.attempt = t.attempt
			WHERE t.repo = $1 ORDER BY t.finished_at DESC LIMIT $3`, repo, runs, maxHistoryRows)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r model.TestHistoryRow
			var ms int32
			if err := rows.Scan(&r.RunID, &r.Attempt, &r.JobID, &r.Pkg, &r.Name, &r.Outcome, &ms, &r.At); err != nil {
				return err
			}
			r.DurationS = float64(ms) / 1000
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (p *postgres) RunNames(ctx context.Context, repo string, refs []model.RunRef) (map[model.RunRef]model.RunName, error) {
	tenant, err := tenantForRepo(ctx, repo)
	if err != nil {
		return nil, err
	}
	providers, ids, attempts := make([]string, len(refs)), make([]int64, len(refs)), make([]int32, len(refs))
	for i, ref := range refs {
		providers[i], ids[i], attempts[i] = ref.Provider, ref.ID, int32(ref.Attempt)
	}
	out := map[model.RunRef]model.RunName{}
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.provider, r.run_id, r.attempt, COALESCE((r.data->>'number')::integer, 0), r.workflow, r.branch, COALESCE(r.data->>'sha', '')
			FROM unnest($2::text[], $3::bigint[], $4::integer[]) AS wanted(provider, run_id, attempt)
			JOIN runs r ON r.provider = wanted.provider AND r.repo = $1 AND r.run_id = wanted.run_id AND r.attempt = wanted.attempt`,
			repo, providers, ids, attempts)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			ref := model.RunRef{Repo: repo}
			var name model.RunName
			if err := rows.Scan(&ref.Provider, &ref.ID, &ref.Attempt, &name.RunNumber, &name.Workflow, &name.Branch, &name.SHA); err != nil {
				return err
			}
			out[ref] = name
		}
		return rows.Err()
	})
	return out, err
}
