package github

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

var (
	errStopPages = errors.New("stop")
	shaPattern   = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
)

const (
	maxAnnotations   = 200
	maxAnnotationLen = 2000
)

type wireAnnotation struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Level     string `json:"annotation_level"`
	Title     string `json:"title"`
	Message   string `json:"message"`
}

func capText(s string) string {
	if len(s) > maxAnnotationLen {
		return s[:maxAnnotationLen]
	}
	return s
}

func annotationLevel(l string) string {
	switch l {
	case "failure", "warning", "notice":
		return l
	}
	return "notice"
}

// Annotations returns the check-run annotations of a job; the job ID of an Actions job is its check run ID.
func (d *DiagSource) Annotations(ctx context.Context, repo string, jobID int64) ([]model.Annotation, error) {
	base, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	out := []model.Annotation{}
	err = d.c.GetPages(ctx, base+"/check-runs/"+strconv.FormatInt(jobID, 10)+"/annotations?per_page=100", func(body []byte) error {
		var page []wireAnnotation
		if err := json.Unmarshal(body, &page); err != nil {
			return errors.New("github: decoding annotations failed")
		}
		for _, a := range page {
			if len(out) >= maxAnnotations {
				return errStopPages
			}
			out = append(out, model.Annotation{
				JobID: jobID, Level: annotationLevel(a.Level), Path: a.Path, StartLine: a.StartLine, EndLine: a.EndLine,
				Title: capText(a.Title), Message: capText(a.Message),
			})
		}
		return nil
	})
	if err != nil && !errors.Is(err, errStopPages) {
		return nil, err
	}
	return out, nil
}

type wireSuite struct {
	ID        int64     `json:"id"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	Count     int       `json:"latest_check_runs_count"`
	App       struct {
		Slug string `json:"slug"`
	} `json:"app"`
}

// CheckSuites returns the check suites of a commit, which the delivery heuristics read.
func (d *DiagSource) CheckSuites(ctx context.Context, repo, sha string) ([]model.CheckSuite, error) {
	base, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	if !shaPattern.MatchString(sha) {
		return nil, errors.New("github: invalid sha")
	}
	var out struct {
		Suites []wireSuite `json:"check_suites"`
	}
	if err := d.c.GetJSON(ctx, base+"/commits/"+sha+"/check-suites?per_page=50", &out); err != nil {
		return nil, err
	}
	suites := make([]model.CheckSuite, 0, len(out.Suites))
	for _, s := range out.Suites {
		suites = append(suites, model.CheckSuite{ID: s.ID, App: s.App.Slug, Status: s.Status, RunCount: s.Count, CreatedAt: s.CreatedAt})
	}
	return suites, nil
}
