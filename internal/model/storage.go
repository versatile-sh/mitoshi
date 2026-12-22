package model

import (
	"context"
	"time"
)

// DefaultCacheLimit is the size of the caches of a repository at which GitHub starts to evict, unless the limit of the repository was raised.
const DefaultCacheLimit = 10 << 30

// StoredCache is one cache of the runner platform as it lists it; Ref is the branch or pull request that saved it.
type StoredCache struct {
	ID         int64     `json:"id"`
	Key        string    `json:"key"`
	Ref        string    `json:"ref"`
	SizeBytes  int64     `json:"size_bytes"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
}

// CacheStore is the caches of a repository, largest first. Whole is false when there are more than were listed,
// and LimitKnown is false when LimitBytes is the documented default because the token may not read the limit of the repository.
type CacheStore struct {
	Count      int           `json:"count"`
	SizeBytes  int64         `json:"size_bytes"`
	LimitBytes int64         `json:"limit_bytes"`
	LimitKnown bool          `json:"limit_known"`
	Entries    []StoredCache `json:"entries"`
	Whole      bool          `json:"whole"`
}

// CacheUsage is how much a repository keeps in caches.
type CacheUsage struct {
	Count     int   `json:"count"`
	SizeBytes int64 `json:"size_bytes"`
}

// StoredArtifact is one artifact a run left behind.
type StoredArtifact struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	SizeBytes int64     `json:"size_bytes"`
	Expired   bool      `json:"expired"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	RunID     int64     `json:"run_id"`
	Branch    string    `json:"branch,omitempty"`
}

// ArtifactStore is the newest artifacts of a repository; Whole is false when there are more than were listed.
type ArtifactStore struct {
	Count   int              `json:"count"`
	Entries []StoredArtifact `json:"entries"`
	Whole   bool             `json:"whole"`
}

// StorageSource reads what the runs of a repository keep on the platform. Every read is on demand and fails with an error that carries the HTTP status when the token may not make it.
type StorageSource interface {
	CacheUsage(ctx context.Context, repo string) (CacheUsage, error)
	Caches(ctx context.Context, repo string) (CacheStore, error)
	Artifacts(ctx context.Context, repo string) (ArtifactStore, error)
}
