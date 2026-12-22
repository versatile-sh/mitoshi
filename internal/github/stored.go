package github

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxStoredPages = 3

var _ model.StorageSource = (*DiagSource)(nil)

// CacheUsage reads how much a repository keeps in caches, in one request; GitHub refreshes the figure about every five minutes.
func (d *DiagSource) CacheUsage(ctx context.Context, repo string) (model.CacheUsage, error) {
	base, err := repoPath(repo)
	if err != nil {
		return model.CacheUsage{}, err
	}
	var w struct {
		Size  int64 `json:"active_caches_size_in_bytes"`
		Count int   `json:"active_caches_count"`
	}
	if err := d.c.GetJSON(ctx, base+"/actions/cache/usage", &w); err != nil {
		return model.CacheUsage{}, err
	}
	return model.CacheUsage{Count: w.Count, SizeBytes: w.Size}, nil
}

func (d *DiagSource) cacheLimit(ctx context.Context, base string) (int64, bool, error) {
	var w struct {
		GB int64 `json:"max_cache_size_gb"`
	}
	err := d.c.GetJSON(ctx, base+"/actions/cache/storage-limit", &w)
	switch {
	case unreadable(err) || err == nil && w.GB <= 0:
		return model.DefaultCacheLimit, false, nil
	case err != nil:
		return 0, false, err
	}
	return w.GB << 30, true, nil
}

func (d *DiagSource) storedPages(ctx context.Context, path string, fn func(body []byte) (more bool, err error)) error {
	pages := 0
	err := d.c.GetPages(ctx, path, func(body []byte) error {
		more, err := fn(body)
		if err != nil {
			return err
		}
		if pages++; !more || pages >= maxStoredPages {
			return errEnough
		}
		return nil
	})
	if errors.Is(err, errEnough) {
		return nil
	}
	return err
}

// Caches lists the largest caches of a repository, at most three pages of a hundred, with what all of them take and the size at which GitHub starts to evict.
// The limit is the documented default when the token may not read the one of the repository.
func (d *DiagSource) Caches(ctx context.Context, repo string) (model.CacheStore, error) {
	base, err := repoPath(repo)
	if err != nil {
		return model.CacheStore{}, err
	}
	usage, err := d.CacheUsage(ctx, repo)
	if err != nil {
		return model.CacheStore{}, err
	}
	out := model.CacheStore{Count: usage.Count, SizeBytes: usage.SizeBytes, Entries: []model.StoredCache{}}
	total := 0
	err = d.storedPages(ctx, base+"/actions/caches?per_page=100&sort=size_in_bytes&direction=desc", func(body []byte) (bool, error) {
		var w struct {
			Total  int `json:"total_count"`
			Caches []struct {
				ID       int64     `json:"id"`
				Ref      string    `json:"ref"`
				Key      string    `json:"key"`
				LastUsed time.Time `json:"last_accessed_at"`
				Created  time.Time `json:"created_at"`
				Size     int64     `json:"size_in_bytes"`
			} `json:"actions_caches"`
		}
		if json.Unmarshal(body, &w) != nil {
			return false, errors.New("github: decoding caches failed")
		}
		total = w.Total
		for _, c := range w.Caches {
			out.Entries = append(out.Entries, model.StoredCache{ID: c.ID, Key: c.Key, Ref: c.Ref, SizeBytes: c.Size, CreatedAt: c.Created, LastUsedAt: c.LastUsed})
		}
		return len(out.Entries) < total, nil
	})
	if err != nil {
		return model.CacheStore{}, err
	}
	out.Count, out.Whole = max(out.Count, total), len(out.Entries) >= total
	if out.LimitBytes, out.LimitKnown, err = d.cacheLimit(ctx, base); err != nil {
		return model.CacheStore{}, err
	}
	return out, nil
}

// Artifacts lists the newest artifacts of a repository, at most three pages of a hundred.
func (d *DiagSource) Artifacts(ctx context.Context, repo string) (model.ArtifactStore, error) {
	base, err := repoPath(repo)
	if err != nil {
		return model.ArtifactStore{}, err
	}
	out := model.ArtifactStore{Entries: []model.StoredArtifact{}}
	err = d.storedPages(ctx, base+"/actions/artifacts?per_page=100", func(body []byte) (bool, error) {
		var w struct {
			Total     int `json:"total_count"`
			Artifacts []struct {
				wireRunArtifact
				Run *struct {
					ID     int64  `json:"id"`
					Branch string `json:"head_branch"`
				} `json:"workflow_run"`
			} `json:"artifacts"`
		}
		if json.Unmarshal(body, &w) != nil {
			return false, errors.New("github: decoding artifacts failed")
		}
		out.Count = w.Total
		for _, a := range w.Artifacts {
			if a.CreatedAt == nil || a.ExpiresAt == nil {
				continue
			}
			v := model.StoredArtifact{ID: a.ID, Name: a.Name, SizeBytes: a.Size, Expired: a.Expired, CreatedAt: *a.CreatedAt, ExpiresAt: *a.ExpiresAt}
			if a.Run != nil {
				v.RunID, v.Branch = a.Run.ID, a.Run.Branch
			}
			out.Entries = append(out.Entries, v)
		}
		return len(out.Entries) < w.Total, nil
	})
	if err != nil {
		return model.ArtifactStore{}, err
	}
	out.Whole = len(out.Entries) >= out.Count
	return out, nil
}
