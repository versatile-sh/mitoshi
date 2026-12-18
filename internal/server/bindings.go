package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	maxBindings    = 500
	maxBindingGlob = 100
	maxGlobs       = 20
	maxFileBytes   = 1 << 20
)

var roleRank = map[string]int{"viewer": 1, "maintainer": 2, "admin": 3}

// GlobList is a list of repository globs; JSON accepts one string or an array of strings.
type GlobList []string

// UnmarshalJSON accepts a single glob string or an array of globs.
func (g *GlobList) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*g = GlobList{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return errors.New("repos must be a glob string or a list of glob strings")
	}
	*g = many
	return nil
}

// Binding gives a role to everyone a condition matches at one provider; exactly one condition is set.
type Binding struct {
	Provider    string   `json:"provider"`
	Group       string   `json:"group,omitempty"`
	GitHubTeam  string   `json:"github_team,omitempty"`
	GitHubOrg   string   `json:"github_org,omitempty"`
	EmailDomain string   `json:"email_domain,omitempty"`
	Role        string   `json:"role"`
	Repos       GlobList `json:"repos,omitempty"`
}

// Principal is the verified identity a binding is evaluated for.
type Principal struct {
	Provider      string
	Login         string
	Email         string
	EmailVerified bool
	Groups        []string
	Orgs          []string
	Teams         []string
}

// Grant is one role a binding gave to a person, optionally limited to repository globs.
type Grant struct {
	Role   string   `json:"role"`
	Repos  []string `json:"repos,omitempty"`
	Source string   `json:"source"`
}

func (b Binding) conditions() int {
	n := 0
	for _, v := range []string{b.Group, b.GitHubTeam, b.GitHubOrg, b.EmailDomain} {
		if v != "" {
			n++
		}
	}
	return n
}

func (b Binding) validate() error {
	if !providerID.MatchString(b.Provider) {
		return fmt.Errorf("binding: provider %q is not a valid provider id", b.Provider)
	}
	if _, ok := roleActions[b.Role]; !ok {
		return fmt.Errorf("binding: unknown role %q", b.Role)
	}
	if b.conditions() != 1 {
		return errors.New("binding: set exactly one of group, github_team, github_org, email_domain")
	}
	if len(b.Group) > maxClaimLen {
		return errors.New("binding: group is too long")
	}
	if b.GitHubTeam != "" {
		org, slug, ok := strings.Cut(b.GitHubTeam, "/")
		if !ok || org == "" || slug == "" || strings.Contains(slug, "/") {
			return fmt.Errorf("binding: github_team %q must be org/team-slug", b.GitHubTeam)
		}
	}
	if strings.Contains(b.GitHubOrg, "/") || strings.Contains(b.EmailDomain, "@") {
		return errors.New("binding: github_org is a bare organization and email_domain a bare domain")
	}
	if len(b.Repos) > maxGlobs {
		return errors.New("binding: too many repos globs")
	}
	for _, g := range b.Repos {
		if g == "" || len(g) > maxBindingGlob {
			return errors.New("binding: repos glob is empty or too long")
		}
		if _, err := path.Match(strings.ToLower(g), "x"); err != nil {
			return fmt.Errorf("binding: bad repos glob %q", g)
		}
	}
	return nil
}

func (b Binding) describe() string {
	switch {
	case b.Group != "":
		return "group=" + b.Group
	case b.GitHubTeam != "":
		return "github_team=" + b.GitHubTeam
	case b.GitHubOrg != "":
		return "github_org=" + b.GitHubOrg
	}
	return "email_domain=" + b.EmailDomain
}

func (b Binding) matches(p Principal) bool {
	if b.Provider != p.Provider {
		return false
	}
	switch {
	case b.Group != "":
		return slices.Contains(p.Groups, b.Group)
	case b.GitHubTeam != "":
		return slices.Contains(p.Teams, strings.ToLower(b.GitHubTeam))
	case b.GitHubOrg != "":
		return slices.Contains(p.Orgs, strings.ToLower(b.GitHubOrg))
	}
	return p.EmailVerified && p.Email != "" && emailDomain(p.Email) == strings.ToLower(b.EmailDomain)
}

// ResolveBindings returns the grants of every binding that matches p, in binding order; email_domain needs a verified email.
func ResolveBindings(bindings []Binding, p Principal) []Grant {
	var out []Grant
	for i, b := range bindings {
		if !b.matches(p) {
			continue
		}
		out = append(out, Grant{
			Role:   b.Role,
			Repos:  slices.Clone([]string(b.Repos)),
			Source: "binding " + strconv.Itoa(i+1) + ": " + b.describe(),
		})
	}
	return out
}

