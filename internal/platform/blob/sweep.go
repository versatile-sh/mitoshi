package blob

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	// DefaultOrphanGrace is how old an unreferenced object must be before the sweeper deletes it.
	DefaultOrphanGrace = 24 * time.Hour
	sweepBatch         = 200
)

// Ref is the database record of one stored object; ExpiresAt is zero for an object that never expires.
type Ref struct {
	Tenant    string
	Key       string
	SHA256    string
	Kind      string
	Size      int64
	ExpiresAt time.Time
}

// Refs is the sweeper's view of the reference table: what is referenced, which references expired and the removal of a reference.
type Refs interface {
	Referenced(ctx context.Context, keys []string) (map[string]bool, error)
	ClaimExpired(ctx context.Context, now time.Time, limit int) ([]Ref, error)
	DeleteRef(ctx context.Context, tenant, key string) error
}

// Swept counts the objects one sweep removed.
type Swept struct {
	Expired int `json:"expired"`
	Orphans int `json:"orphans"`
}

// Sweeper removes objects past their expiry and objects no reference points at that are older than Grace.
type Sweeper struct {
	Store Store
	Refs  Refs
	Grace time.Duration
	Now   func() time.Time
}

func (s *Sweeper) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Sweeper) grace() time.Duration {
	if s.Grace <= 0 {
		return DefaultOrphanGrace
	}
	return s.Grace
}

// Sweep deletes expired objects, then orphans, and stops at the first store or database error; a re-run continues where it stopped.
func (s *Sweeper) Sweep(ctx context.Context) (Swept, error) {
	var out Swept
	if err := s.expired(ctx, &out); err != nil {
		return out, err
	}
	if err := s.orphans(ctx, &out); err != nil {
		return out, err
	}
	return out, nil
}

func (s *Sweeper) expired(ctx context.Context, out *Swept) error {
	for {
		refs, err := s.Refs.ClaimExpired(ctx, s.now(), sweepBatch)
		if err != nil {
			return fmt.Errorf("blob sweep: claim expired: %w", err)
		}
		if len(refs) == 0 {
			return nil
		}
		for _, r := range refs {
			if err := s.Store.Delete(ctx, r.Key); err != nil {
				return fmt.Errorf("blob sweep: delete %s: %w", r.Key, err)
			}
			if err := s.Refs.DeleteRef(ctx, r.Tenant, r.Key); err != nil {
				return fmt.Errorf("blob sweep: drop reference: %w", err)
			}
			out.Expired++
		}
	}
}

func (s *Sweeper) orphans(ctx context.Context, out *Swept) error {
	cutoff := s.now().Add(-s.grace())
	var batch []Info
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		keys := make([]string, len(batch))
		for i, b := range batch {
			keys[i] = b.Key
		}
		have, err := s.Refs.Referenced(ctx, keys)
		if err != nil {
			return fmt.Errorf("blob sweep: lookup references: %w", err)
		}
		for _, b := range batch {
			if have[b.Key] {
				continue
			}
			if err := s.Store.Delete(ctx, b.Key); err != nil {
				return fmt.Errorf("blob sweep: delete %s: %w", b.Key, err)
			}
			out.Orphans++
		}
		batch = batch[:0]
		return nil
	}
	for info, err := range s.Store.List(ctx, RootPrefix) {
		if err != nil {
			if errors.Is(err, ctx.Err()) {
				return err
			}
			return fmt.Errorf("blob sweep: list: %w", err)
		}
		if _, ok := TenantOf(info.Key); !ok || !info.ModTime.Before(cutoff) {
			continue
		}
		batch = append(batch, info)
		if len(batch) >= sweepBatch {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	return flush()
}
