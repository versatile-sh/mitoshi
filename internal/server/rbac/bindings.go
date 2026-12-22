package rbac

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/settings"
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
// WithoutGitHub lets them use it with no GitHub account, for the repositories that Repos names in full and read only.
type Binding struct {
	Provider      string   `json:"provider"`
	Group         string   `json:"group,omitempty"`
	GitHubTeam    string   `json:"github_team,omitempty"`
	GitHubOrg     string   `json:"github_org,omitempty"`
	EmailDomain   string   `json:"email_domain,omitempty"`
	Role          string   `json:"role"`
	Repos         GlobList `json:"repos,omitempty"`
	WithoutGitHub bool     `json:"without_github,omitempty"`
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

// Grant is one role a binding gave to a person, optionally limited to repository globs; WithoutGitHub says that it holds with no GitHub account.
type Grant struct {
	Role          string   `json:"role"`
	Repos         []string `json:"repos,omitempty"`
	Source        string   `json:"source"`
	WithoutGitHub bool     `json:"without_github,omitempty"`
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
	if !ProviderID.MatchString(b.Provider) {
		return fmt.Errorf("binding: provider %q is not a valid provider id", b.Provider)
	}
	if _, ok := RoleActions[b.Role]; !ok {
		return fmt.Errorf("binding: unknown role %q", b.Role)
	}
	if b.conditions() != 1 {
		return errors.New("binding: set exactly one of group, github_team, github_org, email_domain")
	}
	if len(b.Group) > core.MaxClaimLen {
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
	return b.validateWithoutGitHub()
}

// Matches is the condition of the binding as one word, such as group=testers.
func (b Binding) Matches() string {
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
			Role:          b.Role,
			Repos:         slices.Clone([]string(b.Repos)),
			Source:        "binding " + strconv.Itoa(i+1) + ": " + b.Matches(),
			WithoutGitHub: b.WithoutGitHub,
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
	p.Normalize()
	return p
}

// BindingStore holds the live bindings, bumps a generation on every change and persists edits through a settings store: a file, Postgres, or nothing.
type BindingStore struct {
	writeMu sync.Mutex
	mu      sync.RWMutex
	list    []Binding
	gen     uint64
	version int
	backend settings.Store
	file    bool
}

type bindingsFile struct {
	Bindings []Binding `json:"bindings"`
}

// ValidateBindings checks a binding list against the size and shape limits.
func ValidateBindings(list []Binding) error {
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

func decodeBindings(body []byte) ([]Binding, error) {
	var doc bindingsFile
	dec := json.NewDecoder(io.LimitReader(bytes.NewReader(body), maxFileBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	return doc.Bindings, nil
}

func encodeBindings(list []Binding) ([]byte, error) {
	if list == nil {
		list = []Binding{}
	}
	return json.Marshal(bindingsFile{Bindings: list})
}

// ValidateBindingsDocument is the check every settings store applies to a stored bindings document, the same one the bindings file gets.
func ValidateBindingsDocument(_ string, body []byte) error {
	list, err := decodeBindings(body)
	if err != nil {
		return fmt.Errorf("bindings: %w", err)
	}
	return ValidateBindings(list)
}

// NewBindingStore validates initial and, when path names an existing file, loads the edited list from it instead.
func NewBindingStore(initial []Binding, filePath string) (*BindingStore, error) {
	var backend settings.Store
	if filePath != "" {
		backend = settings.NewFileDocument(filePath, settings.KeyBindings, nil)
	}
	return newBindingStore(context.Background(), initial, backend, filePath != "")
}

// NewBindingStoreOn loads the bindings from backend, seeding them from initial when it holds none; a nil backend keeps edits in memory only.
func NewBindingStoreOn(ctx context.Context, initial []Binding, backend settings.Store) (*BindingStore, error) {
	return newBindingStore(ctx, initial, backend, false)
}

func newBindingStore(ctx context.Context, initial []Binding, backend settings.Store, file bool) (*BindingStore, error) {
	s := &BindingStore{gen: 1, backend: backend, file: file}
	list := initial
	if backend != nil {
		rec, ok, err := backend.Get(ctx, settings.GlobalScope, settings.KeyBindings)
		if err != nil {
			return nil, fmt.Errorf("bindings store: %w", err)
		}
		if ok {
			if list, err = decodeBindings(rec.Body); err != nil {
				return nil, fmt.Errorf("bindings store: %w", err)
			}
			s.version = rec.Version
		}
	}
	if err := ValidateBindings(list); err != nil {
		return nil, err
	}
	s.list = slices.Clone(list)
	if backend != nil && s.version == 0 && len(list) > 0 && !s.file {
		if err := s.seed(ctx, list); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *BindingStore) seed(ctx context.Context, list []Binding) error {
	body, err := encodeBindings(list)
	if err != nil {
		return err
	}
	rec, err := s.backend.Put(ctx, settings.Write{Scope: settings.GlobalScope, Key: settings.KeyBindings, Body: body, Actor: "config"})
	switch {
	case errors.Is(err, settings.ErrConflict):
		return s.reload(ctx)
	case err != nil:
		return fmt.Errorf("bindings store: %w", err)
	}
	s.version = rec.Version
	return nil
}

func (s *BindingStore) reload(ctx context.Context) error {
	rec, ok, err := s.backend.Get(ctx, settings.GlobalScope, settings.KeyBindings)
	if err != nil || !ok {
		return err
	}
	list, err := decodeBindings(rec.Body)
	if err != nil {
		return err
	}
	if err := ValidateBindings(list); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec.Version != s.version {
		s.list, s.version = slices.Clone(list), rec.Version
		s.gen++
	}
	return nil
}

// List returns a copy of the current bindings.
func (s *BindingStore) List() []Binding {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.list)
}

// Version is the stored version of the bindings; 0 means none was ever saved.
func (s *BindingStore) Version() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.version
}

// Gen changes whenever the bindings change; sessions resolved under an older value are re-resolved.
// Replicas that share the bindings also share the value, because they share the sessions that carry it.
func (s *BindingStore) Gen() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.backend != nil && !s.file {
		return uint64(s.version)
	}
	return s.gen
}

// NeedsGitHub reports whether any binding for provider relies on a GitHub team or org.
func (s *BindingStore) NeedsGitHub(provider string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.ContainsFunc(s.list, func(b Binding) bool {
		return b.Provider == provider && (b.GitHubTeam != "" || b.GitHubOrg != "")
	})
}

// Persistent reports whether edits survive a restart.
func (s *BindingStore) Persistent() bool { return s.backend != nil }

// Shared reports whether other replicas read the same bindings, so an edit must name the version it was made against.
func (s *BindingStore) Shared() bool { return s.backend != nil && !s.file }

// Replace validates and installs a new list against the version this replica holds.
func (s *BindingStore) Replace(list []Binding) error {
	_, err := s.Edit(context.Background(), list, -1, "system", nil)
	return err
}

// Edit validates and installs list as the next version; expected is the version the editor saw, or -1 for the current one.
// A stale expected version is settings.ErrConflict; audit runs before the edit commits and an error from it abandons the edit.
func (s *BindingStore) Edit(ctx context.Context, list []Binding, expected int, actor string, audit func(before, after settings.Record) error) (int, error) {
	if err := ValidateBindings(list); err != nil {
		return 0, err
	}
	list = slices.Clone(list)
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	version := s.Version()
	if expected >= 0 && expected != version {
		return version, settings.ErrConflict
	}
	if s.backend != nil {
		body, err := encodeBindings(list)
		if err != nil {
			return version, err
		}
		rec, err := s.backend.Put(ctx, settings.Write{Scope: settings.GlobalScope, Key: settings.KeyBindings, Expected: version, Body: body, Actor: actor, Record: audit})
		if err != nil {
			if errors.Is(err, settings.ErrConflict) {
				_ = s.reload(ctx)
			}
			return version, err
		}
		version = rec.Version
	} else if audit != nil {
		if err := audit(settings.Record{}, settings.Record{Version: version + 1}); err != nil {
			return version, err
		}
		version++
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list, s.version = list, version
	s.gen++
	return version, nil
}

// Reload re-reads the stored bindings and, when another replica saved a newer version, installs it and bumps the generation.
func (s *BindingStore) Reload(ctx context.Context) error {
	if s.backend == nil || s.file {
		return nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.reload(ctx)
}

// Watch reloads the bindings when another replica announces a change and every 30 seconds, so a missed announcement costs one check.
func (s *BindingStore) Watch(ctx context.Context, notify state.Notifier, onErr func(error)) {
	if !s.Shared() {
		return
	}
	wake := make(chan struct{}, 1)
	if notify != nil {
		stop := notify.Subscribe(state.TopicSettings, func(string) {
			select {
			case wake <- struct{}{}:
			default:
			}
		})
		defer stop()
	}
	t := time.NewTicker(SettingsCheckEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-t.C:
		}
		rctx, cancel := context.WithTimeout(ctx, SettingsKeyTimeout)
		if err := s.Reload(rctx); err != nil && onErr != nil {
			onErr(err)
		}
		cancel()
	}
}
