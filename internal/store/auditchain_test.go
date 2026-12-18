package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func seedAudit(t *testing.T, s model.Store, tenant string, n int, start time.Time) {
	t.Helper()
	ctx := WithTenant(context.Background(), tenant)
	for i := 0; i < n; i++ {
		detail := "allow rule=r reason=ok"
		if i%2 == 1 {
			detail = "deny rule=r reason=no"
		}
		must(t, s.Audit(ctx, model.AuditEntry{
			T: start.Add(time.Duration(i) * time.Hour), Actor: "ana", Action: "read_runs", Target: tenant + "/web", Detail: detail,
		}))
	}
}

func scanner(t *testing.T, s model.Store) AuditScanner {
	t.Helper()
	sc, ok := s.(AuditScanner)
	if !ok {
		t.Fatal("backend is not an AuditScanner")
	}
	return sc
}

func TestAuditChainVerifies(t *testing.T) {
	t.Parallel()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			s := b.open(t)
			defer func() { _ = s.Close() }()
			tenant := freshOwner()
			seedAudit(t, s, tenant, 5, base)
			st, err := VerifyAudit(context.Background(), scanner(t, s), tenant)
			if err != nil || !st.OK || st.Entries != 5 || st.Head == "" || st.Anchored {
				t.Fatalf("status = %+v err=%v", st, err)
			}
		})
	}
}

func TestAuditChainDetectsEditedMemoryRow(t *testing.T) {
	t.Parallel()
	s := mustOpen(t, "memory").(*memory)
	seedAudit(t, s, "acme", 4, base)
	s.audit[1].entry.Detail = "allow rule=forged reason=ok"
	st, err := VerifyAudit(context.Background(), s, "acme")
	if err != nil || st.OK || st.BrokenSeq != 2 || !strings.Contains(st.Reason, "hash") {
		t.Fatalf("status = %+v err=%v", st, err)
	}
}

func TestAuditChainDetectsDeletedMemoryRow(t *testing.T) {
	t.Parallel()
	s := mustOpen(t, "memory").(*memory)
	seedAudit(t, s, "acme", 4, base)
	s.audit = append(s.audit[:1], s.audit[2:]...)
	st, err := VerifyAudit(context.Background(), s, "acme")
	if err != nil || st.OK || st.BrokenSeq != 3 || !strings.Contains(st.Reason, "link") {
		t.Fatalf("status = %+v err=%v", st, err)
	}
}

func TestAuditChainDetectsEditedFileRow(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := mustOpen(t, "file:"+dir)
	seedAudit(t, s, "acme", 3, base)
	path := filepath.Join(dir, "audit.jsonl")
	raw, err := os.ReadFile(path)
	must(t, err)
	must(t, os.WriteFile(path, []byte(strings.Replace(string(raw), `"actor":"ana"`, `"actor":"eve"`, 1)), 0o600))
	st, err := VerifyAudit(context.Background(), scanner(t, s), "acme")
	if err != nil || st.OK || st.BrokenSeq != 1 {
		t.Fatalf("status = %+v err=%v", st, err)
	}
}

func TestAuditChainSurvivesFileReopen(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	first := mustOpen(t, "file:"+dir)
	seedAudit(t, first, "acme", 2, base)
	second := mustOpen(t, "file:"+dir)
	seedAudit(t, second, "acme", 2, base.Add(24*time.Hour))
	st, err := VerifyAudit(context.Background(), scanner(t, second), "acme")
	if err != nil || !st.OK || st.Entries != 4 {
		t.Fatalf("status = %+v err=%v", st, err)
	}
}

