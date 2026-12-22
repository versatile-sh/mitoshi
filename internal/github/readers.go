package github

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/junit"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const (
	cacheKindReaders = "artifact-readers-1"
	maxReaderOpens   = 8
	maxReaderFiles   = 100
	maxReaderFile    = 16 << 20
	maxReaderBytes   = 64 << 20
)

// SetReaders hands the reports in which no built-in format finds a test to the readers that now returns; call it before the first read.
func (d *DiagSource) SetReaders(now func() model.ReportReaders) { d.readers = now }

type readerPass struct {
	d     *DiagSource
	by    model.ReportReaders
	repo  string
	base  string
	runID int64
	opens int
}

func (d *DiagSource) readerPass(repo, base string, runID int64) *readerPass {
	p := &readerPass{d: d, repo: repo, base: base, runID: runID}
	if d.readers != nil {
		if by := d.readers(); by.Digest() != "" {
			p.by = by
		}
	}
	return p
}

type readerRead struct {
	Digest  string               `json:"digest"`
	Cases   []model.TestCase     `json:"cases"`
	Notes   []model.CoverageNote `json:"notes,omitempty"`
	Unknown int                  `json:"unknown,omitempty"`
	Broken  int                  `json:"broken,omitempty"`

	failed bool
}

func (r *readerRead) note(reason string) {
	if i := slices.IndexFunc(r.Notes, func(n model.CoverageNote) bool { return n.Reason == reason }); i >= 0 {
		r.Notes[i].Count++
		return
	}
	r.Notes = append(r.Notes, model.CoverageNote{Reason: reason, Count: 1})
}

func (p *readerPass) add(ctx context.Context, a wireRunArtifact, got *artifactRead, err error, t *turn) error {
	alone := errors.Is(err, junit.ErrUnknownFormat)
	if p.by == nil || err != nil && !alone || !p.wants(a, got, alone) {
		return err
	}
	more, err := p.read(ctx, a, t)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil && alone:
		return err
	case err != nil:
		got.Notes = append(got.Notes, model.CoverageNote{Reason: skipReason(err), Count: 1})
		return nil
	}
	if alone {
		*got = artifactRead{}
	}
	got.Cases = append(got.Cases, more.Cases...)
	got.Notes = append(without(without(got.Notes, model.SkipUnknownFormat, more.Unknown), model.SkipFailed, more.Broken), more.Notes...)
	return nil
}

func (p *readerPass) wants(a wireRunArtifact, got *artifactRead, alone bool) bool {
	if alone {
		return p.by.Wants(a.Name, a.Name)
	}
	return got.E2E != nil && (slices.ContainsFunc(got.E2E.Files, func(f e2ereport.Entry) bool { return p.by.Wants(a.Name, f.Name) }) ||
		slices.ContainsFunc(got.E2E.Notes, func(n model.CoverageNote) bool { return n.Reason == model.SkipTruncated }))
}

func without(notes []model.CoverageNote, reason string, n int) []model.CoverageNote {
	var out []model.CoverageNote
	for _, note := range notes {
		if note.Reason == reason {
			note.Count -= n
		}
		if note.Count > 0 || note.Reason != reason {
			out = append(out, note)
		}
	}
	return out
}

func (p *readerPass) read(ctx context.Context, a wireRunArtifact, t *turn) (out readerRead, err error) {
	if saved, ok := p.saved(ctx, a.ID); ok {
		return saved, nil
	}
	switch {
	case model.CachedLogsOnly(ctx):
		return out, model.ErrLogNotCached
	case p.opens >= maxReaderOpens:
		out.note(model.SkipTooManyArtifacts)
		return out, nil
	}
	p.opens++
	if err := t.take(ctx); err != nil {
		return out, err
	}
	defer func() {
		if recover() != nil {
			out, err = readerRead{}, errArtifactPanic
		}
	}()
	f, err := p.d.store.open(ctx, artifactPath(p.base, a.ID), a.Size)
	if err != nil {
		return out, err
	}
	defer func() { _ = f.Close() }()
	out.Digest = p.by.Digest()
	if err := p.files(ctx, a.Name, f, &out); err != nil {
		return out, err
	}
	if !out.failed {
		p.save(ctx, a.ID, out)
	}
	return out, nil
}

func (p *readerPass) files(ctx context.Context, artifact string, f zipfetch.File, out *readerRead) error {
	head := make([]byte, 4)
	if n, err := f.ReadAt(head, 0); err != nil && !errors.Is(err, io.EOF) {
		return err
	} else if !zipfetch.IsZip(head[:n]) {
		return p.file(ctx, artifact, artifact, io.NewSectionReader(f, 0, f.Size()), maxReaderFile, out)
	}
	x, err := zipfetch.NewIndex(f)
	if err != nil {
		return err
	}
	files, left := 0, int64(maxReaderBytes)
	for _, e := range x.Entries {
		if !p.by.Wants(artifact, e.Name) {
			continue
		}
		if files++; files > maxReaderFiles {
			out.note(model.SkipTruncated)
			return nil
		}
		limit := min(maxReaderFile, left)
		rc, err := x.Open(e.Name, limit+1)
		if err != nil {
			out.note(model.SkipFailed)
			continue
		}
		err = p.file(ctx, artifact, e.Name, rc, limit, out)
		_ = rc.Close()
		if err != nil {
			return err
		}
		left -= int64(min(e.UncompressedSize64, uint64(limit)))
	}
	return nil
}

func (p *readerPass) file(ctx context.Context, artifact, name string, r io.Reader, limit int64, out *readerRead) error {
	body, err := io.ReadAll(io.LimitReader(r, limit+1))
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case int64(len(body)) > limit:
		out.note(model.SkipTooLarge)
		return nil
	case err != nil:
		out.note(model.SkipFailed)
		return nil
	}
	known, unread := junit.ParseReport(bytes.NewReader(body))
	if len(known) > 0 || browserReport(body) {
		return nil
	}
	cases, err := p.by.Read(ctx, model.ReportFile{Repo: p.repo, RunID: p.runID, Artifact: artifact, Name: name, Content: body})
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		out.failed = true
		out.note(model.SkipFailed)
	case len(out.Cases)+len(cases) > junit.MaxCases:
		out.note(model.SkipTooLarge)
		return nil
	}
	out.Cases = append(out.Cases, junit.Merge(cases)...)
	if errors.Is(unread, junit.ErrUnknownFormat) && junit.Reads(name) {
		out.Unknown++
	} else if unread != nil && junit.Reads(name) {
		out.Broken++
	}
	return nil
}

func browserReport(body []byte) bool {
	var probe e2ereport.Artifact
	return e2ereport.Collect(zipfetch.Bytes(body), &probe) == nil && len(probe.Reports) > 0
}

func (p *readerPass) saved(ctx context.Context, id int64) (got readerRead, ok bool) {
	raw, ok := p.d.c.Saved(ctx, cacheKindReaders, p.d.testsKey(p.repo, id))
	if !ok {
		return readerRead{}, false
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil || json.UnmarshalRead(zr, &got, savedJSON) != nil || got.Digest != p.by.Digest() {
		return readerRead{}, false
	}
	return got, true
}

func (p *readerPass) save(ctx context.Context, id int64, got readerRead) {
	var out bytes.Buffer
	zw, err := gzip.NewWriterLevel(&out, gzip.BestSpeed)
	if err != nil || json.MarshalWrite(zw, got, savedJSON) != nil || zw.Close() != nil || out.Len() > maxSavedArtifact {
		return
	}
	p.d.c.Save(ctx, cacheKindReaders, p.d.testsKey(p.repo, id), out.Bytes())
}
