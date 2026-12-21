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

	"github.com/versatile-sh/mitoshi/internal/junit"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/vtcrun"
)

const (
	cacheKindTests   = "artifact-tests-4"
	samplesFile      = "mitoshi-samples.ndjson"
	maxSampleLine    = 64 << 10
	samplesArtifact  = "mitoshi-samples-"
	maxRunArtifacts  = 100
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
	return model.SkipFailed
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

// RunTests reads the test reports (JUnit, TRX, Jest and Vitest JSON, TAP, libtest JSON) among the artifacts of a run whose names match globs, and the vtc run records in the sampler artifacts.
// Each artifact is downloaded once, at most junit.MaxArtifactBytes, and what it held is kept in the persistent cache by artifact ID; a report left out is listed in Skipped with its reason.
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
	for _, a := range list {
		report := MatchArtifact(globs, a.Name)
		sampler := strings.HasPrefix(strings.ToLower(a.Name), samplesArtifact)
		if !report && !sampler {
			continue
		}
		if a.Expired || a.Size > junit.MaxArtifactBytes {
			if report {
				reason := model.SkipTooLarge
				if a.Expired {
					reason = model.SkipExpired
				}
				skip(reason, a.Name, 1)
			}
			continue
		}
		if !sampler || !every {
			if reads >= maxArtifactReads {
				if report {
					skip(model.SkipTooManyArtifacts, a.Name, 1)
				}
				continue
			}
			reads++
		}
		got, err := d.artifactTests(ctx, repo, base, a.ID)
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

func (d *DiagSource) artifactTests(ctx context.Context, repo, base string, id int64) (artifactRead, error) {
	key := d.c.base + "|" + repo + "#" + strconv.FormatInt(id, 10)
	if raw, ok := d.c.Saved(ctx, cacheKindTests, key); ok {
		var got artifactRead
		if json.Unmarshal(raw, &got) == nil {
			d.c.read("/repos/"+repo+"/", ReadCached)
			return got, nil
		}
	}
	if model.CachedLogsOnly(ctx) {
		return artifactRead{}, model.ErrLogNotCached
	}
	resp, err := d.c.Get(ctx, base+"/actions/artifacts/"+strconv.FormatInt(id, 10)+"/zip")
	if err != nil {
		return artifactRead{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, junit.MaxArtifactBytes+1))
	if err != nil {
		return artifactRead{}, errors.New("github: reading artifact failed")
	}
	if len(raw) > junit.MaxArtifactBytes {
		return artifactRead{}, junit.ErrTooLarge
	}
	got := artifactRead{Cases: []model.TestCase{}}
	cases, notes, err := junit.ParseZip(raw)
	if err != nil {
		return artifactRead{}, err
	}
	got.Notes = notes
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
	if enc, err := json.Marshal(got); err == nil {
		d.c.Save(ctx, cacheKindTests, key, enc)
	}
	return got, nil
}
