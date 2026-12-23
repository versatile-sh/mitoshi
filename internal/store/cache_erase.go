package store

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

const cacheEntries = "cache_entries"

type keptOf struct{ owner, name string }

func (o keptOf) String() string { return strings.TrimSuffix(o.owner+"/"+o.name, "/") }

func (o keptOf) holds(key string) bool {
	owner, name := keptAbout(key)
	return owner == o.owner && (o.name == "" || o.name == name)
}

func ownerAndName(path string) (owner, name string) {
	parts := strings.SplitN(path, "/", 3)
	if len(parts) == 1 {
		return parts[0], ""
	}
	return parts[0], parts[1]
}

func upTo(s, stops string) string {
	if i := strings.IndexAny(s, stops); i >= 0 {
		return s[:i]
	}
	return s
}

func keptAbout(key string) (owner, name string) {
	key = strings.ToLower(key)
	if _, path, ok := strings.Cut(key, "/repos/"); ok {
		return ownerAndName(upTo(path, "?#"))
	}
	if kind, rest, ok := strings.Cut(key, "|"); ok {
		if kind == "kept" {
			_, rest, _ = strings.Cut(rest, "|")
		}
		key = rest
	}
	named := strings.Contains(key, "#")
	key = upTo(key, "|#?")
	if strings.Contains(key, "://") && !named {
		for _, of := range []string{"/orgs/", "/users/"} {
			if _, path, ok := strings.Cut(key, of); ok {
				return upTo(path, "/"), ""
			}
		}
		return "", ""
	}
	parts := strings.Split(key, "/")
	if len(parts) < 2 {
		return "", ""
	}
	return parts[len(parts)-2], parts[len(parts)-1]
}

func (m *memory) eraseKeptLocked(of keptOf, dry bool) (n int) {
	for slot := range m.cache {
		_, key, _ := strings.Cut(slot, cacheSlot("", ""))
		if !of.holds(key) {
			continue
		}
		n++
		if !dry {
			delete(m.cache, slot)
		}
	}
	return n
}

func keyOfFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	var rec struct {
		Key string `json:"key"`
	}
	if !strings.HasSuffix(path, packedCacheExt) {
		err = json.NewDecoder(io.LimitReader(f, 2*maxCacheBody)).Decode(&rec)
		return rec.Key, err
	}
	zr, err := gzip.NewReader(bufio.NewReader(f))
	if err != nil {
		return "", err
	}
	head, err := bufio.NewReader(io.LimitReader(zr, maxCacheHead)).ReadBytes('\n')
	if err != nil {
		return "", err
	}
	err = json.Unmarshal(head, &rec)
	return rec.Key, err
}

func (f *fileStore) eraseKept(ctx context.Context, of keptOf, dry bool) (n int, _ error) {
	err := filepath.WalkDir(filepath.Join(f.dir, cacheDirName), func(path string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		}
		if d.IsDir() || !strings.HasSuffix(path, packedCacheExt) && !strings.HasSuffix(path, plainCacheExt) {
			return nil
		}
		key, err := keyOfFile(path)
		if errors.Is(err, fs.ErrNotExist) || err == nil && !of.holds(key) {
			return nil
		}
		n++
		if dry {
			return nil
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return n, nil
	}
	return n, err
}

func (p *postgres) eraseKept(ctx context.Context, of keptOf, dry bool) (n int, _ error) {
	err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT kind, key FROM cache_entries WHERE tenant = $1 AND position($2 in lower(key)) > 0`, systemTenant, of.String())
		if err != nil {
			return err
		}
		type slot struct{ Kind, Key string }
		slots, err := pgx.CollectRows(rows, pgx.RowToStructByPos[slot])
		if err != nil {
			return err
		}
		slots = slices.DeleteFunc(slots, func(s slot) bool { return !of.holds(s.Key) })
		if n = len(slots); dry || n == 0 {
			return nil
		}
		kinds, keys := make([]string, n), make([]string, n)
		for i, s := range slots {
			kinds[i], keys[i] = s.Kind, s.Key
		}
		_, err = tx.Exec(ctx, `DELETE FROM cache_entries c USING unnest($2::text[], $3::text[]) AS o(kind, key)
			WHERE c.tenant = $1 AND c.kind = o.kind AND c.key = o.key`, systemTenant, kinds, keys)
		return err
	})
	return n, err
}
