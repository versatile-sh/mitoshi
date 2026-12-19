package logs

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/blob"
	"github.com/versatile-sh/mitoshi/internal/platform/blob/file"
)

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func failedJob() (model.Run, model.Job) {
	end := t0.Add(time.Minute)
	run := model.Run{RunRef: model.RunRef{Provider: "github", Repo: "Acme/web", ID: 7, Attempt: 1}, Workflow: "ci", CreatedAt: t0}
	job := model.Job{
		ID: 70, Name: "test", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, CompletedAt: &end,
		Steps: []model.Step{
			{Number: 1, Name: "Set up job", Conclusion: model.ConclusionSuccess},
			{Number: 2, Name: "Run tests", Conclusion: model.ConclusionFailure},
		},
	}
	return run, job
}

const sampleLog = "2026-12-01T10:00:01.0000000Z ##[group]Run setup\n" +
	"2026-12-01T10:00:01.5000000Z ##[endgroup]\n" +
	"2026-12-01T10:00:02.0000000Z installing\n" +
	"2026-12-01T10:00:03.0000000Z ##[group]Run go test ./...\n" +
	"2026-12-01T10:00:03.5000000Z ##[endgroup]\n" +
	"2026-12-01T10:00:04.0000000Z compiling\n" +
	"2026-12-01T10:00:05.0000000Z --- FAIL: TestThing (0.01s)\n" +
	"2026-12-01T10:00:06.0000000Z warning: flaky network\n" +
	"2026-12-01T10:00:07.0000000Z ##[error]Process completed with exit code 1.\n"

func TestParseMode(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]Mode{"": ModeFailed, "failed": ModeFailed, "all": ModeAll, "off": ModeOff} {
		if got, err := ParseMode(in); err != nil || got != want {
			t.Errorf("ParseMode(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := ParseMode("some"); err == nil {
		t.Error("accepted an unknown mode")
	}
}

func TestModeWants(t *testing.T) {
	t.Parallel()
	_, failed := failedJob()
	passed, running := failed, failed
	passed.Conclusion = model.ConclusionSuccess
	running.Status = model.StatusInProgress
	cases := []struct {
		mode Mode
		job  model.Job
		want bool
	}{
		{ModeFailed, failed, true}, {ModeFailed, passed, false}, {ModeFailed, running, false},
		{ModeAll, passed, true}, {ModeAll, running, false}, {ModeOff, failed, false},
	}
	for _, c := range cases {
		if got := c.mode.Wants(c.job); got != c.want {
			t.Errorf("%s wants %s/%s = %v, want %v", c.mode, c.job.Status, c.job.Conclusion, got, c.want)
		}
	}
}

func TestCutFailedKeepsStepNamesErrorLinesAndTheFailureBlockOnly(t *testing.T) {
	t.Parallel()
	run, job := failedJob()
	lines := Cut(run, job, model.JobLog{Text: sampleLog}, ModeFailed)
	var texts []string
	for i, l := range lines {
		texts = append(texts, l.Text)
		if l.Seq != i {
			t.Errorf("line %d has seq %d", i, l.Seq)
		}
	}
	joined := strings.Join(texts, "\n")
	for _, want := range []string{"--- FAIL: TestThing", "warning: flaky network", "##[error]Process completed", "compiling"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %v", want, texts)
		}
	}
	for _, unwanted := range []string{"installing"} {
		if strings.Contains(joined, unwanted) {
			t.Errorf("failed mode kept the plain line %q", unwanted)
		}
	}
	for _, l := range lines {
		if l.Text == "--- FAIL: TestThing (0.01s)" && (l.Level != model.LevelError || !l.T.Equal(t0.Add(5*time.Second))) {
			t.Errorf("error line = %+v", l)
		}
	}
}

