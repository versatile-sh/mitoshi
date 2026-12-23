package github

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/junit"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/uicover"
	"github.com/versatile-sh/mitoshi/internal/vtcrun"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const (
	samplesFile      = "mitoshi-samples.ndjson"
	maxSampleLine    = 64 << 10
	samplesArtifact  = "mitoshi-samples-"
	maxScanArtifact  = 128 << 20
	maxArtifactPages = 5
	maxArtifactReads = 8
	maxVTCUnits      = 60000
	testReaders      = 4
)

var testSlots = make(chan struct{}, testReaders)

type wireArtifacts struct {
	Total     int               `json:"total_count"`
	Artifacts []wireRunArtifact `json:"artifacts"`
}

func (d *DiagSource) listArtifacts(ctx context.Context, base string, runID int64) ([]wireRunArtifact, int, error) {
	var out []wireRunArtifact
	if first, err := d.c.resolve(uploadsPath(base, runID)); err == nil {
		ctx = context.WithValue(ctx, groupKey{}, first)
	}
	for page := 1; ; page++ {
		path := uploadsPath(base, runID)
		if page > 1 {
			path += "&page=" + strconv.Itoa(page)
		}
		var list wireArtifacts
		if err := d.c.GetJSON(ctx, path, &list); err != nil {
			var ae *APIError
			if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
				return out, 0, nil
			}
			return nil, 0, err
		}
		out = append(out, list.Artifacts...)
		left := max(0, list.Total-len(out))
		if left == 0 || len(list.Artifacts) == 0 || page == maxArtifactPages {
			return out, left, nil
		}
	}
}

func skipReason(err error) string {
	var ae *APIError
	switch {
	case errors.Is(err, junit.ErrTooManyEntries):
		return model.SkipTooManyEntries
	case errors.Is(err, junit.ErrTooLarge):
		return model.SkipTooLarge
	case errors.As(err, &ae) && ae.Status == http.StatusGone:
		return model.SkipExpired
	}
	return e2ereport.Reason(err)
}

// MatchArtifact reports whether an artifact name matches one of the patterns, ignoring case.
func MatchArtifact(globs []string, name string) bool {
	name = strings.ToLower(name)
	for _, g := range globs {
		if ok, err := path.Match(strings.ToLower(g), name); err == nil && ok {
			return true
		}
	}
	return false
}

