// Package erasure removes a person, a repository or an organisation from the server and reports what it removed.
// Every run can be a dry run that only counts, and every real run is safe to repeat after a partial failure.
package erasure

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/blob"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/store"
)

// Scope is what an erasure removes.
type Scope string

// The erasure scopes.
const (
	ScopeUser Scope = "user"
	ScopeRepo Scope = "repo"
	ScopeOrg  Scope = "org"
)

var (
	// ErrInvalidTarget reports a target that names nothing erasable.
	ErrInvalidTarget = errors.New("erasure: invalid target")
	// ErrUnsupported reports a scope the configured backends cannot erase.
	ErrUnsupported = errors.New("erasure: not supported by the configured storage")
)

const deleteBatch = 200

// Target names what to erase: a person by login or subject, a repository, or an organisation by owner.
type Target struct {
	Scope Scope
	Login string
	Sub   string
	Repo  string
	Owner string
}

// Name is the canonical text an operator must type to confirm a real run.
func (t Target) Name() string {
	switch t.Scope {
	case ScopeUser:
		return strings.ToLower(strings.TrimSpace(cmpOr(t.Login, t.Sub)))
	case ScopeRepo:
		return strings.ToLower(strings.TrimSpace(t.Repo))
	}
	return strings.ToLower(strings.TrimSpace(t.Owner))
}

func cmpOr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func validPart(s string) bool {
	return s != "" && len(s) <= 256 && !strings.ContainsAny(s, "\x00\r\n")
}

// Validate refuses a target that is empty, malformed or protected.
func (t Target) Validate() error {
	switch t.Scope {
	case ScopeUser:
		if (strings.TrimSpace(t.Login) == "") == (strings.TrimSpace(t.Sub) == "") {
			return fmt.Errorf("%w: send exactly one of login or sub", ErrInvalidTarget)
		}
		if !validPart(t.Name()) {
			return fmt.Errorf("%w: malformed identity", ErrInvalidTarget)
		}
	case ScopeRepo:
		owner, name, ok := strings.Cut(t.Name(), "/")
		if !ok || !validPart(owner) || !validPart(name) || strings.Contains(name, "/") || owner == "_system" {
			return fmt.Errorf("%w: repo must be owner/name", ErrInvalidTarget)
		}
	case ScopeOrg:
		o := t.Name()
		if !validPart(o) || strings.Contains(o, "/") || strings.HasPrefix(o, "_") || strings.HasPrefix(o, ".") || o == "*" {
			return fmt.Errorf("%w: owner is not an organisation", ErrInvalidTarget)
		}
	default:
		return fmt.Errorf("%w: unknown scope", ErrInvalidTarget)
	}
	return nil
}

// Report is the outcome of a run: rows per table (or component) and objects in the blob store.
type Report struct {
	Scope  Scope          `json:"scope"`
	Target string         `json:"target"`
	DryRun bool           `json:"dry_run"`
	Tables map[string]int `json:"tables"`
	Blobs  int            `json:"blobs"`
	Total  int            `json:"total"`
	Notes  []string       `json:"notes,omitempty"`
}

func (r *Report) add(table string, n int) {
	if n == 0 {
		return
	}
	if r.Tables == nil {
		r.Tables = map[string]int{}
	}
	r.Tables[table] += n
}

func (r *Report) finish() {
	r.Total = r.Blobs
	for _, n := range r.Tables {
		r.Total += n
	}
}

// Summary is the counts as one audit detail string: table=n pairs in sorted order, never any erased content.
func (r Report) Summary() string {
	keys := make([]string, 0, len(r.Tables))
	for k := range r.Tables {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys)+1)
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, r.Tables[k]))
	}
	parts = append(parts, fmt.Sprintf("blobs=%d", r.Blobs))
	return strings.Join(parts, " ")
}

// Identity is what a user erasure needs from sign-in state: the stores of sessions and links and a revoker that also forgets cached permissions.
type Identity struct {
	State     *state.Stores
	Revoke    func(login, sub string)
	Providers func() []string
}

