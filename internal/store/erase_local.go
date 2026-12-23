package store

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	_ Eraser            = (*memory)(nil)
	_ Eraser            = (*fileStore)(nil)
	_ PreferencesEraser = (*memory)(nil)
	_ PreferencesEraser = (*fileStore)(nil)
)

func (m *memory) eraseRefs(match func(model.RunRef) bool, dry bool) ErasureReport {
	var rep ErasureReport
	m.mu.Lock()
	defer m.mu.Unlock()
	for ref := range m.runs {
		if !match(ref) {
			continue
		}
		rep.add("runs", 1)
		rep.add("samples", len(m.samples[ref]))
		rep.add("analyses", len(m.analyses[ref]))
		if !dry {
			delete(m.runs, ref)
			delete(m.samples, ref)
			delete(m.analyses, ref)
		}
	}
	for k := range m.logs {
		if match(k.ref) {
			rep.add("job_logs", 1)
			if !dry {
				delete(m.logs, k)
			}
		}
	}
	for k := range m.results {
		if match(k.ref) {
			rep.add("test_results", 1)
			if !dry {
				delete(m.results, k)
			}
		}
	}
	for ref := range m.e2e {
		if match(ref) {
			rep.add("e2e_runs", 1)
			if !dry {
				delete(m.e2e, ref)
			}
		}
	}
	for ref := range m.ui {
		if match(ref) {
			rep.add("interface_runs", 1)
			if !dry {
				delete(m.ui, ref)
			}
		}
	}
	return rep
}

func (m *memory) EraseRepo(ctx context.Context, repo string, dry bool) (ErasureReport, error) {
	if err := requireMaintenance(ctx); err != nil {
		return ErasureReport{}, err
	}
	owner, name, err := splitRepo(repo)
	if err != nil {
		return ErasureReport{}, err
	}
	same := func(r string) bool {
		o, n, err := splitRepo(r)
		return err == nil && o == owner && strings.EqualFold(n, name)
	}
	rep := m.eraseRefs(func(ref model.RunRef) bool { return same(ref.Repo) }, dry)
	m.mu.Lock()
	defer m.mu.Unlock()
	of := keptOf{owner, strings.ToLower(name)}
	key := of.String()
	rep.add(cacheEntries, m.eraseKeptLocked(of, dry))
	rep.add("test_quarantine", len(m.quarantine[key]))
	if !dry {
		delete(m.quarantine, key)
	}
	left, n := m.follows.without(func(f model.Follow) bool { return same(f.Repo) })
	if rep.add("run_follows", n); !dry {
		m.follows = left
	}
	return rep, nil
}

func (m *memory) EraseTenant(ctx context.Context, tenant string, dry bool) (ErasureReport, error) {
	if err := requireMaintenance(ctx); err != nil {
		return ErasureReport{}, err
	}
	tenant = strings.ToLower(tenant)
	if !validName(tenant) || tenant == systemTenant {
		return ErasureReport{}, ErrInvalidRef
	}
	owns := func(r string) bool { o, _, err := splitRepo(r); return err == nil && o == tenant }
	rep := m.eraseRefs(func(ref model.RunRef) bool { return owns(ref.Repo) }, dry)
	m.mu.Lock()
	defer m.mu.Unlock()
	rep.add(cacheEntries, m.eraseKeptLocked(keptOf{owner: tenant}, dry))
	for key, es := range m.quarantine {
		if owns(key) {
			rep.add("test_quarantine", len(es))
			if !dry {
				delete(m.quarantine, key)
			}
		}
	}
	left, n := m.follows.without(func(f model.Follow) bool { return owns(f.Repo) })
	if rep.add("run_follows", n); !dry {
		m.follows = left
	}
	return rep, nil
}

func (m *memory) ErasePreferences(_ context.Context, user string) (bool, error) {
	key, err := UserKey(user)
	if err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.prefs[key]
	delete(m.prefs, key)
	return ok, nil
}

func (f *fileStore) eraseDir(dir string, table string, dry bool) (ErasureReport, error) {
	var rep ErasureReport
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			rep.add(table, 1)
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return rep, nil
	}
	if err != nil || dry {
		return rep, err
	}
	for key := range f.repos {
		if key == dir || strings.HasPrefix(key, dir+string(filepath.Separator)) {
			delete(f.repos, key)
		}
	}
	return rep, os.RemoveAll(dir)
}

func (f *fileStore) EraseRepo(ctx context.Context, repo string, dry bool) (ErasureReport, error) {
	if err := requireMaintenance(ctx); err != nil {
		return ErasureReport{}, err
	}
	dir, err := f.repoDir(repo)
	if err != nil {
		return ErasureReport{}, err
	}
	owner, name, _ := splitRepo(repo)
	return f.eraseWith(ctx, dir, keptOf{owner, strings.ToLower(name)}, func(f model.Follow) bool { return strings.EqualFold(f.Repo, repo) }, dry)
}

func (f *fileStore) eraseWith(ctx context.Context, dir string, of keptOf, follows func(model.Follow) bool, dry bool) (ErasureReport, error) {
	n, err := f.erase(follows, dry)
	if err != nil {
		return ErasureReport{}, err
	}
	kept, err := f.eraseKept(ctx, of, dry)
	if err != nil {
		return ErasureReport{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	rep, err := f.eraseDir(dir, "files", dry)
	rep.add("run_follows", n)
	rep.add(cacheEntries, kept)
	return rep, err
}

func (f *fileStore) EraseTenant(ctx context.Context, tenant string, dry bool) (ErasureReport, error) {
	if err := requireMaintenance(ctx); err != nil {
		return ErasureReport{}, err
	}
	tenant = strings.ToLower(tenant)
	if !validName(tenant) || tenant == systemTenant || strings.HasPrefix(tenant, ".") {
		return ErasureReport{}, ErrInvalidRef
	}
	dir, err := f.contained(filepath.Join(f.dir, tenant))
	if err != nil {
		return ErasureReport{}, err
	}
	return f.eraseWith(ctx, dir, keptOf{owner: tenant}, func(f model.Follow) bool { o, _, err := splitRepo(f.Repo); return err == nil && o == tenant }, dry)
}

func (f *fileStore) ErasePreferences(_ context.Context, user string) (bool, error) {
	path, err := f.preferencesPath(user)
	if err != nil {
		return false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
