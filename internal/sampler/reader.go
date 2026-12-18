package sampler

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/versatile-sh/versatile-actions/internal/github"
	"github.com/versatile-sh/versatile-actions/internal/model"
)

const (
	artifactPrefix  = "va-samples-"
	maxArtifactSize = 64 << 20
)

// API is the read side of the GitHub client the reader needs.
type API interface {
	GetJSON(ctx context.Context, path string, v any) error
	Get(ctx context.Context, path string) (*http.Response, error)
}

type githubSamples struct{ api API }

// GitHubSamples returns the SampleSource that reads the series back from the check runs of the run's commit, or from the run's artifacts.
func GitHubSamples(c *github.Client) model.SampleSource { return githubSamples{api: c} }

func newGitHubSamples(api API) model.SampleSource { return githubSamples{api: api} }

type checkRunsPage struct {
	CheckRuns []struct {
		Name       string `json:"name"`
		ExternalID string `json:"external_id"`
		Output     struct {
			Text string `json:"text"`
		} `json:"output"`
	} `json:"check_runs"`
}

type artifactsPage struct {
	Artifacts []struct {
		Name               string `json:"name"`
		Expired            bool   `json:"expired"`
		ArchiveDownloadURL string `json:"archive_download_url"`
	} `json:"artifacts"`
}

func (g githubSamples) Samples(ctx context.Context, run model.Run) (map[int64][]model.Sample, error) {
	out := map[int64][]model.Sample{}
	if run.SHA != "" {
		_ = g.fromCheckRuns(ctx, run, out)
	}
	if len(out) == 0 && run.Status == model.StatusCompleted {
		_ = g.fromArtifacts(ctx, run, out)
	}
	return out, nil
}

func (g githubSamples) fromCheckRuns(ctx context.Context, run model.Run, out map[int64][]model.Sample) error {
	var page checkRunsPage
	if err := g.api.GetJSON(ctx, fmt.Sprintf("/repos/%s/commits/%s/check-runs?per_page=100", run.Repo, run.SHA), &page); err != nil {
		return err
	}
	for _, cr := range page.CheckRuns {
		if !strings.HasPrefix(cr.Name, CheckRunPrefix) {
			continue
		}
		runID, attempt, jobID, ok := parseExternalID(cr.ExternalID)
		if ok && (runID != run.ID || (run.Attempt != 0 && attempt != 0 && attempt != run.Attempt)) {
			continue
		}
		samples, err := DecodeText(cr.Output.Text)
		if err != nil || len(samples) == 0 {
			continue
		}
		addSamples(out, samples, jobID)
	}
	return nil
}

func parseExternalID(s string) (runID int64, attempt int, jobID int64, ok bool) {
	f := strings.SplitN(s, "/", 4)
	if len(f) < 3 {
		return 0, 0, 0, false
	}
	r, err1 := strconv.ParseInt(f[0], 10, 64)
	a, err2 := strconv.Atoi(f[1])
	j, err3 := strconv.ParseInt(f[2], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return r, a, j, true
}

func addSamples(out map[int64][]model.Sample, samples []model.Sample, fallback int64) {
	for _, s := range samples {
		id := s.JobID
		if id == 0 {
			id = fallback
		}
		if id == 0 {
			continue
		}
		s.JobID = id
		out[id] = append(out[id], s)
	}
}

func (g githubSamples) fromArtifacts(ctx context.Context, run model.Run, out map[int64][]model.Sample) error {
	var page artifactsPage
	if err := g.api.GetJSON(ctx, fmt.Sprintf("/repos/%s/actions/runs/%d/artifacts?per_page=100", run.Repo, run.ID), &page); err != nil {
		return err
	}
	for _, a := range page.Artifacts {
		if !strings.HasPrefix(a.Name, artifactPrefix) || a.Expired || a.ArchiveDownloadURL == "" {
			continue
		}
		data, err := g.download(ctx, a.ArchiveDownloadURL)
		if err != nil {
			continue
		}
		samples, err := samplesFromZip(data)
		if err != nil {
			continue
		}
		addSamples(out, samples, 0)
	}
	return nil
}

func (g githubSamples) download(ctx context.Context, url string) ([]byte, error) {
	resp, err := g.api.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("artifact download: status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxArtifactSize))
}

func samplesFromZip(data []byte) ([]model.Sample, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	var all []model.Sample
	for _, f := range zr.File {
		if f.UncompressedSize64 > maxArtifactSize || !strings.HasSuffix(f.Name, ".ndjson") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		s, _ := ReadNDJSON(io.LimitReader(rc, maxArtifactSize))
		rc.Close()
		all = append(all, s...)
	}
	return all, nil
}