func TestPageAuditFiltersAndCursor(t *testing.T) {
	t.Parallel()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			s := b.open(t)
			defer func() { _ = s.Close() }()
			tenant := freshOwner()
			seedAudit(t, s, tenant, 6, base)
			sc := scanner(t, s)
			ctx := context.Background()
			rows, next, more, err := PageAudit(ctx, sc, tenant, AuditFilter{}, 0, true, 4)
			if err != nil || len(rows) != 4 || !more || !rows[0].T.After(rows[3].T) {
				t.Fatalf("first page = %d more=%v err=%v", len(rows), more, err)
			}
			rest, _, more, err := PageAudit(ctx, sc, tenant, AuditFilter{}, rows[3].Seq, true, 4)
			if err != nil || len(rest) != 2 || more || next != rows[3].Seq {
				t.Fatalf("second page = %d more=%v next=%d err=%v", len(rest), more, next, err)
			}
			denied, _, _, err := PageAudit(ctx, sc, tenant, AuditFilter{Decision: "deny"}, 0, false, 10)
			if err != nil || len(denied) != 3 {
				t.Fatalf("denied = %d err=%v", len(denied), err)
			}
			window, _, _, err := PageAudit(ctx, sc, tenant, AuditFilter{Since: base.Add(time.Hour), Until: base.Add(3 * time.Hour)}, 0, false, 10)
			if err != nil || len(window) != 2 {
				t.Fatalf("window = %d err=%v", len(window), err)
			}
			none, _, _, err := PageAudit(ctx, sc, tenant, AuditFilter{Actor: "nobody"}, 0, false, 10)
			if err != nil || len(none) != 0 {
				t.Fatalf("none = %d err=%v", len(none), err)
			}
		})
	}
}

func TestAuditFilterMatchesCaseInsensitively(t *testing.T) {
	t.Parallel()
	e := ChainedEntry{AuditEntry: model.AuditEntry{T: base, Actor: "Sub-1/Ana", Action: "read_runs", Target: "Acme/Web", Detail: "deny rule=x"}}
	if !(AuditFilter{Actor: "ana", Target: "acme/", Decision: "deny", Action: "read_runs"}).Match(e) {
		t.Fatal("expected a match")
	}
	if (AuditFilter{Action: "read"}).Match(e) {
		t.Fatal("action must match exactly")
	}
}

func TestPruneAuditBoundaryKeepsCutoffRow(t *testing.T) {
	t.Parallel()
	old := time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			s := b.open(t)
			defer func() { _ = s.Close() }()
			tenant := freshOwner()
			seedAudit(t, s, tenant, 4, old)
			pruner, ok := s.(AuditPruner)
			if !ok {
				t.Fatal("backend is not an AuditPruner")
			}
			n, err := pruner.PruneAudit(context.Background(), old.Add(2*time.Hour))
			if err != nil || n < 2 {
				t.Fatalf("pruned = %d err=%v", n, err)
			}
			rows, _, _, err := PageAudit(context.Background(), scanner(t, s), tenant, AuditFilter{}, 0, false, 10)
			if err != nil || len(rows) != 2 || !rows[0].T.Equal(old.Add(2*time.Hour)) {
				t.Fatalf("rows = %+v err=%v", rows, err)
			}
			st, err := VerifyAudit(context.Background(), scanner(t, s), tenant)
			if err != nil || !st.OK || !st.Anchored || st.Entries != 2 {
				t.Fatalf("status after prune = %+v err=%v", st, err)
			}
		})
	}
}

func TestRetentionSweepCountsEachKindAndSkipsDisabled(t *testing.T) {
	t.Parallel()
	s := mustOpen(t, "memory")
	seedAudit(t, s, "acme", 3, base)
	now := base.Add(10 * 24 * time.Hour)
	swept, err := Retention{Audit: 24 * time.Hour}.Sweep(context.Background(), s, now)
	if err != nil || swept.Audit != 3 || swept.Samples != 0 || swept.Runs != 0 {
		t.Fatalf("swept = %+v err=%v", swept, err)
	}
	seedAudit(t, s, "acme", 2, now)
	swept, err = Retention{}.Sweep(context.Background(), s, now.Add(1000*24*time.Hour))
	if err != nil || swept.Total() != 0 {
		t.Fatalf("disabled sweep = %+v err=%v", swept, err)
	}
}
