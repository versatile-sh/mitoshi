package memo

import (
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Set groups the API response caches of one server. Outdated, when set, is told every repository of which DropPR forgets the pull requests.
type Set struct {
	PRList   *Cache[model.PRPage]
	PRCounts *Cache[model.PRCounts]
	Meta     *Cache[RepoMeta]
	Run      *Cache[model.Run]
	Count    *Cache[model.RunCount]
	Outdated func(repo string)
}

// NewSet builds the caches with their TTLs on the given clock.
func NewSet(now func() time.Time) *Set {
	return &Set{
		PRList:   NewCache[model.PRPage](APICacheTTL, now),
		PRCounts: NewCache[model.PRCounts](APICacheTTL, now),
		Meta:     NewCache[RepoMeta](APICacheTTL, now),
		Run:      NewCache[model.Run](RunCacheTTL, now),
		Count:    NewCache[model.RunCount](RunCountTTL, now),
	}
}

// Size is the number of live entries across the pull request, metadata and run caches.
func (s *Set) Size() int { return s.PRList.Size() + s.PRCounts.Size() + s.Meta.Size() + s.Run.Size() }

// Clear empties the pull request, metadata and run caches.
func (s *Set) Clear() {
	s.PRList.Clear()
	s.PRCounts.Clear()
	s.Meta.Clear()
	s.Run.Clear()
}

// DropPR forgets every cached pull request list of repo, matched case-insensitively.
func (s *Set) DropPR(repo string) {
	s.PRList.DropWhere(func(key string) bool {
		name, _, _ := strings.Cut(key, "\x00")
		return strings.EqualFold(name, repo)
	})
	s.PRCounts.DropWhere(func(key string) bool { return strings.EqualFold(key, repo) })
	if s.Outdated != nil {
		s.Outdated(repo)
	}
}
