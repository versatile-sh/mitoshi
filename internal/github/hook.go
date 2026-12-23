package github

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Hook is what one verified delivery says: Run for workflow_run; Job and Ref for workflow_job and check_run, where Ref.Attempt is 0 when the payload has none;
// SHA for the commit of a check_run that is no job; Pull for pull_request and pull_request_review.
type Hook struct {
	Event  string
	Action string
	Repo   string
	Ref    model.RunRef
	Run    *model.Run
	Job    *model.Job
	SHA    string
	Pull   *PullHook
}

type hookRepo struct {
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	Action string `json:"action"`
}

type hookJob struct {
	wireJob
	RunID      int64 `json:"run_id"`
	RunAttempt int   `json:"run_attempt"`
}

type hookCheck struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	Conclusion  string     `json:"conclusion"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
	DetailsURL  string     `json:"details_url"`
	HTMLURL     string     `json:"html_url"`
	HeadSHA     string     `json:"head_sha"`
	App         struct {
		Slug string `json:"slug"`
	} `json:"app"`
}

// ParseHook reads a delivery of any event that names a repository; deliveries of workflow_run, workflow_job and Actions check_run carry the run or job too.
// It returns false when the payload names no repository.
func ParseHook(event string, body []byte, observed time.Time) (Hook, bool) {
	var base hookRepo
	if json.Unmarshal(body, &base) != nil || base.Repository.FullName == "" {
		return Hook{}, false
	}
	h := Hook{Event: event, Action: base.Action, Repo: base.Repository.FullName}
	h.Ref = model.RunRef{Provider: "github", Repo: h.Repo}
	switch event {
	case "workflow_run":
		var p struct {
			WorkflowRun *wireRun `json:"workflow_run"`
		}
		if json.Unmarshal(body, &p) == nil && p.WorkflowRun != nil && p.WorkflowRun.ID != 0 {
			w := *p.WorkflowRun
			w.Repository.FullName = h.Repo
			run := convertRun(w, observed)
			h.Run, h.Ref = &run, run.RunRef
		}
	case "workflow_job":
		var p struct {
			WorkflowJob *hookJob `json:"workflow_job"`
		}
		if json.Unmarshal(body, &p) == nil && p.WorkflowJob != nil && p.WorkflowJob.ID != 0 && p.WorkflowJob.RunID != 0 {
			job := convertJob(p.WorkflowJob.wireJob)
			attempt := p.WorkflowJob.RunAttempt
			if attempt == 0 {
				attempt = 1
			}
			h.Job, h.Ref.ID, h.Ref.Attempt = &job, p.WorkflowJob.RunID, attempt
		}
	case "check_run":
		var p struct {
			CheckRun *hookCheck `json:"check_run"`
		}
		if json.Unmarshal(body, &p) == nil && p.CheckRun != nil && p.CheckRun.ID != 0 {
			c := p.CheckRun
			repo, id, attempt, err := ParseRunURL(c.DetailsURL)
			switch {
			case c.App.Slug == "github-actions" && err == nil && strings.EqualFold(repo, h.Repo):
				job := model.Job{
					ID: c.ID, Name: c.Name, Status: model.Status(c.Status), Conclusion: model.Conclusion(c.Conclusion),
					StartedAt: c.StartedAt, CompletedAt: c.CompletedAt, URL: c.HTMLURL,
				}
				job.Group, job.Index = model.PartOf(c.Name)
				h.Job, h.Ref.ID, h.Ref.Attempt = &job, id, attempt
			case !strings.HasPrefix(c.Name, samplerPrefix):
				h.SHA = c.HeadSHA
			}
		}
	case "pull_request", "pull_request_review":
		var p struct {
			PullRequest json.RawMessage `json:"pull_request"`
		}
		if json.Unmarshal(body, &p) == nil && len(p.PullRequest) > 0 {
			h.Pull = pullOf(p.PullRequest, event == "pull_request")
		}
	}
	return h, true
}
