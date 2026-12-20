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
	cacheKindTests   = "artifact-tests-3"
	samplesFile      = "mitoshi-samples.ndjson"
	maxSampleLine    = 64 << 10
	samplesArtifact  = "mitoshi-samples-"
	maxRunArtifacts  = 100
	maxArtifactReads = 8
	maxVTCUnits      = 60000
)

type wireArtifact struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Size    int64  `json:"size_in_bytes"`
	Expired bool   `json:"expired"`
}

type wireArtifacts struct {
	Artifacts []wireArtifact `json:"artifacts"`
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
// Each artifact is downloaded once, at most junit.MaxArchiveBytes, and what it held is kept in the persistent cache by artifact ID.
func (d *DiagSource) RunTests(ctx context.Context, repo string, runID int64, globs []string) (model.RunTests, error) {
	base, err := repoPath(repo)
	if err != nil {
		return model.RunTests{}, err
	}
	var list wireArtifacts
	err = d.c.GetJSON(ctx, base+"/actions/runs/"+strconv.FormatInt(runID, 10)+"/artifacts?per_page="+strconv.Itoa(maxRunArtifacts), &list)
	if err != nil {
		var ae *APIError
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return model.RunTests{Cases: []model.TestCase{}}, nil
		}
		return model.RunTests{}, err
	}
	out := model.RunTests{Cases: []model.TestCase{}}
	reads, every := 0, model.EveryJobTests(ctx)
	for _, a := range list.Artifacts {
		report := MatchArtifact(globs, a.Name)
		sampler := strings.HasPrefix(strings.ToLower(a.Name), samplesArtifact)
		if a.Expired || a.Size > junit.MaxArtifactBytes || (!report && !sampler) {
			continue
		}
		if !sampler || !every {
			if reads >= maxArtifactReads {
				continue
			}
			reads++
		}
		got, err := d.artifactTests(ctx, repo, base, a.ID)
		if err != nil {
			if ctx.Err() != nil {
				return model.RunTests{}, ctx.Err()
			}
			continue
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
	cases, err := junit.ParseZip(raw)
	if err != nil {
		return artifactRead{}, err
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
	if enc, err := json.Marshal(got); err == nil {
		d.c.Save(ctx, cacheKindTests, key, enc)
	}
	return got, nil
}
