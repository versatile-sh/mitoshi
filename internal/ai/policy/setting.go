package policy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
)

// Class is a category of data a tool returns; an external provider only sees the classes a tenant ticked.
type Class string

// Data classes a tenant can allow.
const (
	ClassRunMetadata Class = "run_metadata"
	ClassFindings    Class = "findings"
	ClassDiagnostics Class = "diagnostics"
	ClassLogExcerpts Class = "log_excerpts"
	ClassSamples     Class = "samples"
)

// AllClasses lists every data class.
var AllClasses = []Class{ClassRunMetadata, ClassFindings, ClassDiagnostics, ClassLogExcerpts, ClassSamples}

const (
	// AuditDigest keeps prompt and answer text out of the audit and stores SHA-256 digests.
	AuditDigest = "digest"
	// AuditFull stores the redacted text in the audit.
	AuditFull = "full"

	// DefaultRetentionDays is the conversation retention used when a tenant sets none.
	DefaultRetentionDays = 30
	// MaxRetentionDays is the longest retention a tenant can choose.
	MaxRetentionDays = 365
)

// Setting is the per-tenant `ai` setting; it holds names and ceilings only, never a URL or a key.
type Setting struct {
	Enabled       bool    `json:"enabled"`
	Provider      string  `json:"provider"`
	Model         string  `json:"model"`
	Classes       []Class `json:"classes"`
	Budgets       Budgets `json:"budgets"`
	RetentionDays int     `json:"retention_days"`
	AuditContent  string  `json:"audit_content"`
}

// FieldError names one rejected field of a Setting.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Normalized returns s with defaults applied and classes deduplicated and ordered.
func (s Setting) Normalized() Setting {
	if s.RetentionDays == 0 {
		s.RetentionDays = DefaultRetentionDays
	}
	if s.AuditContent == "" {
		s.AuditContent = AuditDigest
	}
	classes := slices.Clone(s.Classes)
	slices.Sort(classes)
	s.Classes = slices.Compact(classes)
	if s.Classes == nil {
		s.Classes = []Class{}
	}
	return s
}

// Validate checks s against the operator ceiling and returns every rejected field.
func (s Setting) Validate(op Operator) []FieldError {
	var errs []FieldError
	bad := func(field, msg string) { errs = append(errs, FieldError{field, msg}) }
	for _, c := range s.Classes {
		if !slices.Contains(AllClasses, c) {
			bad("classes", fmt.Sprintf("unknown data class %q", c))
		}
	}
	if s.RetentionDays < 1 || s.RetentionDays > MaxRetentionDays {
		bad("retention_days", fmt.Sprintf("must be between 1 and %d", MaxRetentionDays))
	}
	if s.AuditContent != AuditDigest && s.AuditContent != AuditFull {
		bad("audit_content", "must be digest or full")
	}
	if s.Budgets.UserDayMicroUSD < 0 || (op.Enabled && s.Budgets.UserDayMicroUSD > op.Budgets.UserDayMicroUSD) {
		bad("budgets.user_day_micro_usd", "must not exceed the operator budget")
	}
	if s.Budgets.TenantDayMicroUSD < 0 || (op.Enabled && s.Budgets.TenantDayMicroUSD > op.Budgets.TenantDayMicroUSD) {
		bad("budgets.tenant_day_micro_usd", "must not exceed the operator budget")
	}
	if !s.Enabled && s.Provider == "" && s.Model == "" {
		return errs
	}
	p, ok := op.Provider(s.Provider)
	switch {
	case !ok:
		bad("provider", "is not offered by the operator")
	case !slices.Contains(p.Models, s.Model):
		bad("model", "is not offered for this provider")
	}
	return errs
}

// Versioned is a stored Setting with its version; version 0 is the implicit disabled default.
type Versioned struct {
	Version int     `json:"version"`
	Digest  string  `json:"digest"`
	Setting Setting `json:"setting"`
}

// ErrConflict reports a write made against a version that is no longer current.
var ErrConflict = errors.New("ai settings: version conflict")

// Store keeps the versioned per-tenant setting; Put commits only when record succeeds, so a write never outlives a failed audit.
type Store interface {
	Get(ctx context.Context, tenant string) (Versioned, error)
	Put(ctx context.Context, tenant string, expected int, next Setting, digest func(Setting) string, record func(before, after Versioned) error) (Versioned, error)
}

type memoryStore struct {
	mu sync.Mutex
	m  map[string]Versioned
}

// NewMemoryStore returns a process-local Store; a persistent one belongs to the versioned settings store.
func NewMemoryStore() Store { return &memoryStore{m: map[string]Versioned{}} }

func (s *memoryStore) Get(_ context.Context, tenant string) (Versioned, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m[tenant], nil
}

func (s *memoryStore) Put(_ context.Context, tenant string, expected int, next Setting, digest func(Setting) string, record func(before, after Versioned) error) (Versioned, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.m[tenant]
	if cur.Version != expected {
		return cur, ErrConflict
	}
	after := Versioned{Version: cur.Version + 1, Digest: digest(next), Setting: next}
	if record != nil {
		if err := record(cur, after); err != nil {
			return cur, err
		}
	}
	s.m[tenant] = after
	return after, nil
}
