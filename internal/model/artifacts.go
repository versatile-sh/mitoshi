package model

import (
	"context"
	"time"
)

// Artifact is one artifact a run uploaded; it never carries the bytes, only what the provider lists.
type Artifact struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	SizeBytes int64      `json:"size_bytes"`
	Expired   bool       `json:"expired"`
	CreatedAt *time.Time `json:"created_at,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// RunArtifacts is the body of GET /api/run/artifacts; URL is the run page on the provider, where the files download.
type RunArtifacts struct {
	URL       string     `json:"url,omitempty"`
	Artifacts []Artifact `json:"artifacts"`
	Truncated bool       `json:"truncated"`
	Freshness
}

// JobAnnotations holds the annotations read for one job of a run.
type JobAnnotations struct {
	JobID       int64        `json:"job_id"`
	Count       int          `json:"count"`
	Annotations []Annotation `json:"annotations"`
}

// RunAnnotations is the body of GET /api/run/annotations; Truncated says jobs or annotations hit a cap.
type RunAnnotations struct {
	Jobs      []JobAnnotations `json:"jobs"`
	Truncated bool             `json:"truncated"`
	Freshness
}

// ArtifactSource lists the artifacts of a run.
type ArtifactSource interface {
	RunArtifacts(ctx context.Context, repo string, runID int64) ([]Artifact, bool, error)
}