func TestCutAllKeepsEveryLineAndOffKeepsNone(t *testing.T) {
	t.Parallel()
	run, job := failedJob()
	all := Cut(run, job, model.JobLog{Text: sampleLog}, ModeAll)
	joined := ""
	for _, l := range all {
		joined += l.Text + "\n"
	}
	for _, want := range []string{"installing", "compiling", "--- FAIL: TestThing"} {
		if !strings.Contains(joined, want) {
			t.Errorf("all mode lost %q", want)
		}
	}
	if got := Cut(run, job, model.JobLog{Text: sampleLog}, ModeOff); got != nil {
		t.Errorf("off mode cut %d lines", len(got))
	}
}

func TestCutClipsLongLinesAndCapsTheCountKeepingErrors(t *testing.T) {
	t.Parallel()
	run, job := failedJob()
	var b strings.Builder
	b.WriteString("##[group]Run go test ./...\n")
	b.WriteString(strings.Repeat("é", maxLineBytes) + "\n")
	for i := 0; i < maxIndexedLines+50; i++ {
		b.WriteString("plain line\n")
	}
	b.WriteString("##[error]late failure\n")
	lines := Cut(run, job, model.JobLog{Text: b.String()}, ModeAll)
	if len(lines) != maxIndexedLines {
		t.Fatalf("kept %d lines, want %d", len(lines), maxIndexedLines)
	}
	foundErr := false
	for _, l := range lines {
		if len(l.Text) > maxLineBytes {
			t.Fatalf("line of %d bytes", len(l.Text))
		}
		if !strings.Contains(l.Text, "�") && strings.ToValidUTF8(l.Text, "") != l.Text {
			t.Fatal("clipping cut a rune in half")
		}
		if l.Text == "##[error]late failure" {
			foundErr = true
		}
	}
	if !foundErr {
		t.Error("the cap dropped an error line")
	}
}

type fakeIndex struct {
	mu   sync.Mutex
	recs map[int64]Record
	puts []Put
}

func (f *fakeIndex) PutJobLog(_ context.Context, p Put) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.recs[p.JobID]; ok {
		return false, nil
	}
	f.recs[p.JobID] = Record{Ref: p.Ref, JobID: p.JobID, BlobKey: p.Blob.Key, Size: p.Blob.Size, SkippedLines: p.SkippedLines, Truncated: p.Truncated, Indexed: p.Indexed}
	f.puts = append(f.puts, p)
	return true, nil
}

func (f *fakeIndex) JobLog(_ context.Context, _ model.RunRef, jobID int64) (Record, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.recs[jobID]
	return r, ok, nil
}

func (f *fakeIndex) IndexedJobs(context.Context, string, []string, []int64) (map[JobKey]bool, error) {
	return nil, nil
}

func (f *fakeIndex) SearchLogs(context.Context, Query, func(model.LogLine) bool) error { return nil }

func newService(t *testing.T, mode Mode) (*Service, *fakeIndex, blob.Store) {
	t.Helper()
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	idx := &fakeIndex{recs: map[int64]Record{}}
	now := t0
	return &Service{Blobs: store, Index: idx, Mode: mode, Retention: 7 * 24 * time.Hour, Now: func() time.Time { return now }}, idx, store
}

func TestIngestStoresAFailedJobOnceAndReadsItBack(t *testing.T) {
	t.Parallel()
	svc, idx, store := newService(t, ModeFailed)
	run, job := failedJob()
	jl := model.JobLog{Text: sampleLog, SkippedLines: 3, Truncated: true}
	ctx := context.Background()
	stored, err := svc.Ingest(ctx, run, job, jl)
	if err != nil || !stored {
		t.Fatalf("Ingest = %v, %v", stored, err)
	}
	again, err := svc.Ingest(ctx, run, job, jl)
	if err != nil || again {
		t.Fatalf("second Ingest = %v, %v; want a no-op", again, err)
	}
	if len(idx.puts) != 1 {
		t.Fatalf("index received %d writes", len(idx.puts))
	}
	p := idx.puts[0]
	if !strings.HasPrefix(p.Blob.Key, "t/acme/logs/") || p.Blob.Tenant != "acme" || p.Blob.Kind != Kind {
		t.Fatalf("blob ref = %+v", p.Blob)
	}
	if want := t0.Add(7 * 24 * time.Hour); !p.Blob.ExpiresAt.Equal(want) {
		t.Fatalf("expires at %v, want %v", p.Blob.ExpiresAt, want)
	}
	if !p.Indexed || len(p.Lines) == 0 || p.SkippedLines != 3 || !p.Truncated {
		t.Fatalf("put = %+v", p)
	}
	if _, err := store.Head(ctx, p.Blob.Key); err != nil {
		t.Fatalf("object missing: %v", err)
	}
	got, ok, err := svc.Read(ctx, run.RunRef, job.ID)
	if err != nil || !ok || got.Text != sampleLog || got.SkippedLines != 3 || !got.Truncated {
		t.Fatalf("Read = %+v, %v, %v", got, ok, err)
	}
}

