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

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/junit"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/vtcrun"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const (
	cacheKindTests   = "artifact-tests-4"
	samplesFile      = "mitoshi-samples.ndjson"
	maxSampleLine    = 64 << 10
	samplesArtifact  = "mitoshi-samples-"
	maxRunArtifacts  = 100
	maxScanArtifact  = 128 << 20
	maxArtifactPages = 5
	maxArtifactReads = 8
	maxVTCUnits      = 60000
)

type wireArtifacts struct {
	Total     int               `json:"total_count"`
	Artifacts []wireRunArtifact `json:"artifacts"`
}

func (d *DiagSource) listArtifacts(ctx context.Context, base string, runID int64) ([]wireRunArtifact, int, error) {
	var out []wireRunArtifact
	for page := 1; ; page++ {
		path := base + "/actions/runs/" + strconv.FormatInt(runID, 10) + "/artifacts?per_page=" + strconv.Itoa(maxRunArtifacts)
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
	for _, a := range list {
		report := MatchArtifact(globs, a.Name)
		sampler := strings.HasPrefix(strings.ToLower(a.Name), samplesArtifact)
		if !report && !sampler {
			continue
		}
		got, cached := d.savedTests(ctx, repo, a.ID)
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
			got, err = d.artifactTests(ctx, repo, base, a)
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
			got.Cases[i].Artifact, got.Cases[i].ArtifactID = a.Name, a.ID
		}
		if report && got.held != nil {
			for _, c := range e2ereport.Cases(got.held) {
				c.Artifact, c.ArtifactID = a.Name, a.ID
				browser = append(browser, c)
			}
			got.Notes = append(got.Notes, got.held.Notes...)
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
	E2E   json.RawMessage      `json:"e2e,omitempty"`

	held *e2ereport.Artifact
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

func (d *DiagSource) testsKey(repo string, id int64) string {
	return d.c.base + "/" + repo + "#" + strconv.FormatInt(id, 10)
}

func (d *DiagSource) savedTests(ctx context.Context, repo string, id int64) (artifactRead, bool) {
	raw, ok := d.c.Saved(ctx, cacheKindTests, d.testsKey(repo, id))
	if !ok {
		return artifactRead{}, false
	}
	var got artifactRead
	if json.Unmarshal(raw, &got) != nil {
		return artifactRead{}, false
	}
	if len(got.E2E) > 0 {
		held, err := e2ereport.DecodeArtifact(got.E2E)
		if err != nil {
			return artifactRead{}, false
		}
		got.held, got.E2E = held, nil
	}
	d.c.read("/repos/"+repo+"/", ReadCached)
	return got, true
}

func (d *DiagSource) artifactTests(ctx context.Context, repo, base string, a wireRunArtifact) (artifactRead, error) {
	if model.CachedLogsOnly(ctx) {
		return artifactRead{}, model.ErrLogNotCached
	}
	got := artifactRead{Cases: []model.TestCase{}, held: &e2ereport.Artifact{ID: a.ID, Name: a.Name, Size: a.Size}}
	if a.Size > junit.MaxArtifactBytes {
		f, err := d.store.open(ctx, artifactPath(base, a.ID), a.Size)
		if err != nil {
			return artifactRead{}, err
		}
		defer func() { _ = f.Close() }()
		if err := e2ereport.Collect(f, got.held); err != nil {
			return artifactRead{}, err
		}
		if len(got.held.Reports) == 0 && len(got.held.Notes) == 0 {
			got.held.Notes = []model.CoverageNote{{Reason: model.SkipTooLarge, Count: 1}}
		}
	} else if err := d.smallArtifact(ctx, base, a.ID, &got); err != nil {
		return artifactRead{}, err
	}
	if len(got.held.Reports) == 0 && len(got.held.Files) == 0 && len(got.held.Notes) == 0 {
		got.held = nil
	}
	d.saveTests(ctx, repo, a.ID, got)
	return got, nil
}

func (d *DiagSource) saveTests(ctx context.Context, repo string, id int64, got artifactRead) {
	if got.held != nil {
		raw, err := got.held.Encode()
		if err != nil {
			return
		}
		got.E2E = raw
	}
	if enc, err := json.Marshal(got); err == nil {
		d.c.Save(ctx, cacheKindTests, d.testsKey(repo, id), enc)
	}
}

func (d *DiagSource) smallArtifact(ctx context.Context, base string, id int64, got *artifactRead) error {
	resp, err := d.c.Get(ctx, artifactPath(base, id))
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, junit.MaxArtifactBytes+1))
	if err != nil {
		return errors.New("github: reading artifact failed")
	}
	if len(raw) > junit.MaxArtifactBytes {
		return junit.ErrTooLarge
	}
	collectErr := e2ereport.Collect(zipfetch.Bytes(raw), got.held)
	browser := collectErr == nil && len(got.held.Reports) > 0
	if !zipfetch.IsZip(raw) {
		if browser {
			return nil
		}
		cases, err := junit.ParseReport(bytes.NewReader(raw))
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
		if collectErr == nil && len(got.held.Files) > 0 {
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
