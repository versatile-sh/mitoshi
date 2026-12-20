package github

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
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

// ValidActionRepo reports whether repo is owner/name in the character set of GitHub and not the reserved local owner.
func ValidActionRepo(repo string) bool {
	return actionRepo.MatchString(repo) && !strings.EqualFold(strings.SplitN(repo, "/", 2)[0], "local")
}

// ValidWorkflow reports whether w is a workflow id or a workflow file name.
func ValidWorkflow(w string) bool { return actionWorkflow.MatchString(w) }

// ValidSHA reports whether sha is a full lower-case commit id.
func ValidSHA(sha string) bool { return actionSHA.MatchString(sha) }

// ValidRef reports whether ref is a bare branch or tag name, or refs/heads/... or refs/tags/...; pull refs, "..", a leading dash, a trailing slash, "@{" and ".lock" are refused.
func ValidRef(ref string) bool {
	if !actionRef.MatchString(ref) || strings.HasPrefix(ref, "-") || strings.HasPrefix(ref, "/") || strings.HasSuffix(ref, "/") ||
		strings.Contains(ref, "..") || strings.Contains(ref, "@{") || strings.Contains(ref, "//") || strings.HasSuffix(ref, ".") {
		return false
	}
	if strings.HasPrefix(ref, "refs/") && !strings.HasPrefix(ref, "refs/heads/") && !strings.HasPrefix(ref, "refs/tags/") {
		return false
	}
	for _, part := range strings.Split(ref, "/") {
		if strings.HasSuffix(part, ".lock") || strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

// ValidInputs reports whether the workflow_dispatch inputs fit GitHub's limits and the accepted key set.
func ValidInputs(inputs map[string]string) bool {
	if len(inputs) > maxDispatchInputs {
		return false
	}
	for k, v := range inputs {
		if !actionInputKey.MatchString(k) || len(v) > maxInputValue {
			return false
		}
	}
	return true
}

// ValidReviewText reports whether a review comment, merge title or merge message fits the limit.
func ValidReviewText(text string, limit int) bool { return len(text) <= limit }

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
	if !ValidActionRepo(repo) {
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
	if !ValidWorkflow(workflow) || !ValidRef(ref) || !ValidInputs(inputs) {
		return ErrActionInput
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
	if number <= 0 || !ValidSHA(sha) || !ValidReviewText(comment, maxReviewBody) {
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
	if number <= 0 || !ValidSHA(req.SHA) || !ValidReviewText(req.Title, 256) || !ValidReviewText(req.Message, maxReviewBody) {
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

// RepoPermissions are the permissions GitHub reports for the token on a repository; a missing field is false.
type RepoPermissions struct {
	Admin    bool `json:"admin"`
	Maintain bool `json:"maintain"`
	Push     bool `json:"push"`
}

// CanWrite reports whether the token may push, the floor for runs, dispatch and review.
func (p RepoPermissions) CanWrite() bool { return p.Push }

// CanMerge reports whether the token may push and also maintain or administer the repository.
func (p RepoPermissions) CanMerge() bool { return p.Push && (p.Maintain || p.Admin) }

// RepoInfo is what a repository read says about merge methods and the permissions of the token that read it.
type RepoInfo struct {
	MergeMethods
	Permissions RepoPermissions `json:"permissions"`
}

// Repo reads the repository once with the client's token.
func (a ActionAdmin) Repo(ctx context.Context, repo string) (RepoInfo, error) {
	var info RepoInfo
	p, err := actionPath(repo, "")
	if err != nil {
		return info, err
	}
	err = a.C.GetJSON(ctx, p, &info)
	return info, err
}

// MergeMethods reads which merge methods the repository allows.
func (a ActionAdmin) MergeMethods(ctx context.Context, repo string) (MergeMethods, error) {
	info, err := a.Repo(ctx, repo)
	return info.MergeMethods, err
}

// PullState is the part of a pull request that gates a review or a merge.
type PullState struct {
	State          string
	Draft          bool
	HeadSHA        string
	MergeableState string
	Author         string
}

// Pull reads a pull request fresh from GitHub.
func (a ActionAdmin) Pull(ctx context.Context, repo string, number int) (PullState, error) {
	var raw struct {
		State          string `json:"state"`
		Draft          bool   `json:"draft"`
		MergeableState string `json:"mergeable_state"`
		Head           struct {
			SHA string `json:"sha"`
		} `json:"head"`
		User struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if number <= 0 {
		return PullState{}, ErrActionInput
	}
	p, err := actionPath(repo, "/pulls/"+strconv.Itoa(number))
	if err != nil {
		return PullState{}, err
	}
	if err := a.C.GetJSON(ctx, p, &raw); err != nil {
		return PullState{}, err
	}
	return PullState{State: raw.State, Draft: raw.Draft, HeadSHA: raw.Head.SHA, MergeableState: raw.MergeableState, Author: raw.User.Login}, nil
}

// IndependentApproval reports whether a person other than author, not a bot, holds a standing APPROVED review.
func (a ActionAdmin) IndependentApproval(ctx context.Context, repo string, number int, author string) (bool, error) {
	var reviews []struct {
		State string `json:"state"`
		User  struct {
			Login string `json:"login"`
			Type  string `json:"type"`
		} `json:"user"`
	}
	p, err := actionPath(repo, "/pulls/"+strconv.Itoa(number)+"/reviews?per_page=100")
	if err != nil {
		return false, err
	}
	if err := a.C.GetJSON(ctx, p, &reviews); err != nil {
		return false, err
	}
	last := map[string]string{}
	bots := map[string]bool{}
	for _, r := range reviews {
		login := strings.ToLower(r.User.Login)
		if r.State == "COMMENTED" || login == "" {
			continue
		}
		last[login] = r.State
		bots[login] = strings.EqualFold(r.User.Type, "Bot")
	}
	for login, state := range last {
		if state == "APPROVED" && !bots[login] && login != strings.ToLower(author) {
			return true, nil
		}
	}
	return false, nil
}

// Refusals the server makes before it sends a review or a merge; Code is a stable word and Status the HTTP status to answer with.
const (
	GateNotOpen      = "not_open"
	GateDraft        = "draft"
	GateHeadChanged  = "head_changed"
	GateBlocked      = "merge_blocked"
	GateConflicts    = "merge_conflicts"
	GateBehind       = "merge_behind"
	GateNotReady     = "merge_not_ready"
	GateSelfApproval = "self_approval"
)

// Gate is a refusal made from what GitHub reports about the pull request.
type Gate struct {
	Code   string
	Detail string
}

// Error implements error.
func (g *Gate) Error() string { return g.Code + ": " + g.Detail }

func gateOf(p PullState, sha string) *Gate {
	switch {
	case p.State != "open":
		return &Gate{GateNotOpen, "The pull request is " + p.State + "."}
	case p.Draft:
		return &Gate{GateDraft, "The pull request is a draft."}
	case p.HeadSHA != sha:
		return &Gate{GateHeadChanged, "The pull request changed since you looked at it; reload and review it again."}
	}
	return nil
}

// CheckApprove refuses a review of a closed or draft pull request, of a head that moved, and a self-approval by actor.
func (a ActionAdmin) CheckApprove(ctx context.Context, repo string, number int, sha, actor string) error {
	p, err := a.Pull(ctx, repo, number)
	if err != nil {
		return err
	}
	if g := gateOf(p, sha); g != nil && g.Code != GateDraft {
		return g
	}
	if actor != "" && strings.EqualFold(p.Author, actor) {
		return &Gate{GateSelfApproval, "You cannot approve your own pull request."}
	}
	return nil
}

// CheckMerge refuses a merge unless the pull request is open, ready, still at sha and mergeable (clean, has_hooks or unstable); the author needs an independent human approval.
func (a ActionAdmin) CheckMerge(ctx context.Context, repo string, number int, sha, actor string) error {
	p, err := a.Pull(ctx, repo, number)
	if err != nil {
		return err
	}
	if g := gateOf(p, sha); g != nil {
		return g
	}
	switch p.MergeableState {
	case "clean", "has_hooks", "unstable":
	case "blocked":
		return &Gate{GateBlocked, "Merge blocked: branch protection, a required review or a required check is not satisfied."}
	case "dirty":
		return &Gate{GateConflicts, "Merge blocked: the branch has conflicts with its base."}
	case "behind":
		return &Gate{GateBehind, "Merge blocked: the branch is behind its base; update it first."}
	default:
		return &Gate{GateNotReady, "GitHub has not finished computing mergeability; retry in a moment."}
	}
	if actor != "" && strings.EqualFold(p.Author, actor) {
		ok, err := a.IndependentApproval(ctx, repo, number, p.Author)
		if err != nil {
			return err
		}
		if !ok {
			return &Gate{GateSelfApproval, "You wrote this pull request; it needs an approval from another person before you merge it."}
		}
	}
	return nil
}
