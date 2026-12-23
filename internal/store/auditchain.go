package store

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"slices"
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
	Prev      string `json:"prev"`
	Hash      string `json:"hash"`
	ActorRef  string `json:"actor_ref,omitempty"`
	Redacted  bool   `json:"redacted,omitempty"`
	ActorSalt []byte `json:"-"`
}

func (e ChainedEntry) hashed() model.AuditEntry {
	a := e.AuditEntry
	if e.ActorRef != "" && !e.Redacted {
		a.Actor = "ref:" + e.ActorRef
	}
	return a
}

func (e ChainedEntry) actorBound() (string, bool) {
	switch {
	case e.Redacted && e.Actor != ErasedActor(e.ActorRef):
		return "redacted row still carries an actor", false
	case e.Redacted || e.ActorRef == "":
		return "", true
	case e.ActorSalt != nil && ActorRef(e.ActorSalt, e.Actor) != e.ActorRef:
		return "actor does not match its reference", false
	case e.ActorSalt == nil && e.Actor != ErasedActor(e.ActorRef):
		return "actor reference has no salt and the actor is not erased", false
	}
	return "", true
}

// AuditScanner reads one tenant's chained rows in sequence order, from after (exclusive; 0 starts at the end of the walk).
type AuditScanner interface {
	ScanAudit(ctx context.Context, tenant string, after int64, desc bool, limit int) ([]ChainedEntry, error)
}

// AuditPruner removes audit rows recorded before a cutoff; the chain of what remains stays verifiable from its first row.
type AuditPruner interface {
	PruneAudit(ctx context.Context, before time.Time) (int, error)
}

// AuditHead is the newest row of a tenant chain as recorded outside the audit table, which the application role cannot rewrite.
// PrunedSeq is the highest sequence removed by retention.
type AuditHead struct {
	Seq       int64
	Hash      string
	PrunedSeq int64
}

// AuditHeadReader exposes the external anchor of a tenant chain; a backend without one cannot detect tail truncation.
type AuditHeadReader interface {
	AuditHead(ctx context.Context, tenant string) (AuditHead, bool, error)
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
	// Actors also fit an Actor filter, each by its whole name.
	Actors []string
}

// Match reports whether e satisfies every set field of f; Until is exclusive.
func (f AuditFilter) Match(e ChainedEntry) bool {
	if f.Action != "" && e.Action != f.Action {
		return false
	}
	if f.Decision != "" && AuditDecision(e.Detail) != f.Decision {
		return false
	}
	if f.Actor != "" && !strings.Contains(strings.ToLower(e.Actor), strings.ToLower(f.Actor)) && !slices.Contains(f.Actors, e.Actor) {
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
	if limit <= 0 {
		limit = defaultListLimit
	}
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
	Redacted  int    `json:"redacted,omitempty"`
	Anchored  bool   `json:"anchored"`
	BrokenSeq int64  `json:"broken_seq,omitempty"`
	Reason    string `json:"reason,omitempty"`
	Head      string `json:"head,omitempty"`
}

// VerifyAudit walks the whole chain of tenant and reports the first row whose hash or link does not hold.
// Rows before the first hashed row are legacy; Anchored means older rows were pruned before the first hashed row.
// Rows erased from a legacy actor are redacted: their link is checked but their own hash can no longer be recomputed.
func VerifyAudit(ctx context.Context, sc AuditScanner, tenant string) (ChainStatus, error) {
	st := ChainStatus{Tenant: tenant, OK: true}
	var after int64
	prev, started := "", false
	var lastSeq int64
	var lastHash string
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
			after, lastSeq, lastHash = e.Seq, e.Seq, e.Hash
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
			if reason, ok := e.actorBound(); !ok {
				return fail(e.Seq, reason)
			}
			if e.Redacted {
				st.Redacted++
			} else if ChainHash(e.Prev, tenant, e.hashed()) != e.Hash {
				return fail(e.Seq, "row does not match its hash")
			}
			prev, st.Head = e.Hash, e.Hash
		}
		if len(batch) < auditBatch {
			return checkAnchor(ctx, sc, tenant, st, lastSeq, lastHash)
		}
	}
}

func checkAnchor(ctx context.Context, sc AuditScanner, tenant string, st ChainStatus, lastSeq int64, lastHash string) (ChainStatus, error) {
	hr, ok := sc.(AuditHeadReader)
	if !ok {
		return st, nil
	}
	head, found, err := hr.AuditHead(ctx, tenant)
	if err != nil {
		return ChainStatus{}, err
	}
	if !found {
		return st, nil
	}
	reason := ""
	switch {
	case st.Entries == 0 && head.PrunedSeq < head.Seq:
		reason = "chain is empty but the anchored head is not pruned"
	case st.Entries > 0 && lastSeq < head.Seq:
		reason = "chain ends before the anchored head: tail truncated"
	case st.Entries > 0 && lastSeq > head.Seq:
		reason = "chain extends past the anchored head"
	case st.Entries > 0 && lastHash != head.Hash:
		reason = "chain head does not match the anchored head"
	}
	if reason != "" {
		st.OK, st.BrokenSeq, st.Reason = false, lastSeq, reason
	}
	return st, nil
}
