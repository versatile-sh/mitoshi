package store

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxUIReport   = 8 << 20
	maxUIRead     = 128 << 20
	maxUIRuns     = 1000
	maxMemoryUI   = 200
	uiMemoryBytes = 32 << 20
	uiDir         = "interface"
	uiHead        = ".summary.json"
	uiRest        = ".report.json.gz"
)

var (
	_ model.UIStore = (*memory)(nil)
	_ model.UIStore = (*fileStore)(nil)
	_ model.UIStore = (*postgres)(nil)

	errUITooLarge = errors.New("store: a report about the interface is too large to keep")
)

type uiBlob struct {
	at              time.Time
	summary, report []byte
}

func packUI(ctx context.Context, rec model.UIRecord) (uiBlob, error) {
	if err := authorizeE2E(ctx, rec.Ref); err != nil {
		return uiBlob{}, err
	}
	b := uiBlob{at: rec.Summary.At}
	var err error
	if b.summary, err = jsonv2.Marshal(rec.Summary, plainJSON); err != nil {
		return uiBlob{}, err
	}
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	if err := errors.Join(jsonv2.MarshalWrite(zw, rec.Report, plainJSON), zw.Close()); err != nil {
		return uiBlob{}, err
	}
	if b.report = out.Bytes(); len(b.report) > maxUIReport {
		return uiBlob{}, errUITooLarge
	}
	return b, nil
}

func unpackUI(r io.Reader) (model.UIReport, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return model.UIReport{}, err
	}
	var out model.UIReport
	err = jsonv2.UnmarshalRead(io.LimitReader(zr, maxUIRead), &out, plainJSON)
	return out, err
}

func readUISummary(raw []byte) (out model.UIRunSummary, err error) {
	return out, jsonv2.Unmarshal(raw, &out, plainJSON)
}

func inUIWindow(s model.UIRunSummary, w model.E2EWindow) bool {
	return (w.Since.IsZero() || !s.At.Before(w.Since)) && (w.Until.IsZero() || s.At.Before(w.Until)) &&
		(w.Workflow == "" || strings.EqualFold(w.Workflow, s.Workflow)) && (w.RefClass == "" || w.RefClass == s.RefClass) &&
		(w.Branch == "" || w.Branch == s.Branch) && (w.SHA == "" || w.SHA == s.SHA)
}

func newestUI(list []model.UIRunSummary, w model.E2EWindow) ([]model.UIRunSummary, bool) {
	slices.SortFunc(list, func(a, b model.UIRunSummary) int {
		return cmp.Or(b.At.Compare(a.At), cmp.Compare(b.RunID, a.RunID), cmp.Compare(b.RunAttempt, a.RunAttempt))
	})
	n := min(len(list), e2eLimit(w, maxUIRuns))
	return list[:n], n < len(list)
}

func (m *memory) PutUI(ctx context.Context, rec model.UIRecord) error {
	b, err := packUI(ctx, rec)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ui == nil {
		m.ui = map[model.RunRef]uiBlob{}
	}
	m.ui[rec.Ref] = b
	size := 0
	var refs []model.RunRef
	for ref, old := range m.ui {
		size += len(old.summary) + len(old.report)
		if ref != rec.Ref {
			refs = append(refs, ref)
		}
	}
	slices.SortFunc(refs, func(a, b model.RunRef) int { return m.ui[a].at.Compare(m.ui[b].at) })
	for _, ref := range refs {
		if len(m.ui) <= maxMemoryUI && size <= uiMemoryBytes {
			break
		}
		size -= len(m.ui[ref].summary) + len(m.ui[ref].report)
		delete(m.ui, ref)
	}
	return nil
}

func (m *memory) UIRun(ctx context.Context, ref model.RunRef) (model.UIReport, bool, error) {
	if err := authorizeE2E(ctx, ref); err != nil {
		return model.UIReport{}, false, err
	}
	m.mu.RLock()
	b, ok := m.ui[ref]
	m.mu.RUnlock()
	if !ok {
		return model.UIReport{}, false, nil
	}
	out, err := unpackUI(bytes.NewReader(b.report))
	return out, err == nil, err
}

