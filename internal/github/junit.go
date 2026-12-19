package github

import (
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
)

const (
	cacheKindJUnit   = "junit"
	maxRunArtifacts  = 100
	maxArtifactReads = 8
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

// RunTests reads the JUnit reports among the artifacts of a run whose names match globs.
// Each artifact is downloaded once, at most junit.MaxArchiveBytes, and its parsed cases are kept in the persistent cache by artifact ID.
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
	for _, a := range list.Artifacts {
		if a.Expired || a.Size > junit.MaxArtifactBytes || !MatchArtifact(globs, a.Name) {
			continue
		}
		if out.Artifacts >= maxArtifactReads {
			break
		}
		cases, err := d.artifactCases(ctx, repo, base, a.ID)
		if err != nil {
			if ctx.Err() != nil {
				return model.RunTests{}, ctx.Err()
			}
			continue
		}
		out.Artifacts++
		out.Cases = append(out.Cases, cases...)
	}
	return out, nil
}

func (d *DiagSource) artifactCases(ctx context.Context, repo, base string, id int64) ([]model.TestCase, error) {
	key := d.c.base + "|" + repo + "#" + strconv.FormatInt(id, 10)
	if raw, ok := d.c.Saved(ctx, cacheKindJUnit, key); ok {
		var cases []model.TestCase
		if json.Unmarshal(raw, &cases) == nil {
			d.c.read("/repos/"+repo+"/", ReadCached)
			return cases, nil
		}
	}
	if model.CachedLogsOnly(ctx) {
		return nil, model.ErrLogNotCached
	}
	resp, err := d.c.Get(ctx, base+"/actions/artifacts/"+strconv.FormatInt(id, 10)+"/zip")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, junit.MaxArtifactBytes+1))
	if err != nil {
		return nil, errors.New("github: reading artifact failed")
	}
	if len(raw) > junit.MaxArtifactBytes {
		return nil, junit.ErrTooLarge
	}
	cases, err := junit.ParseZip(raw)
	if err != nil {
		return nil, err
	}
	if cases == nil {
		cases = []model.TestCase{}
	}
	if enc, err := json.Marshal(cases); err == nil {
		d.c.Save(ctx, cacheKindJUnit, key, enc)
	}
	return cases, nil
}
