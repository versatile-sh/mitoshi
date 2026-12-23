package api

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

const maxWorkflowBytes = 256 << 10

var headSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (s *Handlers) prTarget(w http.ResponseWriter, r *http.Request) (repo string, number int, ok bool) {
	q := r.URL.Query()
	repo = q.Get("repo")
	if !s.Authorize(w, r, repo, rbac.ActionReadRuns, guard.ReadSource) {
		return "", 0, false
	}
	number, err := strconv.Atoi(q.Get("number"))
	if err != nil || number <= 0 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid number")
		return "", 0, false
	}
	return repo, number, true
}

// PRFiles serves the changed files of a pull request with their patches.
func (s *Handlers) PRFiles(w http.ResponseWriter, r *http.Request) {
	repo, number, ok := s.prTarget(w, r)
	if !ok {
		return
	}
	src, _ := s.prSource(repo).(model.PRFilesSource)
	if src == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	head := r.URL.Query().Get("head")
	if head != "" && !headSHA.MatchString(head) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid head")
		return
	}
	out, err := src.PullRequestFiles(r.Context(), repo, number, head)
	if err != nil {
		s.log.WarnContext(r.Context(), "pull request files failed", "repo", repo, "number", number, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "pull request files unavailable")
		return
	}
	out.Freshness = freshness(r.Context())
	httpx.WriteJSON(w, http.StatusOK, out)
}

// PRContext serves the issues a pull request closes and its review state.
func (s *Handlers) PRContext(w http.ResponseWriter, r *http.Request) {
	repo, number, ok := s.prTarget(w, r)
	if !ok {
		return
	}
	src, _ := s.prSource(repo).(model.PRContextSource)
	if src == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	out, err := src.PullRequestContext(r.Context(), repo, number)
	if err != nil {
		s.log.WarnContext(r.Context(), "pull request context failed", "repo", repo, "number", number, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "pull request context unavailable")
		return
	}
	out.Freshness = freshness(r.Context())
	httpx.WriteJSON(w, http.StatusOK, out)
}

func runHost(run model.Run) string {
	u, err := url.Parse(run.URL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func blobURL(run model.Run, path string) string {
	host := runHost(run)
	if host == "" || path == "" || run.SHA == "" {
		return ""
	}
	parts := strings.Split(path, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return host + "/" + run.Repo + "/blob/" + run.SHA + "/" + strings.Join(parts, "/")
}

func workflowURL(run model.Run) string { return blobURL(run, run.WorkflowPath) }

// RunWorkflow serves the workflow file of a run at the commit it ran on.
func (s *Handlers) RunWorkflow(w http.ResponseWriter, r *http.Request) {
	v, ok := s.viewOfPlan(w, r, rbac.ActionReadRuns, guard.ReadSource)
	if !ok {
		return
	}
	wt, _ := s.deps.Workflows.(model.WorkflowTextSource)
	if wt == nil || (s.opt.LocalRuns && sources.IsLocalRepo(v.Run.Repo)) || v.Run.WorkflowPath == "" {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	text, err := wt.WorkflowText(r.Context(), v.Run)
	if err != nil {
		s.log.WarnContext(r.Context(), "workflow text failed", "repo", v.Run.Repo, "run", v.Run.ID, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "workflow file unavailable")
		return
	}
	out := model.WorkflowFile{Path: v.Run.WorkflowPath, SHA: v.Run.SHA, Text: text, URL: workflowURL(v.Run)}
	if len(text) > maxWorkflowBytes {
		cut := text[:maxWorkflowBytes]
		if i := strings.LastIndexByte(cut, '\n'); i > 0 {
			cut = cut[:i]
		}
		out.Text, out.Truncated = cut, true
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
