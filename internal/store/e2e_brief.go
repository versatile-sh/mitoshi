package store

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	briefVersion = 1
	maxE2EBriefs = 5000
	briefBuffer  = 16 << 10
)

var errE2EDamaged = errors.New("store: end-to-end results are damaged")

type e2eBrief struct {
	Version int                    `json:"v"`
	At      time.Time              `json:"at"`
	Runs    []model.E2ERunFailures `json:"runs"`
}

func briefOf(rec model.E2ERecord, runs ...model.E2ERunRecord) e2eBrief {
	b := e2eBrief{Version: briefVersion, At: rec.At, Runs: []model.E2ERunFailures{}}
	for _, r := range runs {
		b.Runs = append(b.Runs, model.E2ERunFailures{Run: rec.Summary(r.Run), Groups: r.Run.FailureGroups})
	}
	return b
}

func decodeBrief(raw []byte) (e2eBrief, bool) {
	var b e2eBrief
	err := json.Unmarshal(raw, &b)
	return b, err == nil && b.Version == briefVersion
}

func briefLimit(w model.E2EWindow) int {
	if w.Runs <= 0 || w.Runs > maxE2EBriefs {
		return maxE2EBriefs
	}
	return w.Runs
}

type briefReader struct {
	limit, runs, tests int
	groups, more       bool
	out                []model.E2ERunFailures
}

func (r *briefReader) add(b e2eBrief) bool {
	for _, run := range b.Runs {
		for _, g := range run.Groups {
			r.tests += len(g.Tests)
		}
	}
	if r.runs++; r.runs > r.limit || (r.groups && r.runs > 1 && r.tests > maxE2EFacts) {
		r.more = true
		return false
	}
	for _, run := range b.Runs {
		if !r.groups {
			run.Groups = nil
		}
		r.out = append(r.out, run)
	}
	return true
}

func summariesOf(list []model.E2ERunFailures, more bool, err error) ([]model.E2ERunSummary, bool, error) {
	var out []model.E2ERunSummary
	for _, r := range list {
		out = append(out, r.Run)
	}
	return out, more, err
}

func localE2EBriefs(ctx context.Context, l e2eLocal, repo string, w model.E2EWindow, groups bool) ([]model.E2ERunFailures, bool, error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return nil, false, err
	}
	r := briefReader{limit: briefLimit(w), groups: groups}
	err := l.e2eBriefs(repo, func(b e2eBrief) bool {
		if len(b.Runs) == 0 {
			return true
		}
		s := b.Runs[0].Run
		if !inE2EWindow(model.E2ERecord{At: b.At, Workflow: s.Workflow, RefClass: s.RefClass, SHA: s.SHA}, w) {
			return true
		}
		return r.add(b)
	})
	return r.out, r.more, err
}

func (m *memory) e2eBriefs(repo string, visit func(e2eBrief) bool) error {
	raws := m.e2eOf(repo, func(b e2eBlob) []byte { return b.brief })
	list := make([]e2eBrief, 0, len(raws))
	for _, raw := range raws {
		if b, ok := decodeBrief(raw); ok && len(b.Runs) > 0 {
			list = append(list, b)
		}
	}
	slices.SortFunc(list, func(a, b e2eBrief) int {
		return cmp.Or(b.At.Compare(a.At), cmp.Compare(b.Runs[0].Run.RunID, a.Runs[0].Run.RunID), cmp.Compare(b.Runs[0].Run.RunAttempt, a.Runs[0].Run.RunAttempt))
	})
	for _, b := range list {
		if !visit(b) {
			break
		}
	}
	return nil
}

func (m *memory) E2EFailures(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ERunFailures, bool, error) {
	return localE2EBriefs(ctx, m, repo, w, true)
}

func headOf(raw []byte) []byte {
	if _, rest, _ := bytes.Cut(raw, []byte("\n")); len(rest) > 0 {
		return rest
	}
	return raw
}

func readBrief(path string, buf *bufio.Reader) (e2eBrief, error) {
	file, err := os.Open(path)
	if err != nil {
		return e2eBrief{}, err
	}
	defer func() { _ = file.Close() }()
	buf.Reset(file)
	line, err := buf.ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return e2eBrief{}, err
	}
	if b, ok := decodeBrief(line); ok {
		return b, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return e2eBrief{}, err
	}
	var rec model.E2ERecord
	if json.Unmarshal(headOf(raw), &rec) != nil {
		return e2eBrief{}, errE2EDamaged
	}
	return briefOf(rec, rec.Runs...), nil
}

func (f *fileStore) e2eBriefs(repo string, visit func(e2eBrief) bool) error {
	dir, err := f.repoDir(repo)
	if err != nil {
		return err
	}
	f.mu.Lock()
	files, err := e2eFiles(dir)
	f.mu.Unlock()
	if err != nil {
		return err
	}
	buf := bufio.NewReaderSize(nil, briefBuffer)
	for _, file := range files {
		b, err := readBrief(file.path, buf)
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, errE2EDamaged) {
			continue
		}
		if err != nil {
			return err
		}
		if !visit(b) {
			break
		}
	}
	return nil
}

func (f *fileStore) E2EFailures(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ERunFailures, bool, error) {
	return localE2EBriefs(ctx, f, repo, w, true)
}
