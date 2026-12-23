package sampler

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	artifactPrefix  = "mitoshi-samples-"
	maxArtifactSize = 64 << 20
	maxRunSamples   = 200000
	maxZipEntries   = 64
	checkRunPages   = 5
	relayedFor      = checkRunEvery
	unrelayedFor    = 2 * time.Minute
	actionsAppSlug  = "github-actions"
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
		Name string `json:"name"`
		App  struct {
			Slug string `json:"slug"`
		} `json:"app"`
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

type saver interface {
	Saved(ctx context.Context, kind, key string) ([]byte, bool)
	Save(ctx context.Context, kind, key string, body []byte)
}

const savedKind = "samples"

func sampleKey(run model.Run) string {
	return run.Repo + "#" + strconv.FormatInt(run.ID, 10) + "#" + strconv.Itoa(run.Attempt)
}

func (g githubSamples) Samples(ctx context.Context, run model.Run) (map[int64][]model.Sample, error) {
	sv, persist := g.api.(saver)
	settled := persist && run.Status == model.StatusCompleted && run.Conclusion != "" && run.Attempt > 0
	if settled {
		if raw, ok := sv.Saved(ctx, savedKind, sampleKey(run)); ok {
			var stored map[int64][]model.Sample
			if json.Unmarshal(raw, &stored) == nil {
				return stored, nil
			}
		}
	}
	out, err := g.fetch(ctx, run)
	if settled && err == nil && len(out) > 0 {
		if raw, merr := json.Marshal(out); merr == nil {
			sv.Save(ctx, savedKind, sampleKey(run), raw)
		}
	}
	return out, err
}

func (g githubSamples) fetch(ctx context.Context, run model.Run) (map[int64][]model.Sample, error) {
	out := map[int64][]model.Sample{}
	if run.SHA != "" {
		_ = g.fromCheckRuns(github.RenewAfter(ctx, relayAge), run, out)
	}
	if len(out) == 0 && run.Status == model.StatusCompleted {
		_ = g.fromArtifacts(ctx, run, out)
	}
	return out, nil
}

func relayAge(held []byte) time.Duration {
	if bytes.Contains(held, []byte(strings.TrimRight(CheckRunPrefix, " ·"))) {
		return relayedFor
	}
	return unrelayedFor
}

func (g githubSamples) fromCheckRuns(ctx context.Context, run model.Run, out map[int64][]model.Sample) error {
	base := fmt.Sprintf("/repos/%s/commits/%s/check-runs?per_page=100", run.Repo, run.SHA)
	total := 0
	for n := 1; n <= checkRunPages; n++ {
		var page checkRunsPage
		path := base
		if n > 1 {
			path = fmt.Sprintf("%s&page=%d", base, n)
		}
		if err := g.api.GetJSON(ctx, path, &page); err != nil {
			if n == 1 {
				return err
			}
			return nil
		}
		for _, cr := range page.CheckRuns {
			if !strings.HasPrefix(cr.Name, CheckRunPrefix) || cr.App.Slug != actionsAppSlug {
				continue
			}
			runID, attempt, jobID, ok := parseExternalID(cr.ExternalID)
			if !ok || runID != run.ID || (run.Attempt != 0 && attempt != 0 && attempt != run.Attempt) {
				continue
			}
			samples, err := DecodeText(cr.Output.Text)
			if err != nil || len(samples) == 0 {
				continue
			}
			if total+len(samples) > maxRunSamples {
				return nil
			}
			total += len(samples)
			addSamples(out, samples, jobID)
		}
		if len(page.CheckRuns) < 100 {
			return nil
		}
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
	if err := g.api.GetJSON(model.WithEnded(ctx, run.CompletedAt), fmt.Sprintf("/repos/%s/actions/runs/%d/artifacts?per_page=100", run.Repo, run.ID), &page); err != nil {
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
	if len(zr.File) > maxZipEntries {
		return nil, fmt.Errorf("artifact has %d entries, limit %d", len(zr.File), maxZipEntries)
	}
	for _, f := range zr.File {
		if len(all) >= maxRunSamples {
			break
		}
		if f.UncompressedSize64 > maxArtifactSize || !strings.HasSuffix(f.Name, ".ndjson") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		s, _ := ReadNDJSON(io.LimitReader(rc, maxArtifactSize))
		rc.Close()
		all = append(all, s[:min(len(s), maxRunSamples-len(all))]...)
	}
	return all, nil
}
