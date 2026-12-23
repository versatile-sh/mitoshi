package github

import (
	"context"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxArtifacts = 100

var _ model.ArtifactSource = (*DiagSource)(nil)

type wireRunArtifact struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Size      int64      `json:"size_in_bytes"`
	Expired   bool       `json:"expired"`
	CreatedAt *time.Time `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at"`
}

func uploadsPath(base string, runID int64) string {
	return base + "/actions/runs/" + strconv.FormatInt(runID, 10) + "/artifacts?per_page=" + strconv.Itoa(maxArtifacts)
}

// RunArtifacts lists the artifacts of a run, one page of at most 100; the flag says more exist.
func (d *DiagSource) RunArtifacts(ctx context.Context, repo string, runID int64) ([]model.Artifact, bool, error) {
	base, err := repoPath(repo)
	if err != nil {
		return nil, false, err
	}
	var out struct {
		Total     int               `json:"total_count"`
		Artifacts []wireRunArtifact `json:"artifacts"`
	}
	if err := d.c.GetJSON(ctx, uploadsPath(base, runID), &out); err != nil {
		return nil, false, err
	}
	list := make([]model.Artifact, 0, len(out.Artifacts))
	for _, a := range out.Artifacts {
		list = append(list, model.Artifact{ID: a.ID, Name: a.Name, SizeBytes: a.Size, Expired: a.Expired, CreatedAt: a.CreatedAt, ExpiresAt: a.ExpiresAt})
	}
	return list, out.Total > len(list), nil
}
