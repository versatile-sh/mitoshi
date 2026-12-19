package store

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func richSample(job, seq int64, t time.Time) model.Sample {
	s := mkSample(job, seq, t)
	s.CPUUser, s.CPUSystem, s.Load1 = 41.5+float64(seq%7), 6.25, 3.5
	s.MemTotal, s.MemUsed, s.MemAvailable = 16<<30, 6<<30+uint64(seq)*4096, 10<<30
	s.Top = []model.Proc{{Name: "go", CPUPct: 50}, {Name: "node", CPUPct: 22.5}, {Name: "postgres", CPUPct: 4.25}}
	return s
}

func richBatch(job int64, from, to int, start time.Time) []model.Sample {
	var out []model.Sample
	for i := from; i < to; i++ {
		out = append(out, richSample(job, int64(i+1), start.Add(time.Duration(i)*2*time.Second)))
	}
	return out
}

func TestChunkRoundTripKeepsEverySample(t *testing.T) {
	t.Parallel()
	in := richBatch(7, 0, 50, time.Date(2090, 1, 1, 0, 0, 0, 0, time.UTC))
	payload, err := encodeChunk(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := decodeChunk(payload)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("round trip differs: %d in, %d out", len(in), len(out))
	}
	if _, err := decodeChunk(bytes.Repeat([]byte{1}, 40)); err == nil {
		t.Fatal("a corrupt payload decoded")
	}
}

func TestSealedChunkIsUnderFortyPercentOfTheJSON(t *testing.T) {
	t.Parallel()
	in := richBatch(7, 0, 240, time.Date(2090, 1, 1, 0, 0, 0, 0, time.UTC))
	payload, err := encodeChunk(in)
	if err != nil {
		t.Fatal(err)
	}
	raw := 0
	for _, s := range in {
		raw += len(mustJSON(t, s))
	}
	t.Logf("sealed chunk: %d samples, %d bytes of JSON, %d bytes gzipped (%.0f%%)", len(in), raw, len(payload), 100*float64(len(payload))/float64(raw))
	if float64(len(payload)) >= 0.4*float64(raw) {
		t.Fatalf("sealed %d bytes against %d bytes of JSON, want under 40%%", len(payload), raw)
	}
}

func TestMergeSamplesDeduplicatesByJobTimeAndSeqAndSorts(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2090, 1, 1, 0, 0, 0, 0, time.UTC)
	a := []model.Sample{mkSample(1, 2, t0.Add(2*time.Second)), mkSample(1, 1, t0)}
	b := []model.Sample{mkSample(1, 2, t0.Add(2*time.Second)), mkSample(1, 3, t0.Add(4*time.Second)), mkSample(2, 1, t0)}
	got := mergeSamples(a, b)
	if len(got) != 4 {
		t.Fatalf("merged %d samples, want 4: %+v", len(got), got)
	}
	for i := 1; i < len(got); i++ {
		if got[i].T.Before(got[i-1].T) {
			t.Fatalf("not sorted by time at %d", i)
		}
	}
}

func TestSealingKeepsReadsIdenticalAndIsIdempotent(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	owner := freshOwner()
	repo := owner + "/app"
	now := time.Date(2095, 3, 1, 9, 0, 0, 0, time.UTC)
	ref := mkRun(repo, 1, 1, now).RunRef
	must(t, p.PutSamples(ctx, ref, richBatch(1, 0, 150, now)))
	must(t, p.PutSamples(ctx, ref, richBatch(1, 100, 240, now)))
	must(t, p.PutSamples(ctx, ref, richBatch(2, 0, 10, now)))
	before, err := p.Samples(ctx, ref)
	must(t, err)
	if len(before[1]) != 240 || len(before[2]) != 10 {
		t.Fatalf("before sealing: %d and %d samples, want 240 and 10", len(before[1]), len(before[2]))
	}
	n, err := p.SealRun(ctx, ref)
	must(t, err)
	if n != 2 {
		t.Fatalf("sealed %d jobs, want 2", n)
	}
	after, err := p.Samples(ctx, ref)
	must(t, err)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("samples differ after sealing")
	}
	if hot, chunks := countRepo(t, p, owner, "samples", repo), countRepo(t, p, owner, "sample_chunks", repo); hot != 0 || chunks != 2 {
		t.Fatalf("hot rows %d, chunks %d; want 0 and 2", hot, chunks)
	}
	again, err := p.SealRun(ctx, ref)
	must(t, err)
	if again != 0 {
		t.Fatalf("sealing twice sealed %d jobs, want a no-op", again)
	}
	must(t, p.PutSamples(ctx, ref, []model.Sample{richSample(1, 5, now.Add(8*time.Second))}))
	dup, err := p.Samples(ctx, ref)
	must(t, err)
	if len(dup[1]) != 240 {
		t.Fatalf("a duplicated sample was returned %d times", len(dup[1])-239)
	}
	late := richSample(1, 241, now.Add(480*time.Second))
	must(t, p.PutSamples(ctx, ref, []model.Sample{late}))
	withLate, err := p.Samples(ctx, ref)
	must(t, err)
	if len(withLate[1]) != 241 || withLate[1][240].Seq != 241 {
		t.Fatalf("late batch: %d samples, last seq %d", len(withLate[1]), withLate[1][len(withLate[1])-1].Seq)
	}
	resealed, err := p.SealRun(ctx, ref)
	must(t, err)
	if resealed != 1 {
		t.Fatalf("re-sealed %d jobs, want 1", resealed)
	}
	final, err := p.Samples(ctx, ref)
	must(t, err)
	if !reflect.DeepEqual(withLate, final) {
		t.Fatal("samples differ after re-sealing")
	}
	if hot, chunks := countRepo(t, p, owner, "samples", repo), countRepo(t, p, owner, "sample_chunks", repo); hot != 0 || chunks != 2 {
		t.Fatalf("after re-sealing: hot rows %d, chunks %d; want 0 and 2", hot, chunks)
	}
}

