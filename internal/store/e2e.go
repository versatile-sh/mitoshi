package store

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxE2ERuns   = 1000
	maxE2EFacts  = 200000
	maxMemoryE2E = 200
)

var (
	_ model.E2EStore = (*memory)(nil)
	_ model.E2EStore = (*fileStore)(nil)
	_ model.E2EStore = (*postgres)(nil)
)

// e2eBlob is one run attempt split in two: the head answers every list and ranking, the detail holds attempts, steps and media.
type e2eBlob struct {
	head, detail []byte
}

type e2eDetail struct {
	Record model.E2ERecord
	Locs   []model.E2EMediaLoc
}

func eachE2EMedia(rec *model.E2ERecord, visit func(*model.E2EMedia)) {
	for i := range rec.Runs {
		for j := range rec.Runs[i].Tests {
			for k := range rec.Runs[i].Tests[j].Attempts {
				media := rec.Runs[i].Tests[j].Attempts[k].Media
				for n := range media {
					visit(&media[n])
				}
			}
		}
		keys := make([]string, 0, len(rec.Runs[i].SpecMedia))
		for key := range rec.Runs[i].SpecMedia {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			for n := range rec.Runs[i].SpecMedia[key] {
				visit(&rec.Runs[i].SpecMedia[key][n])
			}
		}
	}
}

func encodeE2E(rec model.E2ERecord) (e2eBlob, error) {
	head, detail := rec, e2eDetail{Record: rec}
	head.Runs, detail.Record.Runs = nil, nil
	for _, r := range rec.Runs {
		head.Runs = append(head.Runs, model.E2ERunRecord{Run: r.Run})
		r.Run.Tests, r.Run.Specs, r.Run.FailureGroups = nil, nil, nil
		detail.Record.Runs = append(detail.Record.Runs, r)
	}
	eachE2EMedia(&rec, func(m *model.E2EMedia) { detail.Locs = append(detail.Locs, m.Loc) })
	var out e2eBlob
	var err error
	if out.head, err = json.Marshal(head); err != nil {
		return e2eBlob{}, err
	}
	out.detail, err = json.Marshal(detail)
	return out, err
}

func decodeE2EDetail(raw []byte) (model.E2ERecord, error) {
	var d e2eDetail
	if err := json.Unmarshal(raw, &d); err != nil {
		return model.E2ERecord{}, err
	}
	i := 0
	eachE2EMedia(&d.Record, func(m *model.E2EMedia) {
		if i < len(d.Locs) {
			m.Loc = d.Locs[i]
		}
		i++
	})
	if i != len(d.Locs) {
		return model.E2ERecord{}, errors.New("store: end-to-end media do not match their locations")
	}
	return d.Record, nil
}

// e2eLocal is what the memory and the file store supply; every query is answered on top of it. heads visits newest first until visit returns false.
type e2eLocal interface {
	e2eHeads(repo string, visit func(model.E2ERecord) bool) error
	e2eBlob(ref model.RunRef) (e2eBlob, bool, error)
}

func inE2EWindow(rec model.E2ERecord, w model.E2EWindow) bool {
	return (w.Since.IsZero() || !rec.At.Before(w.Since)) && (w.Until.IsZero() || rec.At.Before(w.Until)) &&
		(w.Workflow == "" || strings.EqualFold(w.Workflow, rec.Workflow)) && (w.RefClass == "" || w.RefClass == rec.RefClass) &&
		(w.SHA == "" || w.SHA == rec.SHA)
}

func e2eLimit(w model.E2EWindow) int {
	if w.Runs <= 0 || w.Runs > maxE2ERuns {
		return maxE2ERuns
	}
	return w.Runs
}

func authorizeE2E(ctx context.Context, ref model.RunRef) error {
	if err := validRef(ref); err != nil {
		return err
	}
	_, err := tenantForRepo(ctx, ref.Repo)
	return err
}

func localE2ERun(ctx context.Context, l e2eLocal, ref model.RunRef) (model.E2ERunReport, bool, error) {
	if err := authorizeE2E(ctx, ref); err != nil {
		return model.E2ERunReport{}, false, err
	}
	b, ok, err := l.e2eBlob(ref)
	if err != nil || !ok {
		return model.E2ERunReport{}, false, err
	}
	var rec model.E2ERecord
	if err := json.Unmarshal(b.head, &rec); err != nil {
		return model.E2ERunReport{}, false, err
	}
	return rec.Report(), true, nil
}

func localE2EDetail(ctx context.Context, l e2eLocal, ref model.RunRef) (model.E2ERecord, bool, error) {
	if err := authorizeE2E(ctx, ref); err != nil {
		return model.E2ERecord{}, false, err
	}
	b, ok, err := l.e2eBlob(ref)
	if err != nil || !ok {
		return model.E2ERecord{}, false, err
	}
	rec, err := decodeE2EDetail(b.detail)
	return rec, err == nil, err
}

func localE2ETest(ctx context.Context, l e2eLocal, ref model.RunRef, testID string) (model.E2ETestDetail, bool, error) {
	rec, ok, err := localE2EDetail(ctx, l, ref)
	if err != nil || !ok {
		return model.E2ETestDetail{}, false, err
	}
	for _, r := range rec.Runs {
		for _, t := range r.Tests {
			if t.Test.ID == testID {
				return r.Detail(t), true, nil
			}
		}
	}
	return model.E2ETestDetail{}, false, nil
}

