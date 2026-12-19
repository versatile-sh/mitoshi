package logs

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/blob"
)

const (
	// Kind is the blob kind and key segment of stored job logs.
	Kind          = "logs"
	maxStoredText = 64 << 20
)

// Service stores job logs in the blob store, records them in the index and reads them back.
type Service struct {
	Blobs     blob.Store
	Index     Index
	Mode      Mode
	Retention time.Duration
	Now       func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Indexing reports whether stored jobs also feed the line index.
func (s *Service) Indexing() bool { return s.Mode != ModeOff }

// TenantOf returns the tenant of a repository, its lower-cased owner.
func TenantOf(repo string) (string, error) {
	owner, _, ok := strings.Cut(repo, "/")
	if !ok || owner == "" {
		return "", fmt.Errorf("logs: invalid repository %q", repo)
	}
	return strings.ToLower(owner), nil
}

func gzipText(text string) ([]byte, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := io.WriteString(zw, text); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Ingest stores the log of one completed job once: the gzipped text goes to the blob store, then one transaction records the reference, the job and its lines. It reports whether it stored anything; a job already stored is left alone.
func (s *Service) Ingest(ctx context.Context, run model.Run, job model.Job, jl model.JobLog) (bool, error) {
	if !s.Mode.Wants(job) {
		return false, nil
	}
	tenant, err := TenantOf(run.Repo)
	if err != nil {
		return false, err
	}
	ref := run.RunRef
	if _, ok, err := s.Index.JobLog(ctx, ref, job.ID); err != nil || ok {
		return false, err
	}
	gz, err := gzipText(jl.Text)
	if err != nil {
		return false, err
	}
	sum := sha256.Sum256(gz)
	key, err := blob.KeyFor(tenant, Kind, sum)
	if err != nil {
		return false, err
	}
	if _, err := s.Blobs.Put(ctx, key, bytes.NewReader(gz), blob.PutOptions{ContentType: "application/gzip"}); err != nil {
		return false, fmt.Errorf("logs: store blob: %w", err)
	}
	b := blob.Ref{Tenant: tenant, Key: key, SHA256: fmt.Sprintf("%x", sum), Kind: Kind, Size: int64(len(gz))}
	if s.Retention > 0 {
		b.ExpiresAt = s.now().Add(s.Retention)
	}
	lines := Cut(run, job, jl, s.Mode)
	return s.Index.PutJobLog(ctx, Put{
		Ref: ref, Workflow: run.Workflow, JobID: job.ID, Job: job.Name, Blob: b,
		SkippedLines: jl.SkippedLines, Truncated: jl.Truncated, Lines: lines, Indexed: s.Indexing(),
	})
}

// Read returns the stored log of a job; false means none is stored, or the object is gone and the caller should fall back to the source.
func (s *Service) Read(ctx context.Context, ref model.RunRef, jobID int64) (model.JobLog, bool, error) {
	rec, ok, err := s.Index.JobLog(ctx, ref, jobID)
	if err != nil || !ok {
		return model.JobLog{}, false, err
	}
	rc, _, err := s.Blobs.Get(ctx, rec.BlobKey, blob.Range{})
	if errors.Is(err, blob.ErrNotFound) {
		return model.JobLog{}, false, nil
	}
	if err != nil {
		return model.JobLog{}, false, err
	}
	defer func() { _ = rc.Close() }()
	zr, err := gzip.NewReader(rc)
	if err != nil {
		return model.JobLog{}, false, fmt.Errorf("logs: stored log: %w", err)
	}
	defer func() { _ = zr.Close() }()
	text, err := io.ReadAll(io.LimitReader(zr, maxStoredText))
	if err != nil {
		return model.JobLog{}, false, fmt.Errorf("logs: stored log: %w", err)
	}
	return model.JobLog{Text: string(text), SkippedLines: rec.SkippedLines, Truncated: rec.Truncated}, true, nil
}