// RunTests reads the test reports (JUnit, TRX, Jest and Vitest JSON, TAP, libtest JSON, Playwright and Cypress results) among the artifacts of a run whose names match globs, and the vtc run records in the sampler artifacts.
// Each artifact is downloaded once, whole up to junit.MaxArtifactBytes and by byte ranges above that, and what it held is kept in the persistent cache by artifact ID; a report left out is listed in Skipped with its reason.
func (d *DiagSource) RunTests(ctx context.Context, repo string, runID int64, globs []string) (model.RunTests, error) {
	base, err := repoPath(repo)
	if err != nil {
		return model.RunTests{}, err
	}
	list, left, err := d.listArtifacts(ctx, base, runID)
	if err != nil {
		return model.RunTests{}, err
	}
	out := model.RunTests{Cases: []model.TestCase{}}
	skip := func(reason, name string, n int) {
		out.Skipped = append(out.Skipped, model.CoverageNote{Reason: reason, Artifact: name, Count: n})
	}
	if left > 0 {
		skip(model.SkipTooManyArtifacts, "", left)
	}
	reads, every := 0, model.EveryJobTests(ctx)
	var browser []model.TestCase
	more := d.readerPass(repo, base, runID, maxReaderOpens)
	t := turn{slots: testSlots}
	defer t.free()
	for _, a := range list {
		t.free()
		report := MatchArtifact(globs, a.Name)
		sampler := strings.HasPrefix(strings.ToLower(a.Name), samplesArtifact)
		if !report && !sampler {
			continue
		}
		got, cached := d.savedTests(ctx, repo, a.ID, &t)
		if a.Expired || (!cached && a.Size > maxScanArtifact) || (sampler && a.Size > junit.MaxArtifactBytes) {
			if report {
				reason := model.SkipTooLarge
				if a.Expired {
					reason = model.SkipExpired
				}
				skip(reason, a.Name, 1)
			}
			continue
		}
		if !cached && (!sampler || !every) {
			if reads >= maxArtifactReads {
				if report {
					skip(model.SkipTooManyArtifacts, a.Name, 1)
				}
				continue
			}
			reads++
		}
		var err error
		if !cached {
			got, err = d.artifactTests(ctx, repo, base, a, &t)
		}
		if report {
			err = more.add(ctx, a, &got, err, &t)
		}
		if err != nil {
			if ctx.Err() != nil {
				return model.RunTests{}, ctx.Err()
			}
			if report {
				skip(skipReason(err), a.Name, 1)
			}
			continue
		}
		for i := range got.Cases {
			got.Cases[i].Artifact, got.Cases[i].ArtifactID, got.Cases[i].ArtifactAt = a.Name, a.ID, a.CreatedAt
		}
		if report && got.E2E != nil {
			for _, c := range e2ereport.Cases(got.E2E, a.Size > junit.MaxArtifactBytes) {
				c.Artifact, c.ArtifactID, c.ArtifactAt = a.Name, a.ID, a.CreatedAt
				browser = append(browser, c)
			}
			if got.E2E.Browser() || len(got.Notes) == 0 {
				got.Notes = append(got.Notes, got.E2E.Notes...)
			}
		}
		if report {
			for _, n := range got.Notes {
				skip(n.Reason, a.Name, n.Count)
			}
		}
		if report || len(got.Cases) > 0 || len(got.VTC) > 0 {
			out.Artifacts++
		}
		out.Cases = append(out.Cases, got.Cases...)
		out.VTC = append(out.VTC, got.VTC...)
		if got.Job != 0 && len(got.Cases) > 0 {
			if out.ByJob == nil {
				out.ByJob = map[int64][]model.TestCase{}
			}
			out.ByJob[got.Job] = append(out.ByJob[got.Job], got.Cases...)
		}
	}
	out.Cases = e2ereport.MergeCases(browser, out.Cases)
	if len(out.VTC) > 0 {
		out.Cases = vtcrun.MergeCases(out.Cases)
	}
	return out, nil
}

type artifactRead struct {
	Cases []model.TestCase `json:"cases"`
	VTC   []model.VTCRun   `json:"vtc,omitempty"`
	Job   int64            `json:"job,omitempty"`

	Notes []model.CoverageNote `json:"notes,omitempty"`
	E2E   *e2ereport.Artifact  `json:"e2e,omitempty"`

	UI *uicover.Artifact `json:"-"`
}

type turn struct {
	slots chan struct{}
	held  bool
}

func (t *turn) ask(ctx context.Context, _ int64) error { return t.take(ctx) }

func (t *turn) decode(ctx context.Context) error { return t.take(ctx) }

