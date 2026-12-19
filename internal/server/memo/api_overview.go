package memo

import "time"

// RunCountTTL is how long a cached run count stays valid.
const RunCountTTL = 5 * time.Minute

// RepoMeta holds a repository's default branch and its number of open pull requests.
type RepoMeta struct {
	DefaultBranch string
	OpenPRs       int
}
