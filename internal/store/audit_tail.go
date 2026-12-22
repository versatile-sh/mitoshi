package store

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"
)

// AuditBacklogCap is the most rows that a backlog counts; a longer one reads as the cap.
const AuditBacklogCap = 10000

const maxAuditMarks = 4 << 20

// AuditMark is where a stream of the audit log stands in one tenant chain: the last row that the other side took.
type AuditMark struct {
	Seq  int64     `json:"seq"`
	Hash string    `json:"hash"`
	At   time.Time `json:"at"`
	Note string    `json:"note,omitempty"`
}

// AuditBacklog is what follows a position of a chain: how many rows, up to AuditBacklogCap, and the time of the first.
type AuditBacklog struct {
	Rows   int
	Oldest time.Time
}

// AuditTail is what a stream of the audit log needs of a store: the end of every chain, the rows, and a mark per stream and tenant.
// MarkAudit replaces the mark only while its sequence is still was, so that of two writers one learns that it is late.
type AuditTail interface {
	AuditScanner
	AuditHeads(ctx context.Context) (map[string]AuditHead, error)
	AuditBacklog(ctx context.Context, tenant string, after int64) (AuditBacklog, error)
	AuditMarks(ctx context.Context, stream string) (map[string]AuditMark, error)
	MarkAudit(ctx context.Context, stream, tenant string, was int64, m AuditMark) (bool, error)
}

type markBook map[string]map[string]AuditMark

func (b markBook) set(stream, tenant string, was int64, m AuditMark) bool {
	if old, ok := b[stream][tenant]; ok && old.Seq != was {
		return false
	}
	if b[stream] == nil {
		b[stream] = map[string]AuditMark{}
	}
	b[stream][tenant] = m
	return true
}

func headsOf(heads map[string]auditHead) map[string]AuditHead {
	out := make(map[string]AuditHead, len(heads))
	for tenant, h := range heads {
		if h.hash != "" {
			out[tenant] = AuditHead{Seq: h.seq, Hash: h.hash}
		}
	}
	return out
}

func backlogOf(rows []ChainedEntry) AuditBacklog {
	if len(rows) == 0 {
		return AuditBacklog{}
	}
	return AuditBacklog{Rows: len(rows), Oldest: rows[0].T}
}

func (m *memory) AuditHeads(ctx context.Context) (map[string]AuditHead, error) {
	if err := requireMaintenance(ctx); err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return headsOf(m.heads), nil
}

func (m *memory) AuditBacklog(ctx context.Context, tenant string, after int64) (AuditBacklog, error) {
	rows, err := m.ScanAudit(ctx, tenant, after, false, AuditBacklogCap)
	return backlogOf(rows), err
}

func (m *memory) AuditMarks(_ context.Context, stream string) (map[string]AuditMark, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return maps.Clone(m.marks[stream]), nil
}

func (m *memory) MarkAudit(_ context.Context, stream, tenant string, was int64, mark AuditMark) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.marks == nil {
		m.marks = markBook{}
	}
	return m.marks.set(stream, tenant, was, mark), nil
}

func (f *fileStore) AuditHeads(ctx context.Context) (map[string]AuditHead, error) {
	if err := requireMaintenance(ctx); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.heads == nil {
		heads, err := loadAuditHeads(filepath.Join(f.dir, "audit.jsonl"))
		if err != nil {
			return nil, err
		}
		f.heads = heads
	}
	return headsOf(f.heads), nil
}

func (f *fileStore) AuditBacklog(ctx context.Context, tenant string, after int64) (AuditBacklog, error) {
	rows, err := f.ScanAudit(ctx, tenant, after, false, AuditBacklogCap)
	return backlogOf(rows), err
}

func (f *fileStore) loadMarks() (markBook, error) {
	fh, err := os.Open(filepath.Join(f.dir, "audit-marks.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return markBook{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = fh.Close() }()
	b, err := io.ReadAll(io.LimitReader(fh, maxAuditMarks))
	if err != nil {
		return nil, err
	}
	book := markBook{}
	if err := json.Unmarshal(b, &book); err != nil {
		return nil, errors.New("audit-marks.json is not readable; remove it to send the audit log again from its start")
	}
	return book, nil
}

func (f *fileStore) AuditMarks(_ context.Context, stream string) (map[string]AuditMark, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	book, err := f.loadMarks()
	return book[stream], err
}

func (f *fileStore) MarkAudit(_ context.Context, stream, tenant string, was int64, m AuditMark) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	book, err := f.loadMarks()
	if err != nil || !book.set(stream, tenant, was, m) {
		return false, err
	}
	b, err := json.Marshal(book)
	if err != nil {
		return false, err
	}
	return true, writeAtomic(filepath.Join(f.dir, "audit-marks.json"), [][]byte{b})
}

func (p *postgres) AuditHeads(ctx context.Context) (map[string]AuditHead, error) {
	if err := requireMaintenance(ctx); err != nil {
		return nil, err
	}
	rows, err := p.pool.Query(ctx, "SELECT tenant, seq, hash, pruned_seq FROM audit_tails()")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]AuditHead{}
	for rows.Next() {
		var tenant string
		var h AuditHead
		if err := rows.Scan(&tenant, &h.Seq, &h.Hash, &h.PrunedSeq); err != nil {
			return nil, err
		}
		out[tenant] = h
	}
	return out, rows.Err()
}

func (p *postgres) AuditBacklog(ctx context.Context, tenant string, after int64) (AuditBacklog, error) {
	if err := guardTenant(ctx, tenant); err != nil {
		return AuditBacklog{}, err
	}
	var b AuditBacklog
	var oldest *time.Time
	err := p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*), min(t) FROM (SELECT t FROM audit WHERE tenant = $1 AND id > $2 ORDER BY id LIMIT $3) late`,
			tenant, after, AuditBacklogCap).Scan(&b.Rows, &oldest)
	})
	if oldest != nil {
		b.Oldest = oldest.UTC()
	}
	return b, err
}

func (p *postgres) AuditMarks(ctx context.Context, stream string) (map[string]AuditMark, error) {
	out := map[string]AuditMark{}
	err := p.withTenant(ctx, systemTenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT tenant, seq, hash, at, note FROM audit_marks WHERE stream = $1", stream)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var tenant string
			var m AuditMark
			if err := rows.Scan(&tenant, &m.Seq, &m.Hash, &m.At, &m.Note); err != nil {
				return err
			}
			m.At = m.At.UTC()
			out[tenant] = m
		}
		return rows.Err()
	})
	return out, err
}

func (p *postgres) MarkAudit(ctx context.Context, stream, tenant string, was int64, m AuditMark) (bool, error) {
	kept := false
	err := p.withTenant(ctx, systemTenant, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO audit_marks (stream, tenant, seq, hash, at, note) VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (stream, tenant) DO UPDATE SET seq = EXCLUDED.seq, hash = EXCLUDED.hash, at = EXCLUDED.at, note = EXCLUDED.note
			WHERE audit_marks.seq = $7`, stream, tenant, m.Seq, m.Hash, m.At, m.Note, was)
		kept = err == nil && tag.RowsAffected() == 1
		return err
	})
	return kept, err
}
