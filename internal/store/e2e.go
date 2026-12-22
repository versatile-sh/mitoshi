package store

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxE2ERuns     = 1000
	maxE2EFacts    = 200000
	maxE2ENames    = 8 << 20
	maxE2ERead     = 128 << 20
	stringHead     = 16
	maxMemoryE2E   = 200
	maxMemoryBytes = 64 << 20
)

var (
	_ model.E2EStore = (*memory)(nil)
	_ model.E2EStore = (*fileStore)(nil)
	_ model.E2EStore = (*postgres)(nil)
)

var (
	plainJSON  = jsonv2.JoinOptions(json.DefaultOptionsV1(), jsontext.EscapeForHTML(false), jsontext.EscapeForJS(false))
	streamJSON = jsonv2.JoinOptions(json.DefaultOptionsV1(), json.ReportErrorsWithLegacySemantics(false))
)

type e2eBlob struct {
	head, detail []byte
}

type e2eDetail struct {
	Record model.E2ERecord
	Locs   []model.E2EMediaLoc
}

func splitE2E(rec model.E2ERecord) (head model.E2ERecord, detail e2eDetail) {
	head, detail = rec, e2eDetail{Record: rec}
	head.Runs, detail.Record.Runs = nil, nil
	for _, r := range rec.Runs {
		head.Runs = append(head.Runs, model.E2ERunRecord{Run: r.Run})
		r.Run.Tests, r.Run.Specs, r.Run.FailureGroups = nil, nil, nil
		detail.Record.Runs = append(detail.Record.Runs, r)
	}
	rec.EachMedia(func(m *model.E2EMedia) { detail.Locs = append(detail.Locs, m.Loc) })
	return head, detail
}