// Service runs erasures over the configured backends; Chats, Blobs and Identity may be nil when that backend is not configured.
type Service struct {
	Store    model.Store
	Chats    conv.Store
	Blobs    blob.Store
	Identity Identity
	Now      func() time.Time
}

// Run erases t, or only counts when dry is set. The context must not be bound to one tenant.
func (s *Service) Run(ctx context.Context, t Target, dry bool) (Report, error) {
	if err := t.Validate(); err != nil {
		return Report{}, err
	}
	rep := Report{Scope: t.Scope, Target: t.Name(), DryRun: dry}
	var err error
	switch t.Scope {
	case ScopeUser:
		err = s.eraseUser(ctx, t, dry, &rep)
	case ScopeRepo:
		err = s.eraseRepo(ctx, t, dry, &rep)
	default:
		err = s.eraseOrg(ctx, t, dry, &rep)
	}
	rep.finish()
	return rep, err
}

func (s *Service) eraser() (store.Eraser, error) {
	e, ok := s.Store.(store.Eraser)
	if !ok {
		return nil, ErrUnsupported
	}
	return e, nil
}

func (s *Service) eraseRepo(ctx context.Context, t Target, dry bool, rep *Report) error {
	e, err := s.eraser()
	if err != nil {
		return err
	}
	res, err := e.EraseRepo(ctx, t.Name(), dry)
	for k, n := range res.Rows {
		rep.add(k, n)
	}
	if err != nil {
		return err
	}
	rep.Blobs = len(res.BlobKeys)
	if rep.Blobs == 0 {
		return nil
	}
	if s.Blobs == nil {
		rep.Blobs = 0
		rep.Notes = append(rep.Notes, "no blob store is configured; the log objects of this repository were not touched")
		return nil
	}
	if dry {
		return nil
	}
	for _, k := range res.BlobKeys {
		if err := s.Blobs.Delete(ctx, k); err != nil && !errors.Is(err, blob.ErrNotFound) {
			return fmt.Errorf("erasure: delete object: %w", err)
		}
	}
	return nil
}

func (s *Service) eraseOrg(ctx context.Context, t Target, dry bool, rep *Report) error {
	e, err := s.eraser()
	if err != nil {
		return err
	}
	res, err := e.EraseTenant(ctx, t.Name(), dry)
	for k, n := range res.Rows {
		rep.add(k, n)
	}
	if err != nil {
		return err
	}
	if s.Blobs == nil {
		rep.Notes = append(rep.Notes, "no blob store is configured; no objects were counted or removed")
		return nil
	}
	return s.eraseObjects(ctx, "t/"+t.Name()+"/", dry, rep)
}