func (t *turn) take(ctx context.Context) error {
	if t.try() {
		return nil
	}
	if ahead.Miss(ctx) {
		return ahead.ErrNotHeld
	}
	select {
	case t.slots <- struct{}{}:
		t.held = true
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (t *turn) try() bool {
	if t.held {
		return true
	}
	select {
	case t.slots <- struct{}{}:
		t.held = true
	default:
	}
	return t.held
}

func (t *turn) free() {
	if t.held {
		<-t.slots
		t.held = false
	}
}

func samplesJob(raw []byte) int64 {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return 0
	}
	for _, f := range zr.File {
		if path.Base(f.Name) != samplesFile {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return 0
		}
		line, _ := bufio.NewReaderSize(io.LimitReader(rc, maxSampleLine), maxSampleLine).ReadBytes('\n')
		_ = rc.Close()
		var head struct {
			JobID int64 `json:"job_id"`
		}
		if json.Unmarshal(line, &head) != nil || head.JobID <= 0 {
			return 0
		}
		return head.JobID
	}
	return 0
}

func (d *DiagSource) artifactTests(ctx context.Context, repo, base string, a wireRunArtifact, may permit) (got artifactRead, err error) {
	if model.CachedLogsOnly(ctx) {
		return artifactRead{}, model.ErrLogNotCached
	}
	defer func() {
		if recover() != nil {
			got, err = artifactRead{}, errArtifactPanic
		}
	}()
	if err := may.ask(ctx, a.Size); err != nil {
		return artifactRead{}, err
	}
	ui := uicover.NewCollector()
	got = artifactRead{Cases: []model.TestCase{}, E2E: &e2ereport.Artifact{ID: a.ID, Name: a.Name, Size: a.Size, Guest: ui}}
	if a.Size > junit.MaxArtifactBytes {
		err = d.largeArtifact(ctx, base, a, got.E2E)
	} else {
		err = d.smallArtifact(ctx, base, a.ID, may, &got)
	}
	if err != nil {
		return artifactRead{UI: ui.Artifact(a.Name)}, err
	}
	if len(got.E2E.Reports) == 0 && len(got.E2E.Files) == 0 && len(got.E2E.Notes) == 0 {
		got.E2E = nil
	}
	d.saveTests(ctx, repo, a.ID, got)
	got.UI = ui.Artifact(a.Name)
	d.saveInterface(ctx, repo, a.ID, got.UI)
	return got, nil
}

func (d *DiagSource) largeArtifact(ctx context.Context, base string, a wireRunArtifact, out *e2ereport.Artifact) error {
	f, err := d.store.open(ctx, artifactPath(base, a.ID), a.Size)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if err := e2ereport.Collect(f, out); err != nil {
		return err
	}
	if len(out.Reports) == 0 && len(out.Notes) == 0 {
		out.Notes = []model.CoverageNote{{Reason: model.SkipTooLarge, Count: 1}}
	}
	return nil
}

func (d *DiagSource) smallArtifact(ctx context.Context, base string, id int64, may permit, got *artifactRead) error {
	resp, err := d.c.Get(ctx, artifactPath(base, id))
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	body := bytes.NewBuffer(make([]byte, 0, int(min(max(resp.ContentLength, 0), junit.MaxArtifactBytes))+bytes.MinRead))
	if _, err := body.ReadFrom(io.LimitReader(resp.Body, junit.MaxArtifactBytes+1)); err != nil {
		return errors.New("github: reading artifact failed")
	}
	raw := body.Bytes()
	if len(raw) > junit.MaxArtifactBytes {
		return junit.ErrTooLarge
	}
	if err := may.decode(ctx); err != nil {
		return err
	}
	if err := e2ereport.Collect(zipfetch.Bytes(raw), got.E2E); err != nil {
		return err
	}
	browser := got.E2E.Browser()
	if !zipfetch.IsZip(raw) {
		if browser {
			return nil
		}
		cases, err := junit.ParseReport(bytes.NewReader(raw))
		if err != nil && len(got.E2E.Reports) > 0 {
			return nil
		}
		if err != nil {
			return err
		}
		got.Cases = append(got.Cases, cases...)
		return nil
	}
	cases, notes, err := junit.ParseZip(raw)
	if err != nil {
		if browser {
			return nil
		}
		if len(got.E2E.Files)+len(got.E2E.Reports) > 0 {
			got.Notes = []model.CoverageNote{{Reason: skipReason(err), Count: 1}}
			return nil
		}
		return err
	}
	if !browser {
		got.Notes = notes
	}
	got.Cases = append(got.Cases, cases...)
	got.Job = samplesJob(raw)
	if recs, err := vtcrun.ParseZip(raw); err == nil {
		units := 0
		for _, r := range recs {
			if len(got.Cases)+len(r.Cases) > junit.MaxCases || units+len(r.Run.Units) > maxVTCUnits {
				break
			}
			units += len(r.Run.Units)
			got.Cases = append(got.Cases, r.Cases...)
			got.VTC = append(got.VTC, r.Run)
		}
	}
	return nil
}
