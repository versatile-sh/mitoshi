package store

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	e2eDir  = "e2e"
	e2eHead = ".head.json"
	e2eRest = ".detail.json"
)

func (f *fileStore) e2ePath(ref model.RunRef, suffix string) (string, error) {
	d, err := f.repoDir(ref.Repo)
	if err != nil {
		return "", err
	}
	if !validName(ref.Provider) {
		return "", ErrInvalidRef
	}
	return f.contained(filepath.Join(d, e2eDir, fmt.Sprintf("%s-%d-%d%s", ref.Provider, ref.ID, ref.Attempt, suffix)))
}

func (f *fileStore) PutE2E(ctx context.Context, rec model.E2ERecord) error {
	if err := authorizeE2E(ctx, rec.Ref); err != nil {
		return err
	}
	b, err := encodeE2E(rec)
	if err != nil {
		return err
	}
	head, err := f.e2ePath(rec.Ref, e2eHead)
	if err != nil {
		return err
	}
	detail, err := f.e2ePath(rec.Ref, e2eRest)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(head), dirMode); err != nil {
		return err
	}
	if err := writeAtomic(detail, [][]byte{b.detail}); err != nil {
		return err
	}
	return writeAtomic(head, [][]byte{b.brief, b.head})
}

func (f *fileStore) e2eBlob(ref model.RunRef) (e2eBlob, bool, error) {
	head, err := f.e2ePath(ref, e2eHead)
	if err != nil {
		return e2eBlob{}, false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var b e2eBlob
	if b.head, err = os.ReadFile(head); errors.Is(err, os.ErrNotExist) {
		return e2eBlob{}, false, nil
	}
	b.head = headOf(b.head)
	if err == nil {
		b.detail, err = os.ReadFile(strings.TrimSuffix(head, e2eHead) + e2eRest)
	}
	return b, err == nil, err
}

type e2eFile struct {
	path        string
	id, attempt int64
}

func e2eFiles(dir string) ([]e2eFile, error) {
	entries, err := os.ReadDir(filepath.Join(dir, e2eDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []e2eFile
	for _, e := range entries {
		stem, ok := strings.CutSuffix(e.Name(), e2eHead)
		if !ok || e.IsDir() {
			continue
		}
		parts := strings.Split(stem, "-")
		if len(parts) < 3 {
			continue
		}
		file := e2eFile{path: filepath.Join(dir, e2eDir, e.Name())}
		if _, err := fmt.Sscan(parts[len(parts)-2], &file.id); err != nil {
			continue
		}
		if _, err := fmt.Sscan(parts[len(parts)-1], &file.attempt); err != nil {
			continue
		}
		out = append(out, file)
	}
	slices.SortFunc(out, func(a, b e2eFile) int { return cmp.Or(cmp.Compare(b.id, a.id), cmp.Compare(b.attempt, a.attempt)) })
	return out, nil
}

func (f *fileStore) e2eHeads(repo string, visit func(model.E2ERecord) bool) error {
	dir, err := f.repoDir(repo)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	files, err := e2eFiles(dir)
	if err != nil {
		return err
	}
	for _, file := range files {
		raw, err := os.ReadFile(file.path)
		if err != nil {
			return err
		}
		var rec model.E2ERecord
		if json.Unmarshal(headOf(raw), &rec) == nil && !visit(rec) {
			break
		}
	}
	return nil
}

func (f *fileStore) PruneE2E(_ context.Context, before time.Time) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	buf := bufio.NewReaderSize(nil, briefBuffer)
	err := f.eachRepo(func(_, dir string) error {
		files, err := e2eFiles(dir)
		if err != nil {
			return err
		}
		for _, file := range files {
			b, err := readBrief(file.path, buf)
			if err != nil && !errors.Is(err, errE2EDamaged) {
				return err
			}
			if err == nil && !b.At.Before(before) {
				continue
			}
			if err := os.Remove(strings.TrimSuffix(file.path, e2eHead) + e2eRest); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if err := os.Remove(file.path); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

func (f *fileStore) E2ERun(ctx context.Context, ref model.RunRef) (model.E2ERunReport, bool, error) {
	return localE2ERun(ctx, f, ref)
}

func (f *fileStore) E2ETest(ctx context.Context, ref model.RunRef, testID string) (model.E2ETestDetail, bool, error) {
	return localE2ETest(ctx, f, ref, testID)
}

func (f *fileStore) E2EAttempts(ctx context.Context, ref model.RunRef) ([]model.E2ETestDetail, error) {
	return localE2EAttempts(ctx, f, ref)
}

func (f *fileStore) E2EMedia(ctx context.Context, ref model.RunRef, mediaID string) (model.E2EMedia, bool, error) {
	return localE2EMedia(ctx, f, ref, mediaID)
}

func (f *fileStore) E2ERuns(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ERunSummary, bool, error) {
	return summariesOf(localE2EBriefs(ctx, f, repo, w, false))
}

func (f *fileStore) E2EFacts(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ETestFact, bool, error) {
	return localE2EFacts(ctx, f, repo, w)
}