func (d e2eDetail) record() (model.E2ERecord, error) {
	i := 0
	d.Record.EachMedia(func(m *model.E2EMedia) {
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

type skipped struct{}

func (*skipped) UnmarshalJSONFrom(d *jsontext.Decoder) error { return d.SkipValue() }

type e2eListed struct {
	model.E2ERun
	Specs         skipped `json:"specs"`
	Tests         skipped `json:"tests"`
	FailureGroups skipped `json:"failure_groups"`
}

func listedE2E(report []byte) (model.E2ERun, error) {
	var run e2eListed
	err := jsonv2.Unmarshal(report, &run, json.DefaultOptionsV1())
	return run.E2ERun, err
}

type e2eLocal interface {
	e2eHeads(repo string, visit func(model.E2ERecord) bool) error
	e2eBriefs(repo string, visit func(e2eBrief) (bool, error)) error
	e2eRead(ref model.RunRef, detail bool, out any) (bool, error)
}

func e2eToolsIn(rec model.E2ERecord, w model.E2EWindow) []model.E2ERunRecord {
	if !w.OfRun(rec.Summary(model.E2ERun{})) {
		return nil
	}
	if w.Framework+w.Project+w.Tag == "" {
		return rec.Runs
	}
	return slices.DeleteFunc(slices.Clone(rec.Runs), func(r model.E2ERunRecord) bool { return !w.OfTool(rec.Summary(r.Run)) })
}

func e2eLimit(w model.E2EWindow, most int) int {
	if w.Runs <= 0 || w.Runs > most {
		return most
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
	var rec model.E2ERecord
	ok, err := l.e2eRead(ref, false, &rec)
	if err != nil || !ok {
		return model.E2ERunReport{}, false, err
	}
	return rec.Report(), true, nil
}

func localE2EDetail(ctx context.Context, l e2eLocal, ref model.RunRef) (model.E2ERecord, bool, error) {
	if err := authorizeE2E(ctx, ref); err != nil {
		return model.E2ERecord{}, false, err
	}
	var d e2eDetail
	ok, err := l.e2eRead(ref, true, &d)
	if err != nil || !ok {
		return model.E2ERecord{}, false, err
	}
	rec, err := d.record()
	return rec, err == nil, err
}

func localE2ETest(ctx context.Context, l e2eLocal, ref model.RunRef, testID string) (model.E2ETestDetail, bool, error) {
	rec, ok, err := localE2EDetail(ctx, l, ref)
	if err != nil || !ok {
		return model.E2ETestDetail{}, false, err
	}
	d, found := rec.FindTest(testID)
	return d, found, nil
}

func localE2EAttempts(ctx context.Context, l e2eLocal, ref model.RunRef) ([]model.E2ETestDetail, error) {
	rec, _, err := localE2EDetail(ctx, l, ref)
	if err != nil {
		return nil, err
	}
	return rec.Details(), nil
}

func localE2EMedia(ctx context.Context, l e2eLocal, ref model.RunRef, mediaID string) (model.E2EMedia, bool, error) {
	rec, _, err := localE2EDetail(ctx, l, ref)
	m, found := rec.FindMedia(mediaID)
	return m, found, err
}

func localE2EFacts(ctx context.Context, l e2eLocal, repo string, w model.E2EWindow) ([]model.E2ETestFact, bool, error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return nil, false, err
	}
	wanted := map[string]bool{}
	for _, id := range w.Tests {
		wanted[id] = true
	}
	facts := e2eFacts{window: w}
	runs, tests, more := 0, 0, false
	err := l.e2eHeads(repo, func(rec model.E2ERecord) bool {
		if rec.Runs = e2eToolsIn(rec, w); len(rec.Runs) == 0 {
			return true
		}
		for _, r := range rec.Runs {
			tests += len(r.Run.Tests)
		}
		if runs++; runs > e2eLimit(w, maxE2ERuns) || (runs > 1 && tests > maxE2EFacts) || facts.full() {
			more = true
			return false
		}
		for _, r := range rec.Runs {
			for _, t := range r.Run.Tests {
				if len(wanted) == 0 || wanted[t.ID] {
					facts.add(rec, r.Run.Framework, t)
				}
			}
		}
		return true
	})
	return facts.list, more, err
}

type e2eFacts struct {
	list        []model.E2ETestFact
	tests       map[string]*model.E2ETestName
	names, read int
	window      model.E2EWindow
}

func (f *e2eFacts) add(rec model.E2ERecord, framework string, t model.E2ETest) {
	if !f.window.OfTest(t.Project, t.Tags) {
		return
	}
	keptFailure := false
	if !f.window.Whole {
		own, ran := t.Own()
		if !ran {
			return
		}
		keptFailure = t.Outcome == model.E2EFailed && own.Outcome != model.E2EFailed
		t.Outcome, t.DurationMS, t.Retries = own.Outcome, own.DurationMS, own.Retries
	}
	size := e2eNameSize(t.ID, t.Spec, t.Project, t.TitlePath)
	name := f.tests[t.ID]
	if name == nil {
		if f.tests == nil {
			f.tests = map[string]*model.E2ETestName{}
		}
		name = &model.E2ETestName{ID: t.ID, Spec: t.Spec, Project: t.Project, TitlePath: t.TitlePath, Tags: t.Tags}
		f.tests[t.ID] = name
		f.names += size + e2eNameSize("", "", "", t.Tags)
	}
	f.read += size
	f.list = append(f.list, model.E2ETestFact{Framework: framework, RefClass: rec.RefClass, Test: name, Result: rec.Result(t), KeptFailure: keptFailure})
}

func e2eNameSize(id, spec, project string, titles []string) int {
	size := len(id) + len(spec) + len(project)
	for _, title := range titles {
		size += stringHead + len(title)
	}
	return size
}

func (f *e2eFacts) full() bool { return f.names > maxE2ENames || f.read > maxE2ERead }

func compareE2ETests(a, b model.E2ETest) int {
	return cmp.Or(cmp.Compare(a.Spec, b.Spec), cmp.Compare(a.Project, b.Project), cmp.Compare(a.Line, b.Line), slices.Compare(a.TitlePath, b.TitlePath))
}

func (m *memory) PutE2E(ctx context.Context, rec model.E2ERecord) error {
	if err := authorizeE2E(ctx, rec.Ref); err != nil {
		return err
	}
	head, detail := splitE2E(rec)
	var stream bytes.Buffer
	if err := writeE2EHead(&stream, rec, head); err != nil {
		return err
	}
	b := e2eBlob{head: bytes.Clone(stream.Bytes())}
	var err error
	if b.detail, err = jsonv2.Marshal(detail, plainJSON); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.e2e == nil {
		m.e2e = map[model.RunRef]memE2E{}
	}
	m.e2e[rec.Ref] = memE2E{e2eBlob: b, at: rec.At}
	m.forgetOldE2E(rec.Ref)
	return nil
}

func (m *memory) forgetOldE2E(newest model.RunRef) {
	size := 0
	var refs []model.RunRef
	for ref, e := range m.e2e {
		size += len(e.head) + len(e.detail)
		if ref != newest {
			refs = append(refs, ref)
		}
	}
	slices.SortFunc(refs, func(a, b model.RunRef) int { return m.e2e[a].at.Compare(m.e2e[b].at) })
	for _, ref := range refs {
		if len(m.e2e) <= maxMemoryE2E && size <= maxMemoryBytes {
			return
		}
		size -= len(m.e2e[ref].head) + len(m.e2e[ref].detail)
		delete(m.e2e, ref)
	}
}

type memE2E struct {
	e2eBlob
	at time.Time
}

func (m *memory) e2eRead(ref model.RunRef, detail bool, out any) (bool, error) {
	m.mu.RLock()
	e, ok := m.e2e[ref]
	m.mu.RUnlock()
	if !ok {
		return false, nil
	}
	if detail {
		return true, json.Unmarshal(e.detail, out)
	}
	return true, readE2EHead(bytes.NewReader(e.head), out)
}

func (m *memory) e2eNewest(repo string) []memE2E {
	type stored struct {
		ref model.RunRef
		memE2E
	}
	var list []stored
	m.mu.RLock()
	for ref, e := range m.e2e {
		if strings.EqualFold(ref.Repo, repo) {
			list = append(list, stored{ref, e})
		}
	}
	m.mu.RUnlock()
	slices.SortFunc(list, func(a, b stored) int {
		return cmp.Or(b.at.Compare(a.at), cmp.Compare(b.ref.ID, a.ref.ID), cmp.Compare(b.ref.Attempt, a.ref.Attempt))
	})
	out := make([]memE2E, len(list))
	for i, e := range list {
		out[i] = e.memE2E
	}
	return out
}

func (m *memory) e2eHeads(repo string, visit func(model.E2ERecord) bool) error {
	for _, e := range m.e2eNewest(repo) {
		var rec model.E2ERecord
		if err := readE2EHead(bytes.NewReader(e.head), &rec); err != nil {
			return err
		}
		if !visit(rec) {
			break
		}
	}
	return nil
}

func (m *memory) e2eBriefs(repo string, visit func(e2eBrief) (bool, error)) error {
	for _, e := range m.e2eNewest(repo) {
		b, err := readE2EBrief(bytes.NewReader(e.head))
		if err != nil {
			return err
		}
		if next, err := visit(b); err != nil || !next {
			return err
		}
	}
	return nil
}

func (m *memory) PruneE2E(ctx context.Context, before time.Time) (int, error) {
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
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

func (m *memory) E2EFailures(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ERunFailures, bool, error) {
	return localE2EFailures(ctx, m, repo, w)
}

func (m *memory) E2EFacts(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ETestFact, bool, error) {
	return localE2EFacts(ctx, m, repo, w)
}