func (m *memory) UIRuns(ctx context.Context, repo string, w model.E2EWindow) ([]model.UIRunSummary, bool, error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return nil, false, err
	}
	var found [][]byte
	m.mu.RLock()
	for ref, b := range m.ui {
		if strings.EqualFold(ref.Repo, repo) {
			found = append(found, b.summary)
		}
	}
	m.mu.RUnlock()
	list := []model.UIRunSummary{}
	for _, raw := range found {
		s, err := readUISummary(raw)
		if err != nil {
			return nil, false, err
		}
		if inUIWindow(s, w) {
			list = append(list, s)
		}
	}
	list, more := newestUI(list, w)
	return list, more, nil
}

func (m *memory) PruneUI(ctx context.Context, before time.Time) (int, error) {
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for ref, b := range m.ui {
		if b.at.Before(before) {
			delete(m.ui, ref)
			n++
		}
	}
	return n, nil
}

func (f *fileStore) uiPath(ref model.RunRef) (string, error) {
	d, err := f.repoDir(ref.Repo)
	if err != nil {
		return "", err
	}
	if !validName(ref.Provider) {
		return "", ErrInvalidRef
	}
	return f.contained(filepath.Join(d, uiDir, fmt.Sprintf("%s-%d-%d", ref.Provider, ref.ID, ref.Attempt)))
}

func (f *fileStore) PutUI(ctx context.Context, rec model.UIRecord) error {
	b, err := packUI(ctx, rec)
	if err != nil {
		return err
	}
	path, err := f.uiPath(rec.Ref)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}
	put := func(suffix string, raw []byte) error {
		return replaceFile(path+suffix, func(w io.Writer) error { _, err := w.Write(raw); return err })
	}
	if err := put(uiRest, b.report); err != nil {
		return err
	}
	return put(uiHead, b.summary)
}

func (f *fileStore) UIRun(ctx context.Context, ref model.RunRef) (model.UIReport, bool, error) {
	if err := authorizeE2E(ctx, ref); err != nil {
		return model.UIReport{}, false, err
	}
	path, err := f.uiPath(ref)
	if err != nil {
		return model.UIReport{}, false, err
	}
	file, err := os.Open(filepath.Clean(path + uiRest))
	if errors.Is(err, os.ErrNotExist) {
		return model.UIReport{}, false, nil
	}
	if err != nil {
		return model.UIReport{}, false, err
	}
	defer func() { _ = file.Close() }()
	out, err := unpackUI(file)
	return out, err == nil, err
}

