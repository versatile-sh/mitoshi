package github

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
)

// Merge methods GitHub accepts.
const (
	MergeMethodMerge  = "merge"
	MergeMethodSquash = "squash"
	MergeMethodRebase = "rebase"
)

const (
	maxDispatchInputs = 25
	maxInputValue     = 2000
	maxRefLen         = 255
	maxReviewBody     = 4000
)

var (
	actionRepo     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)
	actionWorkflow = regexp.MustCompile(`^([0-9]{1,18}|[A-Za-z0-9][A-Za-z0-9._-]{0,99}\.ya?ml)$`)
	actionRef      = regexp.MustCompile(`^[A-Za-z0-9._/@+-]{1,255}$`)
	actionInputKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)
	actionSHA      = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
)

// ErrActionInput marks a request the client refused before sending it.
var ErrActionInput = errors.New("github: invalid action input")

// MergeRequest is what a merge sends: the method, the head SHA the person saw and an optional commit message.
type MergeRequest struct {
	Method  string
	SHA     string
	Title   string
	Message string
}

// MergeResult is GitHub's answer to an accepted merge.
type MergeResult struct {
	SHA     string `json:"sha"`
	Merged  bool   `json:"merged"`
	Message string `json:"message"`
}

// MergeMethods lists the merge methods a repository allows.
type MergeMethods struct {
	Merge  bool `json:"allow_merge_commit"`
	Squash bool `json:"allow_squash_merge"`
	Rebase bool `json:"allow_rebase_merge"`
}

// Allowed lists the allowed methods in the order merge, squash, rebase; never nil.
func (m MergeMethods) Allowed() []string {
	out := []string{}
	if m.Merge {
		out = append(out, MergeMethodMerge)
	}
	if m.Squash {
		out = append(out, MergeMethodSquash)
	}
	if m.Rebase {
		out = append(out, MergeMethodRebase)
	}
	return out
}

// Allows reports whether method is allowed.
func (m MergeMethods) Allows(method string) bool {
	switch method {
	case MergeMethodMerge:
		return m.Merge
	case MergeMethodSquash:
		return m.Squash
	case MergeMethodRebase:
		return m.Rebase
	}
	return false
}

// ActionAdmin sends the write actions of a repository: rerun, cancel, dispatch, review and merge.
type ActionAdmin struct {
	C *Client
}

func actionPath(repo, tail string) (string, error) {
	if !actionRepo.MatchString(repo) {
		return "", ErrActionInput
	}
	return "/repos/" + repo + tail, nil
}

func (a ActionAdmin) runAction(ctx context.Context, repo string, runID int64, verb string) error {
	if runID <= 0 {
		return ErrActionInput
	}
	p, err := actionPath(repo, "/actions/runs/"+strconv.FormatInt(runID, 10)+"/"+verb)
	if err != nil {
		return err
	}
	return a.C.Send(ctx, http.MethodPost, p, nil, nil)
}

// Rerun starts a new attempt of every job of a finished run.
func (a ActionAdmin) Rerun(ctx context.Context, repo string, runID int64) error {
	return a.runAction(ctx, repo, runID, "rerun")
}

// RerunFailed starts a new attempt of the failed jobs of a finished run.
func (a ActionAdmin) RerunFailed(ctx context.Context, repo string, runID int64) error {
	return a.runAction(ctx, repo, runID, "rerun-failed-jobs")
}

// Cancel asks GitHub to cancel a run that is still going.
func (a ActionAdmin) Cancel(ctx context.Context, repo string, runID int64) error {
	return a.runAction(ctx, repo, runID, "cancel")
}

// Dispatch starts a workflow, named by id or file name, on ref with the workflow_dispatch inputs.
func (a ActionAdmin) Dispatch(ctx context.Context, repo, workflow, ref string, inputs map[string]string) error {
	if !actionWorkflow.MatchString(workflow) || !actionRef.MatchString(ref) || len(inputs) > maxDispatchInputs {
		return ErrActionInput
	}
	for k, v := range inputs {
		if !actionInputKey.MatchString(k) || len(v) > maxInputValue {
			return ErrActionInput
		}
	}
	p, err := actionPath(repo, "/actions/workflows/"+url.PathEscape(workflow)+"/dispatches")
	if err != nil {
		return err
	}
	body := map[string]any{"ref": ref}
	if len(inputs) > 0 {
		body["inputs"] = inputs
	}
	return a.C.Send(ctx, http.MethodPost, p, body, nil)
}

// Approve submits an APPROVE review pinned to the head commit the person saw.
func (a ActionAdmin) Approve(ctx context.Context, repo string, number int, sha, comment string) error {
	if number <= 0 || !actionSHA.MatchString(sha) || len(comment) > maxReviewBody {
		return ErrActionInput
	}
	p, err := actionPath(repo, "/pulls/"+strconv.Itoa(number)+"/reviews")
	if err != nil {
		return err
	}
	body := map[string]string{"event": "APPROVE", "commit_id": sha}
	if comment != "" {
		body["body"] = comment
	}
	return a.C.Send(ctx, http.MethodPost, p, body, nil)
}

// Merge merges a pull request only while its head is still req.SHA; GitHub enforces branch protection and answers 409 when the head moved.
func (a ActionAdmin) Merge(ctx context.Context, repo string, number int, req MergeRequest) (MergeResult, error) {
	var res MergeResult
	switch req.Method {
	case MergeMethodMerge, MergeMethodSquash, MergeMethodRebase:
	default:
		return res, ErrActionInput
	}
	if number <= 0 || !actionSHA.MatchString(req.SHA) || len(req.Title) > 256 || len(req.Message) > maxReviewBody {
		return res, ErrActionInput
	}
	p, err := actionPath(repo, "/pulls/"+strconv.Itoa(number)+"/merge")
	if err != nil {
		return res, err
	}
	body := map[string]string{"merge_method": req.Method, "sha": req.SHA}
	if req.Title != "" {
		body["commit_title"] = req.Title
	}
	if req.Message != "" {
		body["commit_message"] = req.Message
	}
	err = a.C.Send(ctx, http.MethodPut, p, body, &res)
	return res, err
}

// MergeMethods reads which merge methods the repository allows.
func (a ActionAdmin) MergeMethods(ctx context.Context, repo string) (MergeMethods, error) {
	var m MergeMethods
	p, err := actionPath(repo, "")
	if err != nil {
		return m, err
	}
	return m, a.C.GetJSON(ctx, p, &m)
}