func repoGlobMatch(pattern, owner, name string) bool {
	pattern = strings.ToLower(pattern)
	target := name
	if strings.Contains(pattern, "/") {
		target = owner + "/" + name
	}
	ok, _ := path.Match(pattern, strings.ToLower(target))
	return ok
}

func (g Grant) covers(owner, name string) bool {
	if len(g.Repos) == 0 {
		return true
	}
	return slices.ContainsFunc(g.Repos, func(p string) bool { return repoGlobMatch(p, strings.ToLower(owner), strings.ToLower(name)) })
}

func grantRoles(grants []Grant, owner, name string) []string {
	var out []string
	for _, g := range grants {
		if g.covers(owner, name) && !slices.Contains(out, g.Role) {
			out = append(out, g.Role)
		}
	}
	return out
}

// RoleSummary lists the distinct roles of grants: the highest of viewer, maintainer and admin first, then the others.
func RoleSummary(grants []Grant) []string {
	top, topName := 0, ""
	var extra []string
	for _, g := range grants {
		if r, ok := roleRank[g.Role]; ok {
			if r > top {
				top, topName = r, g.Role
			}
		} else if !slices.Contains(extra, g.Role) {
			extra = append(extra, g.Role)
		}
	}
	slices.Sort(extra)
	if topName == "" {
		return extra
	}
	return append([]string{topName}, extra...)
}

// BindingsPolicy is the policy used when only bindings are configured: each role allows its actions on every repository.
func BindingsPolicy() *Policy {
	p := &Policy{Version: 1}
	for _, role := range []string{"viewer", "maintainer", "admin", "auditor"} {
		p.Rules = append(p.Rules, Rule{ID: "binding-" + role, Effect: "allow", Subject: SubjectMatch{Roles: []string{role}}})
	}
	p.normalize()
	return p
}

// BindingStore holds the live bindings, bumps a generation on every change and persists edits to an optional file.
type BindingStore struct {
	writeMu sync.Mutex
	mu      sync.RWMutex
	list    []Binding
	gen     uint64
	path    string
}

type bindingsFile struct {
	Bindings []Binding `json:"bindings"`
}

func validateBindings(list []Binding) error {
	if len(list) > maxBindings {
		return fmt.Errorf("binding: at most %d bindings", maxBindings)
	}
	for i, b := range list {
		if err := b.validate(); err != nil {
			return fmt.Errorf("binding %d: %w", i+1, err)
		}
	}
	return nil
}

// NewBindingStore validates initial and, when path names an existing file, loads the edited list from it instead.
func NewBindingStore(initial []Binding, filePath string) (*BindingStore, error) {
	s := &BindingStore{path: filePath, gen: 1}
	list := initial
	if filePath != "" {
		f, err := os.Open(filePath)
		switch {
		case err == nil:
			defer func() { _ = f.Close() }()
			var doc bindingsFile
			dec := json.NewDecoder(io.LimitReader(f, maxFileBytes))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&doc); err != nil {
				return nil, fmt.Errorf("bindings file: %w", err)
			}
			list = doc.Bindings
		case !errors.Is(err, os.ErrNotExist):
			return nil, fmt.Errorf("bindings file: %w", err)
		}
	}
	if err := validateBindings(list); err != nil {
		return nil, err
	}
	s.list = slices.Clone(list)
	return s, nil
}

// List returns a copy of the current bindings.
func (s *BindingStore) List() []Binding {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.list)
}

// Gen changes whenever the bindings change; sessions resolved under an older value are re-resolved.
func (s *BindingStore) Gen() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.gen
}

func (s *BindingStore) needsGitHub(provider string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.ContainsFunc(s.list, func(b Binding) bool {
		return b.Provider == provider && (b.GitHubTeam != "" || b.GitHubOrg != "")
	})
}

// Persistent reports whether edits survive a restart.
func (s *BindingStore) Persistent() bool { return s.path != "" }

// Replace validates and installs a new list, writing it to the file first when one is configured.
func (s *BindingStore) Replace(list []Binding) error {
	if err := validateBindings(list); err != nil {
		return err
	}
	list = slices.Clone(list)
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.path != "" {
		if err := writeBindingsFile(s.path, list); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = list
	s.gen++
	return nil
}

func writeBindingsFile(file string, list []Binding) error {
	body, err := json.MarshalIndent(bindingsFile{Bindings: list}, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".bindings-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := io.Copy(tmp, bytes.NewReader(append(body, '\n'))); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), file); err != nil {
		return err
	}
	return syncDir(dir)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}