func TestSealIdleSealsOnlyJobsQuietForTheWholeWindow(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	owner := freshOwner()
	repo := owner + "/app"
	now := time.Date(2095, 4, 1, 12, 0, 0, 0, time.UTC)
	ref := mkRun(repo, 2, 1, now).RunRef
	must(t, p.PutSamples(ctx, ref, richBatch(1, 0, 20, now.Add(-3*time.Hour))))
	must(t, p.PutSamples(ctx, ref, richBatch(2, 0, 20, now.Add(-10*time.Minute))))
	if _, err := p.SealIdle(WithTenant(ctx, owner), now, time.Hour); err != ErrNeedsMaintenanceScope {
		t.Fatalf("SealIdle in a tenant scope: %v", err)
	}
	n, err := p.SealIdle(ctx, now, time.Hour)
	must(t, err)
	if n < 1 {
		t.Fatalf("sealed %d jobs, want at least the idle one", n)
	}
	hot := 0
	must(t, p.withTenant(ctx, owner, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(DISTINCT job_id) FROM samples WHERE repo = $1", repo).Scan(&hot)
	}))
	if hot != 1 {
		t.Fatalf("%d jobs still hot, want only the recent one", hot)
	}
	all, err := p.Samples(ctx, ref)
	must(t, err)
	if len(all[1]) != 20 || len(all[2]) != 20 {
		t.Fatalf("reads after a partial seal: %d and %d samples", len(all[1]), len(all[2]))
	}
}

func TestSealedChunksAreDroppedByPartitionAndStayTenantIsolated(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	a, b := freshOwner(), freshOwner()
	now := time.Date(2096, 5, 1, 9, 0, 0, 0, time.UTC)
	refA := mkRun(a+"/app", 3, 1, now).RunRef
	must(t, p.PutSamples(ctx, refA, richBatch(1, 0, 30, now)))
	_, err := p.SealRun(ctx, refA)
	must(t, err)
	if got := countRepo(t, p, b, "sample_chunks", a+"/app"); got != 0 {
		t.Fatalf("tenant B sees %d chunks of tenant A", got)
	}
	if got := countRepo(t, p, a, "sample_chunks", a+"/app"); got != 1 {
		t.Fatalf("tenant A sees %d of its chunks, want 1", got)
	}
	dropped, err := p.MaintainSamples(ctx, now, now.Add(48*time.Hour))
	must(t, err)
	if dropped < 1 {
		t.Fatalf("retention dropped %d rows, want the sealed chunk", dropped)
	}
	got, err := p.Samples(ctx, refA)
	must(t, err)
	if len(got[1]) != 0 {
		t.Fatalf("%d samples survived retention", len(got[1]))
	}
}

func TestSealedBytesAreUnder40PercentOfTheHotRowBytes(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	owner := freshOwner()
	repo := owner + "/app"
	now := time.Date(2097, 6, 1, 9, 0, 0, 0, time.UTC)
	ref := mkRun(repo, 4, 1, now).RunRef
	must(t, p.PutSamples(ctx, ref, richBatch(1, 0, 240, now)))
	var hotBytes, sealedBytes int64
	must(t, p.withTenant(ctx, owner, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT sum(pg_column_size(s.*)) FROM samples s WHERE repo = $1", repo).Scan(&hotBytes)
	}))
	_, err := p.SealRun(ctx, ref)
	must(t, err)
	must(t, p.withTenant(ctx, owner, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT sum(length(payload)) FROM sample_chunks WHERE repo = $1", repo).Scan(&sealedBytes)
	}))
	t.Logf("samples size report: %d bytes as hot rows, %d bytes sealed (%.0f%%)", hotBytes, sealedBytes, 100*float64(sealedBytes)/float64(hotBytes))
	if float64(sealedBytes) >= 0.4*float64(hotBytes) {
		t.Fatalf("sealed %d bytes against %d bytes of rows, want under 40%%", sealedBytes, hotBytes)
	}
}

func mustJSON(t *testing.T, s model.Sample) []byte {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestJobLockKeyIsPerJob(t *testing.T) {
	t.Parallel()
	ref := model.RunRef{Provider: "github", Repo: "o/r", ID: 1, Attempt: 2}
	if jobLockKey(ref, 1) == jobLockKey(ref, 2) || !strings.HasPrefix(jobLockKey(ref, 1), sealLockNamespace) {
		t.Fatal("lock keys collide across jobs")
	}
}
