package github

import (
	"encoding/json"
	"errors"
	"path"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type wireRun struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	HeadBranch   string     `json:"head_branch"`
	HeadSHA      string     `json:"head_sha"`
	Path         string     `json:"path"`
	DisplayTitle string     `json:"display_title"`
	Event        string     `json:"event"`
	Status       string     `json:"status"`
	Conclusion   string     `json:"conclusion"`
	WorkflowID   int64      `json:"workflow_id"`
	HTMLURL      string     `json:"html_url"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	RunStartedAt *time.Time `json:"run_started_at"`
	RunAttempt   int        `json:"run_attempt"`
	RunNumber    int        `json:"run_number"`
	Actor        struct {
		Login string `json:"login"`
	} `json:"actor"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	HeadCommit struct {
		Message string `json:"message"`
	} `json:"head_commit"`
}

func (w wireRun) workflowPath() string {
	path, _, _ := strings.Cut(w.Path, "@")
	return path
}

func (w wireRun) title() string {
	start, isCut := strings.CutSuffix(w.DisplayTitle, "…")
	subject, _, _ := strings.Cut(w.HeadCommit.Message, "\n")
	if isCut && strings.HasPrefix(subject, start) {
		return strings.TrimSpace(subject)
	}
	return w.DisplayTitle
}

type wireStep struct {
	Number      int        `json:"number"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	Conclusion  string     `json:"conclusion"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
}

type wireJob struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	Conclusion  string     `json:"conclusion"`
	Labels      []string   `json:"labels"`
	RunnerName  string     `json:"runner_name"`
	RunnerGroup string     `json:"runner_group_name"`
	CreatedAt   time.Time  `json:"created_at"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
	HTMLURL     string     `json:"html_url"`
	Steps       []wireStep `json:"steps"`
}

func convertRun(w wireRun, observed time.Time) model.Run {
	r := model.Run{
		RunRef: model.RunRef{
			Provider: "github",
			Repo:     w.Repository.FullName,
			ID:       w.ID,
			Attempt:  w.RunAttempt,
		},
		Number:       w.RunNumber,
		Workflow:     w.Name,
		WorkflowPath: w.workflowPath(),
		Event:        w.Event,
		Branch:       w.HeadBranch,
		SHA:          w.HeadSHA,
		Title:        w.title(),
		Actor:        w.Actor.Login,
		URL:          w.HTMLURL,
		Status:       model.Status(w.Status),
		Conclusion:   model.Conclusion(w.Conclusion),
		CreatedAt:    w.CreatedAt,
		StartedAt:    w.RunStartedAt,
		UpdatedAt:    w.UpdatedAt,
		ObservedAt:   observed,
	}
	if r.Attempt == 0 {
		r.Attempt = 1
	}
	if r.Status == model.StatusCompleted {
		t := w.UpdatedAt
		r.CompletedAt = &t
	}
	return r
}

func convertJob(w wireJob) model.Job {
	j := model.Job{
		ID:          w.ID,
		Name:        w.Name,
		Status:      model.Status(w.Status),
		Conclusion:  model.Conclusion(w.Conclusion),
		Labels:      w.Labels,
		RunnerName:  w.RunnerName,
		RunnerGroup: w.RunnerGroup,
		OS:          osFromLabels(w.Labels),
		CreatedAt:   w.CreatedAt,
		StartedAt:   w.StartedAt,
		CompletedAt: w.CompletedAt,
		URL:         w.HTMLURL,
	}
	j.Group, j.Index = model.PartOf(w.Name)
	for _, s := range w.Steps {
		j.Steps = append(j.Steps, model.Step{
			Number:      s.Number,
			Name:        s.Name,
			Status:      model.Status(s.Status),
			Conclusion:  model.Conclusion(s.Conclusion),
			StartedAt:   s.StartedAt,
			CompletedAt: s.CompletedAt,
		})
	}
	return j
}

func osFromLabels(labels []string) string {
	for _, l := range labels {
		if f := model.OSFamily(l); f != "" {
			return f
		}
	}
	return ""
}

// ConvertRun builds a model.Run from a workflow run JSON object and the jobs JSON ({"jobs":[...]}) of one attempt.
func ConvertRun(runJSON, jobsJSON []byte, observed time.Time) (model.Run, error) {
	var w wireRun
	if err := json.Unmarshal(runJSON, &w); err != nil {
		return model.Run{}, errors.New("github: decoding run failed")
	}
	if w.ID == 0 {
		return model.Run{}, errors.New("github: run has no id")
	}
	r := convertRun(w, observed)
	if err := attachJobs(&r, jobsJSON); err != nil {
		return model.Run{}, err
	}
	return r, nil
}

func attachJobs(r *model.Run, jobsJSON []byte) error {
	if len(jobsJSON) == 0 {
		return nil
	}
	var jw struct {
		Jobs []wireJob `json:"jobs"`
	}
	if err := json.Unmarshal(jobsJSON, &jw); err != nil {
		return errors.New("github: decoding jobs failed")
	}
	for _, j := range jw.Jobs {
		r.Jobs = append(r.Jobs, convertJob(j))
	}
	r.MarkJobs()
	return nil
}

func workflowFile(p string) string {
	return path.Base(strings.SplitN(p, "@", 2)[0])
}
