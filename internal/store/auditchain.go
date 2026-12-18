package store

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	auditBatch   = 2000
	auditScanCap = 100000
)

// ChainedEntry is an audit row with its tenant chain position: Prev is the hash of the tenant's previous row.
type ChainedEntry struct {
	Seq    int64  `json:"seq"`
	Tenant string `json:"tenant"`
	model.AuditEntry
	Prev string `json:"prev"`
	Hash string `json:"hash"`
}

// AuditScanner reads one tenant's chained rows in sequence order, from after (exclusive; 0 starts at the end of the walk).
type AuditScanner interface {
	ScanAudit(ctx context.Context, tenant string, after int64, desc bool, limit int) ([]ChainedEntry, error)
}

// AuditPruner removes audit rows recorded before a cutoff; the chain of what remains stays verifiable from its first row.
type AuditPruner interface {
	PruneAudit(ctx context.Context, before time.Time) (int, error)
}

// ChainHash is the SHA-256 of prev and the tenant and fields of e, each length-prefixed so no two inputs collide.
func ChainHash(prev, tenant string, e model.AuditEntry) string {
	h := sha256.New()
	for _, part := range []string{prev, tenant, strconv.FormatInt(e.T.UnixMicro(), 10), e.Actor, e.Action, e.Target, e.Detail} {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(part)))
		h.Write(n[:])
		h.Write([]byte(part))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func normalizeAudit(e model.AuditEntry) model.AuditEntry {
	e.T = e.T.UTC().Truncate(time.Microsecond)
	return e
}

// AuditDecision returns "allow" or "deny" for an entry written by a policy decision, and "" for any other entry.
func AuditDecision(detail string) string {
	switch {
	case strings.HasPrefix(detail, "allow "):
		return "allow"
	case strings.HasPrefix(detail, "deny "):
		return "deny"
	}
	return ""
}

// AuditFilter narrows audit rows; empty fields match anything. Actor and Target match as case-insensitive substrings.
type AuditFilter struct {
	Actor    string
	Action   string
	Decision string
	Target   string
	Since    time.Time
	Until    time.Time
}

// Match reports whether e satisfies every set field of f; Until is exclusive.
func (f AuditFilter) Match(e ChainedEntry) bool {
	if f.Action != "" && e.Action != f.Action {
		return false
	}
	if f.Decision != "" && AuditDecision(e.Detail) != f.Decision {
		return false
	}
	if f.Actor != "" && !strings.Contains(strings.ToLower(e.Actor), strings.ToLower(f.Actor)) {
		return false
	}
	if f.Target != "" && !strings.Contains(strings.ToLower(e.Target), strings.ToLower(f.Target)) {
		return false
	}
	if !f.Since.IsZero() && e.T.Before(f.Since) {
		return false
	}
	return f.Until.IsZero() || e.T.Before(f.Until)
}

// PageAudit returns up to limit rows of one tenant that match f, resuming after position cursor.
// Next is the position to resume from and More reports that rows remain.
func PageAudit(ctx context.Context, sc AuditScanner, tenant string, f AuditFilter, cursor int64, desc bool, limit int) (rows []ChainedEntry, next int64, more bool, err error) {
	next = cursor
	scanned := 0
	for {
		batch, err := sc.ScanAudit(ctx, tenant, next, desc, auditBatch)
		if err != nil {
			return nil, cursor, false, err
		}
		for _, e := range batch {
			scanned++
			if f.Match(e) {
				if len(rows) == limit {
					return rows, next, true, nil
				}
				rows = append(rows, e)
			}
			next = e.Seq
		}
		if len(batch) < auditBatch {
			return rows, next, false, nil
		}
		if scanned >= auditScanCap {
			return rows, next, true, nil
		}
	}
}

// ChainStatus is the verdict of VerifyAudit for one tenant.
type ChainStatus struct {
	Tenant    string `json:"tenant"`
	OK        bool   `json:"ok"`
	Entries   int    `json:"entries"`
	Legacy    int    `json:"legacy"`
	Anchored  bool   `json:"anchored"`
	BrokenSeq int64  `json:"broken_seq,omitempty"`
	Reason    string `json:"reason,omitempty"`
	Head      string `json:"head,omitempty"`
}

// VerifyAudit walks the whole chain of tenant and reports the first row whose hash or link does not hold.
// Rows before the first hashed row are legacy; Anchored means older rows were pruned before the first hashed row.
func VerifyAudit(ctx context.Context, sc AuditScanner, tenant string) (ChainStatus, error) {
	st := ChainStatus{Tenant: tenant, OK: true}
	var after int64
	prev, started := "", false
	fail := func(seq int64, reason string) (ChainStatus, error) {
		st.OK, st.BrokenSeq, st.Reason = false, seq, reason
		return st, nil
	}
	for {
		batch, err := sc.ScanAudit(ctx, tenant, after, false, auditBatch)
		if err != nil {
			return ChainStatus{}, err
		}
		for _, e := range batch {
			after = e.Seq
			st.Entries++
			if e.Hash == "" {
				if started {
					return fail(e.Seq, "unchained row after the chain start")
				}
				st.Legacy++
				continue
			}
			if !started {
				started, st.Anchored = true, e.Prev != ""
			} else if e.Prev != prev {
				return fail(e.Seq, "link to the previous row is broken")
			}
			if ChainHash(e.Prev, tenant, e.AuditEntry) != e.Hash {
				return fail(e.Seq, "row does not match its hash")
			}
			prev, st.Head = e.Hash, e.Hash
		}
		if len(batch) < auditBatch {
			return st, nil
		}
	}
}