func TestIngestIgnoresJobsTheModeDoesNotWant(t *testing.T) {
	t.Parallel()
	svc, idx, _ := newService(t, ModeFailed)
	run, job := failedJob()
	job.Conclusion = model.ConclusionSuccess
	if stored, err := svc.Ingest(context.Background(), run, job, model.JobLog{Text: sampleLog}); err != nil || stored {
		t.Fatalf("Ingest = %v, %v", stored, err)
	}
	if len(idx.puts) != 0 {
		t.Fatal("a passing job was stored under the failed mode")
	}
}

func TestReadFallsBackWhenTheObjectIsGone(t *testing.T) {
	t.Parallel()
	svc, _, store := newService(t, ModeAll)
	run, job := failedJob()
	ctx := context.Background()
	if _, err := svc.Ingest(ctx, run, job, model.JobLog{Text: sampleLog}); err != nil {
		t.Fatal(err)
	}
	rec, _, _ := svc.Index.JobLog(ctx, run.RunRef, job.ID)
	if err := store.Delete(ctx, rec.BlobKey); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := svc.Read(ctx, run.RunRef, job.ID); ok || err != nil {
		t.Fatalf("Read = %v, %v; want a quiet miss", ok, err)
	}
	if _, ok, err := svc.Read(ctx, run.RunRef, 999); ok || err != nil {
		t.Fatalf("Read of an unknown job = %v, %v", ok, err)
	}
}

func TestStoredObjectIsGzipOfTheLogAndKeyedByItsHash(t *testing.T) {
	t.Parallel()
	svc, idx, store := newService(t, ModeAll)
	run, job := failedJob()
	ctx := context.Background()
	if _, err := svc.Ingest(ctx, run, job, model.JobLog{Text: sampleLog}); err != nil {
		t.Fatal(err)
	}
	p := idx.puts[0]
	rc, _, err := store.Get(ctx, p.Blob.Key, blob.Range{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	raw, _ := io.ReadAll(rc)
	if !strings.HasSuffix(p.Blob.Key, p.Blob.SHA256) || int64(len(raw)) != p.Blob.Size {
		t.Fatalf("key %s sha %s size %d/%d", p.Blob.Key, p.Blob.SHA256, p.Blob.Size, len(raw))
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	text, _ := io.ReadAll(zr)
	if string(text) != sampleLog {
		t.Fatal("the stored object is not the log")
	}
}

func TestIngestRejectsARepositoryWithoutAnOwner(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService(t, ModeAll)
	run, job := failedJob()
	run.Repo = "noslash"
	if _, err := svc.Ingest(context.Background(), run, job, model.JobLog{}); err == nil {
		t.Fatal("Ingest accepted a repository with no owner")
	}
}

type errBlobs struct{ blob.Store }

func (errBlobs) Put(context.Context, string, io.Reader, blob.PutOptions) (blob.Info, error) {
	return blob.Info{}, errors.New("store down")
}

func TestIngestWritesNoIndexRowWhenTheBlobPutFails(t *testing.T) {
	t.Parallel()
	svc, idx, store := newService(t, ModeAll)
	svc.Blobs = errBlobs{store}
	run, job := failedJob()
	if _, err := svc.Ingest(context.Background(), run, job, model.JobLog{Text: sampleLog}); err == nil {
		t.Fatal("expected an error")
	}
	if len(idx.puts) != 0 {
		t.Fatal("the job was recorded although its object was not written")
	}
}