func localE2EAttempts(ctx context.Context, l e2eLocal, ref model.RunRef) ([]model.E2ETestDetail, error) {
	rec, _, err := localE2EDetail(ctx, l, ref)
	if err != nil {
		return nil, err
	}
	var out []model.E2ETestDetail
	for _, r := range rec.Runs {
		for _, t := range r.Tests {
			out = append(out, r.Detail(t))
		}
	}
	return out, nil
}

func localE2EMedia(ctx context.Context, l e2eLocal, ref model.RunRef, mediaID string) (model.E2EMedia, bool, error) {
	rec, _, err := localE2EDetail(ctx, l, ref)
	var out model.E2EMedia
	found := false
	eachE2EMedia(&rec, func(m *model.E2EMedia) {
		if m.ID == mediaID && !found {
			out, found = *m, true
		}
	})
	return out, found, err
}

func localE2ERuns(ctx context.Context, l e2eLocal, repo string, w model.E2EWindow) ([]model.E2ERunSummary, bool, error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return nil, false, err
	}
	var out []model.E2ERunSummary
	runs, more := 0, false
	err := l.e2eHeads(repo, func(rec model.E2ERecord) bool {
		if !inE2EWindow(rec, w) {
			return true
		}
		if runs++; runs > e2eLimit(w) {
			more = true
			return false
		}
		for _, r := range rec.Runs {
			out = append(out, rec.Summary(r.Run))
		}
		return true
	})
	return out, more, err
}

func localE2EFacts(ctx context.Context, l e2eLocal, repo string, w model.E2EWindow) ([]model.E2ETestFact, bool, error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return nil, false, err
	}
	var out []model.E2ETestFact
	runs, tests, more := 0, 0, false
	err := l.e2eHeads(repo, func(rec model.E2ERecord) bool {
		if !inE2EWindow(rec, w) {
			return true
		}
		for _, r := range rec.Runs {
			tests += len(r.Run.Tests)
		}
		if runs++; runs > e2eLimit(w) || (runs > 1 && tests > maxE2EFacts) {
			more = true
			return false
		}
		for _, r := range rec.Runs {
			for _, t := range r.Run.Tests {
				if len(w.Tests) == 0 || slices.Contains(w.Tests, t.ID) {
					out = append(out, model.E2ETestFact{Framework: r.Run.Framework, RefClass: rec.RefClass, Test: t, Result: rec.Result(t)})
				}
			}
		}
		return true
	})
	return out, more, err
}

func compareE2ETests(a, b model.E2ETest) int {
	return cmp.Or(cmp.Compare(a.Spec, b.Spec), cmp.Compare(a.Project, b.Project), cmp.Compare(a.Line, b.Line), slices.Compare(a.TitlePath, b.TitlePath))
}

func newestFirst(a, b model.E2ERecord) int {
	return cmp.Or(b.At.Compare(a.At), cmp.Compare(b.Ref.ID, a.Ref.ID), cmp.Compare(b.Ref.Attempt, a.Ref.Attempt))
}

func (m *memory) PutE2E(ctx context.Context, rec model.E2ERecord) error {
	if err := authorizeE2E(ctx, rec.Ref); err != nil {
		return err
	}
	b, err := encodeE2E(rec)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.e2e == nil {
		m.e2e = map[model.RunRef]memE2E{}
	}
	m.e2e[rec.Ref] = memE2E{e2eBlob: b, at: rec.At}
	if len(m.e2e) > maxMemoryE2E {
		var oldest model.RunRef
		var at time.Time
		for ref, e := range m.e2e {
			if at.IsZero() || e.at.Before(at) {
				oldest, at = ref, e.at
			}
		}
		delete(m.e2e, oldest)
	}
	return nil
}

type memE2E struct {
	e2eBlob
	at time.Time
}

func (m *memory) e2eBlob(ref model.RunRef) (e2eBlob, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	e, ok := m.e2e[ref]
	return e.e2eBlob, ok, nil
}

func (m *memory) e2eHeads(repo string, visit func(model.E2ERecord) bool) error {
	m.mu.RLock()
	var raws [][]byte
	for ref, e := range m.e2e {
		if strings.EqualFold(ref.Repo, repo) {
			raws = append(raws, e.head)
		}
	}
	m.mu.RUnlock()
	list := make([]model.E2ERecord, len(raws))
	for i, raw := range raws {
		if err := json.Unmarshal(raw, &list[i]); err != nil {
			return err
		}
	}
	slices.SortFunc(list, newestFirst)
	for _, rec := range list {
		if !visit(rec) {
			break
		}
	}
	return nil
}

func (m *memory) PruneE2E(_ context.Context, before time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for ref, e := range m.e2e {
		if e.at.Before(before) {
			delete(m.e2e, ref)
			n++
		}
	}
	return n, nil
}

func (m *memory) E2ERun(ctx context.Context, ref model.RunRef) (model.E2ERunReport, bool, error) {
	return localE2ERun(ctx, m, ref)
}

func (m *memory) E2ETest(ctx context.Context, ref model.RunRef, testID string) (model.E2ETestDetail, bool, error) {
	return localE2ETest(ctx, m, ref, testID)
}

func (m *memory) E2EAttempts(ctx context.Context, ref model.RunRef) ([]model.E2ETestDetail, error) {
	return localE2EAttempts(ctx, m, ref)
}

func (m *memory) E2EMedia(ctx context.Context, ref model.RunRef, mediaID string) (model.E2EMedia, bool, error) {
	return localE2EMedia(ctx, m, ref, mediaID)
}

func (m *memory) E2ERuns(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ERunSummary, bool, error) {
	return localE2ERuns(ctx, m, repo, w)
}

func (m *memory) E2EFacts(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ETestFact, bool, error) {
	return localE2EFacts(ctx, m, repo, w)
}
