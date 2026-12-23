package httpx

import (
	"regexp"
	"strings"
	"sync"
)

var repoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// ValidRepo reports whether repo is an owner/name pair of allowed characters, at most 140 bytes long.
func ValidRepo(repo string) bool {
	if len(repo) > 140 || !repoPattern.MatchString(repo) {
		return false
	}
	owner, name, _ := strings.Cut(repo, "/")
	return owner != "." && owner != ".." && name != "." && name != ".."
}

// PlaceOf reads what stands between the slashes of a name or of an address of GitHub, without its host, query and fragment, and says whether it was an address.
func PlaceOf(word string) (segs []string, address bool) {
	word = strings.TrimSpace(word)
	if _, rest, ok := strings.Cut(word, "://"); ok {
		_, word, _ = strings.Cut(rest, "/")
		address = true
	} else if host, path, ok := strings.Cut(word, ":"); ok && strings.Contains(host, "@") {
		word, address = path, true
	} else if host, path, ok := strings.Cut(word, "/"); ok && strings.Contains(host, ".") {
		word, address = path, true
	}
	word, _, _ = strings.Cut(word, "?")
	word, _, _ = strings.Cut(word, "#")
	return strings.FieldsFunc(word, func(r rune) bool { return r == '/' }), address
}

// RepoNamed is the owner/name that a person wrote, or the one in the address of a repository or of any page in it.
func RepoNamed(word string) (string, bool) {
	segs, address := PlaceOf(word)
	if len(segs) < 2 || (len(segs) > 2 && !address) {
		return "", false
	}
	repo := segs[0] + "/" + strings.TrimSuffix(segs[1], ".git")
	return repo, ValidRepo(repo)
}

// Allowlist holds exact repositories and whole owners that are allowed, compared case-insensitively.
type Allowlist struct {
	mu     *sync.RWMutex
	Exact  map[string]struct{}
	Owners map[string]struct{}
}

// NewAllowlist builds an Allowlist from patterns, where owner/* allows every repository of that owner.
func NewAllowlist(patterns []string) Allowlist {
	a := Allowlist{mu: &sync.RWMutex{}, Exact: map[string]struct{}{}, Owners: map[string]struct{}{}}
	for _, p := range patterns {
		p = strings.ToLower(strings.TrimSpace(p))
		if owner, ok := strings.CutSuffix(p, "/*"); ok {
			a.Owners[owner] = struct{}{}
			continue
		}
		a.Exact[p] = struct{}{}
	}
	return a
}

// Add allows repo exactly, compared case-insensitively.
func (a Allowlist) Add(repo string) {
	a.mu.Lock()
	a.Exact[strings.ToLower(repo)] = struct{}{}
	a.mu.Unlock()
}

// Remove disallows repo exactly, compared case-insensitively.
func (a Allowlist) Remove(repo string) {
	a.mu.Lock()
	delete(a.Exact, strings.ToLower(repo))
	a.mu.Unlock()
}

// Allows reports whether repo matches an exact entry or its owner, compared case-insensitively.
func (a Allowlist) Allows(repo string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	repo = strings.ToLower(repo)
	if _, ok := a.Exact[repo]; ok {
		return true
	}
	owner, _, _ := strings.Cut(repo, "/")
	_, ok := a.Owners[owner]
	return ok
}
