package model

import (
	"context"
	"time"
)

// PRFile is one changed file of a pull request; Patch is empty for binary or oversized files.
type PRFile struct {
	Filename         string `json:"filename"`
	Status           string `json:"status"`
	Additions        int    `json:"additions"`
	Deletions        int    `json:"deletions"`
	Changes          int    `json:"changes"`
	Patch            string `json:"patch,omitempty"`
	PatchTruncated   bool   `json:"patch_truncated,omitempty"`
	PreviousFilename string `json:"previous_filename,omitempty"`
}

// PRFiles is the body of GET /api/pr/files; Truncated says the file list hit the cap.
type PRFiles struct {
	HeadSHA   string   `json:"head_sha"`
	Files     []PRFile `json:"files"`
	Truncated bool     `json:"truncated"`
}

// PRIssueRef is an issue a pull request closes on merge.
type PRIssueRef struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	State  string `json:"state"`
	URL    string `json:"url"`
}

// PRReview is the latest review of one reviewer.
type PRReview struct {
	Author string `json:"author"`
	State  string `json:"state"`
}

// PRLabel is one label of a pull request; Color is six hex digits without the hash.
type PRLabel struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

// PRContext is the body of GET /api/pr/context; Available is false when the host cannot answer.
type PRContext struct {
	Available      bool         `json:"available"`
	ReviewDecision string       `json:"review_decision,omitempty"`
	Mergeable      string       `json:"mergeable,omitempty"`
	MergeState     string       `json:"merge_state,omitempty"`
	Closing        []PRIssueRef `json:"closing"`
	Reviews        []PRReview   `json:"reviews"`
	Body           string       `json:"body,omitempty"`
	BodyTruncated  bool         `json:"body_truncated,omitempty"`
	BodyHTML       string       `json:"body_html,omitempty"`
	Labels         []PRLabel    `json:"labels"`
	Commits        int          `json:"commits,omitempty"`
	Additions      int          `json:"additions,omitempty"`
	Deletions      int          `json:"deletions,omitempty"`
	ChangedFiles   int          `json:"changed_files,omitempty"`
	CreatedAt      *time.Time   `json:"created_at,omitempty"`
}

// WorkflowFile is the body of GET /api/run/workflow.
type WorkflowFile struct {
	Path      string `json:"path"`
	SHA       string `json:"sha"`
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
	URL       string `json:"url,omitempty"`
}

// PRFilesSource reads the changed files of a pull request; head, when set, lets a cached answer skip the upstream read.
type PRFilesSource interface {
	PullRequestFiles(ctx context.Context, repo string, number int, head string) (PRFiles, error)
}

// PRContextSource reads the closing issues and the review state of a pull request.
type PRContextSource interface {
	PullRequestContext(ctx context.Context, repo string, number int) (PRContext, error)
}

// RepoWorkflow is one workflow of a repository as the provider registers it; State is "active" or a disabled reason.
type RepoWorkflow struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	State    string `json:"state"`
	Disabled bool   `json:"disabled"`
}

// RepoWorkflowSource lists the workflows registered on a repository, including the disabled ones.
type RepoWorkflowSource interface {
	RepoWorkflows(ctx context.Context, repo string) ([]RepoWorkflow, error)
}