func (s *Service) eraseObjects(ctx context.Context, prefix string, dry bool, rep *Report) error {
	var batch []string
	flush := func() error {
		for _, k := range batch {
			if err := s.Blobs.Delete(ctx, k); err != nil && !errors.Is(err, blob.ErrNotFound) {
				return fmt.Errorf("erasure: delete object: %w", err)
			}
		}
		batch = batch[:0]
		return nil
	}
	for info, err := range s.Blobs.List(ctx, prefix) {
		if err != nil {
			return fmt.Errorf("erasure: list objects: %w", err)
		}
		rep.Blobs++
		if dry {
			continue
		}
		batch = append(batch, info.Key)
		if len(batch) >= deleteBatch {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	return flush()
}

func (s *Service) eraseUser(ctx context.Context, t Target, dry bool, rep *Report) error {
	actors, ok := s.Store.(store.ActorEraser)
	if !ok {
		return fmt.Errorf("%w: user erasure needs the Postgres store, which keeps the audit chain verifiable", ErrUnsupported)
	}
	login, sub := strings.ToLower(strings.TrimSpace(t.Login)), strings.ToLower(strings.TrimSpace(t.Sub))
	who := model.ActorsOf(login, sub)
	if err := s.eraseSessions(ctx, login, sub, dry, rep); err != nil {
		return err
	}
	if err := s.eraseLinks(ctx, login, sub, who, dry, rep); err != nil {
		return err
	}
	if err := s.eraseChats(ctx, who, dry, rep); err != nil {
		return err
	}
	if err := s.erasePreferences(ctx, login, sub, dry, rep); err != nil {
		return err
	}
	if err := s.eraseFollows(ctx, login, sub, dry, rep); err != nil {
		return err
	}
	res, err := actors.EraseActors(ctx, who, dry)
	for k, n := range res.Rows {
		rep.add(k, n)
	}
	return err
}

func (s *Service) eraseSessions(ctx context.Context, login, sub string, dry bool, rep *Report) error {
	st := s.Identity.State
	if st == nil {
		return nil
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	all, err := st.Sessions.List(ctx, now)
	if err != nil {
		return err
	}
	n := 0
	for _, sess := range all {
		if (login != "" && strings.EqualFold(sess.Login, login)) || (sub != "" && strings.EqualFold(sess.Sub, sub)) {
			n++
		}
	}
	rep.add("sessions", n)
	if dry || s.Identity.Revoke == nil {
		return nil
	}
	s.Identity.Revoke(login, sub)
	return nil
}

func (s *Service) eraseLinks(ctx context.Context, login, sub string, who model.ActorMatch, dry bool, rep *Report) error {
	st := s.Identity.State
	if st == nil {
		return nil
	}
	n, err := st.Links.Forget(ctx, sub, login, dry)
	if err != nil {
		return err
	}
	rep.add("identity_links", n)
	m, err := st.MCP.CloseOwners(ctx, who, dry)
	rep.add("mcp_sessions", m)
	return err
}

func (s *Service) eraseChats(ctx context.Context, who model.ActorMatch, dry bool, rep *Report) error {
	if s.Chats == nil {
		return nil
	}
	e, ok := s.Chats.(conv.OwnerEraser)
	if !ok {
		rep.Notes = append(rep.Notes, "the assistant store cannot erase by owner; conversations were not touched")
		return nil
	}
	res, err := e.EraseOwners(ctx, who, dry)
	rep.add("ai_conversations", res.Conversations)
	rep.add("ai_messages", res.Messages)
	rep.add("ai_usage", res.Usage)
	return err
}

func (s *Service) erasePreferences(ctx context.Context, login, sub string, dry bool, rep *Report) error {
	pe, ok := s.Store.(store.PreferencesEraser)
	if !ok {
		return nil
	}
	pg, canCount := s.Store.(store.Preferences)
	for _, provider := range s.Identity.providers() {
		for _, subject := range []string{sub, login} {
			if subject == "" {
				continue
			}
			key := provider + "\x00" + subject
			if dry {
				if !canCount {
					continue
				}
				if _, found, err := pg.GetPreferences(ctx, key); err != nil {
					return err
				} else if found {
					rep.add("user_preferences", 1)
				}
				continue
			}
			found, err := pe.ErasePreferences(ctx, key)
			if err != nil {
				return err
			}
			if found {
				rep.add("user_preferences", 1)
			}
		}
	}
	return nil
}

func (s *Service) eraseFollows(ctx context.Context, login, sub string, dry bool, rep *Report) error {
	fe, ok := s.Store.(store.FollowsEraser)
	if !ok {
		return nil
	}
	for _, provider := range s.Identity.providers() {
		for _, subject := range []string{sub, login} {
			if subject == "" {
				continue
			}
			n, err := fe.EraseFollows(ctx, provider+"\x00"+subject, dry)
			if err != nil {
				return err
			}
			if n > 0 {
				rep.add("run_follows", n)
			}
		}
	}
	return nil
}

func (i Identity) providers() []string {
	if i.Providers == nil {
		return nil
	}
	return i.Providers()
}
