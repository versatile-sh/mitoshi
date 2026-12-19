package store

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const touchEvery = time.Hour

// PruneCache removes the oldest entries until the bodies fit in maxBytes and returns how many it removed.
func (m *memory) PruneCache(_ context.Context, maxBytes int64) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	type slot struct {
		key  string
		at   time.Time
		size int64
	}
	slots := make([]slot, 0, len(m.cache))
	var total int64
	for k, e := range m.cache {
		slots = append(slots, slot{k, e.At, int64(len(e.Body))})
		total += int64(len(e.Body))
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i].at.Before(slots[j].at) })
	removed := 0
	for _, s := range slots {
		if total <= maxBytes {
			break
		}
		delete(m.cache, s.key)
		total -= s.size
		removed++
	}
	return removed, nil
}

func (f *fileStore) touch(path string, info fs.FileInfo) {
	now := time.Now()
	if now.Sub(info.ModTime()) > touchEvery {
		_ = os.Chtimes(path, now, now)
	}
}

// PruneCache removes the least recently used cache files until they fit in maxBytes and returns how many it removed.
func (f *fileStore) PruneCache(ctx context.Context, maxBytes int64) (int, error) {
	type entry struct {
		path string
		mod  time.Time
		size int64
	}
	var files []entry
	var total int64
	root := filepath.Join(f.dir, cacheDirName)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		files = append(files, entry{path, info.ModTime(), info.Size()})
		total += info.Size()
		return nil
	})
	if err != nil {
		return 0, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	removed := 0
	for _, e := range files {
		if total <= maxBytes {
			break
		}
		if err := os.Remove(e.path); err != nil && !os.IsNotExist(err) {
			return removed, err
		}
		total -= e.size
		removed++
	}
	return removed, nil
}

// PruneCache removes the oldest entries until the bodies fit in maxBytes and returns how many it removed.
func (p *postgres) PruneCache(ctx context.Context, maxBytes int64) (int, error) {
	removed := 0
	err := p.withTenant(ctx, systemTenant, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM cache_entries c USING (
			SELECT kind, key, SUM(octet_length(body)) OVER (ORDER BY at DESC, kind, key) AS running
			FROM cache_entries WHERE tenant = $1
		) o WHERE c.tenant = $1 AND c.kind = o.kind AND c.key = o.key AND o.running > $2::bigint`, systemTenant, maxBytes)
		removed = int(tag.RowsAffected())
		return err
	})
	return removed, err
}