func (f *fileStore) eachUI(dir string, visit func(stem string, s model.UIRunSummary, err error) error) error {
	entries, err := os.ReadDir(filepath.Join(dir, uiDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		stem, ok := strings.CutSuffix(e.Name(), uiHead)
		if !ok || e.IsDir() {
			continue
		}
		stem = filepath.Join(dir, uiDir, stem)
		raw, err := os.ReadFile(filepath.Clean(stem + uiHead))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		s, err := readUISummary(raw)
		if err := visit(stem, s, err); err != nil {
			return err
		}
	}
	return nil
}

func (f *fileStore) UIRuns(ctx context.Context, repo string, w model.E2EWindow) ([]model.UIRunSummary, bool, error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return nil, false, err
	}
	dir, err := f.repoDir(repo)
	if err != nil {
		return nil, false, err
	}
	list := []model.UIRunSummary{}
	err = f.eachUI(dir, func(_ string, s model.UIRunSummary, err error) error {
		if err == nil && inUIWindow(s, w) {
			list = append(list, s)
		}
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	list, more := newestUI(list, w)
	return list, more, nil
}

func (f *fileStore) PruneUI(ctx context.Context, before time.Time) (int, error) {
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	err := f.eachRepo(func(_, dir string) error {
		return f.eachUI(dir, func(stem string, s model.UIRunSummary, err error) error {
			if err == nil && !s.At.Before(before) {
				return nil
			}
			if err := os.Remove(stem + uiRest); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if err := os.Remove(stem + uiHead); err != nil {
				return err
			}
			n++
			return nil
		})
	})
	return n, err
}

func (p *postgres) PutUI(ctx context.Context, rec model.UIRecord) error {
	b, err := packUI(ctx, rec)
	if err != nil {
		return err
	}
	tenant, err := tenantForRepo(ctx, rec.Ref.Repo)
	if err != nil {
		return err
	}
	ref, s := rec.Ref, rec.Summary
	return p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO interface_runs (tenant, provider, repo, run_id, attempt, at, workflow, branch, sha, ref_class, summary, report)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			ON CONFLICT (provider, repo, run_id, attempt) DO UPDATE SET at = excluded.at, workflow = excluded.workflow, branch = excluded.branch,
				sha = excluded.sha, ref_class = excluded.ref_class, summary = excluded.summary, report = excluded.report`,
			tenant, ref.Provider, ref.Repo, ref.ID, ref.Attempt, s.At, s.Workflow, s.Branch, s.SHA, s.RefClass, b.summary, b.report)
		return err
	})
}

func (p *postgres) UIRun(ctx context.Context, ref model.RunRef) (model.UIReport, bool, error) {
	if err := validRef(ref); err != nil {
		return model.UIReport{}, false, err
	}
	tenant, err := tenantForRepo(ctx, ref.Repo)
	if err != nil {
		return model.UIReport{}, false, err
	}
	var raw []byte
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT report FROM interface_runs"+e2eRunWhere, ref.Provider, ref.Repo, ref.ID, ref.Attempt).Scan(&raw)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.UIReport{}, false, nil
	}
	if err != nil {
		return model.UIReport{}, false, err
	}
	out, err := unpackUI(bytes.NewReader(raw))
	return out, err == nil, err
}

const uiWindowWhere = ` WHERE lower(repo) = lower($1) AND ($2::timestamptz IS NULL OR at >= $2) AND ($3::timestamptz IS NULL OR at < $3)
	AND ($4 = '' OR lower(workflow) = lower($4)) AND ($5 = '' OR ref_class = $5) AND ($6 = '' OR sha = $6)
	AND ($7 = '' OR branch = $7)`

func uiWindowArgs(repo string, w model.E2EWindow) []any {
	at := func(t time.Time) any {
		if t.IsZero() {
			return nil
		}
		return t
	}
	return []any{repo, at(w.Since), at(w.Until), w.Workflow, w.RefClass, w.SHA, w.Branch}
}

func (p *postgres) UIRuns(ctx context.Context, repo string, w model.E2EWindow) ([]model.UIRunSummary, bool, error) {
	tenant, err := tenantForRepo(ctx, repo)
	if err != nil {
		return nil, false, err
	}
	limit := e2eLimit(w, maxUIRuns)
	list := []model.UIRunSummary{}
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT summary FROM interface_runs"+uiWindowWhere+" ORDER BY at DESC, run_id DESC, attempt DESC LIMIT $8",
			append(uiWindowArgs(repo, w), limit+1)...)
		if err != nil {
			return err
		}
		var raw []byte
		_, err = pgx.ForEachRow(rows, []any{&raw}, func() error {
			s, err := readUISummary(raw)
			list = append(list, s)
			return err
		})
		return err
	})
	if err != nil {
		return nil, false, err
	}
	n := min(len(list), limit)
	return list[:n], n < len(list), nil
}

func (p *postgres) PruneUI(ctx context.Context, before time.Time) (int, error) {
	n := 0
	err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM interface_runs WHERE at < $1", before)
		n = int(tag.RowsAffected())
		return err
	})
	return n, err
}
