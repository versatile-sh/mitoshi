package github

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	runsBeforePage = 20
	pullsPage      = 30
)

var _ model.E2EBaseSource = (*DiagSource)(nil)

type wireRunPulls struct {
	PullRequests []struct {
		Number int `json:"number"`
		Base   struct {
			Ref  string `json:"ref"`
			Repo struct {
				URL string `json:"url"`
			} `json:"repo"`
		} `json:"base"`
	} `json:"pull_requests"`
	HeadRepository struct {
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
	} `json:"head_repository"`
}

type wireRunPull struct {
	wirePR
	CreatedAt time.Time `json:"created_at"`
}

func (d *DiagSource) runs() *source { return &source{c: d.c, now: d.now} }

func (d *DiagSource) pulls() *prSource { return NewPRSource(d.c).(*prSource) }

// DefaultBranch returns the default branch of repo.
func (d *DiagSource) DefaultBranch(ctx context.Context, repo string) (string, error) {
	return d.pulls().DefaultBranch(ctx, repo)
}

// PullOfRun returns the pull request that run belongs to and the branch it goes into; false when it belongs to none.
// GitHub names no pull request in a run that came from a fork or whose pull request is closed, and then its head branch or its commit finds it.
func (d *DiagSource) PullOfRun(ctx context.Context, run model.Run) (model.RunPull, bool, error) {
	base, err := repoPath(run.Repo)
	if err != nil {
		return model.RunPull{}, false, err
	}
	var w wireRunPulls
	if err := d.c.GetJSON(ctx, base+"/actions/runs/"+strconv.FormatInt(run.ID, 10)+"/attempts/"+strconv.Itoa(max(run.Attempt, 1)), &w); err != nil {
		return model.RunPull{}, false, err
	}
	var named []model.RunPull
	for _, p := range w.PullRequests {
		if strings.HasSuffix(strings.ToLower(p.Base.Repo.URL), strings.ToLower("/repos/"+run.Repo)) {
			named = append(named, model.RunPull{Number: p.Number, Base: p.Base.Ref})
		}
	}
	if len(named) > 1 {
		def, err := d.DefaultBranch(ctx, run.Repo)
		if err != nil {
			return model.RunPull{}, false, err
		}
		if i := slices.IndexFunc(named, func(p model.RunPull) bool { return p.Base == def }); i >= 0 {
			return named[i], true, nil
		}
	}
	if len(named) > 0 {
		return named[0], true, nil
	}
	ctx = quietAfter(ctx, run)
	if strings.HasPrefix(run.Event, "pull_request") && w.HeadRepository.Owner.Login != "" {
		return d.pullOfHead(ctx, base, w.HeadRepository.Owner.Login, run)
	}
	return d.pullOfCommit(ctx, base, run)
}

func (d *DiagSource) pullOfHead(ctx context.Context, base, owner string, run model.Run) (model.RunPull, bool, error) {
	q := url.Values{"state": {"all"}, "head": {owner + ":" + run.Branch}, "sort": {"created"}, "direction": {"desc"}, "per_page": {strconv.Itoa(pullsPage)}}
	var list []wireRunPull
	if err := d.c.GetJSON(ctx, base+"/pulls?"+q.Encode(), &list); err != nil {
		return model.RunPull{}, false, err
	}
	i := slices.IndexFunc(list, func(p wireRunPull) bool { return p.Head.SHA == run.SHA })
	if i < 0 {
		i = slices.IndexFunc(list, func(p wireRunPull) bool { return !p.CreatedAt.After(run.CreatedAt) })
	}
	if i < 0 {
		return model.RunPull{}, false, nil
	}
	return model.RunPull{Number: list[i].Number, Base: list[i].Base.Ref}, true, nil
}

func (d *DiagSource) pullOfCommit(ctx context.Context, base string, run model.Run) (model.RunPull, bool, error) {
	if !commitRef.MatchString(run.SHA) {
		return model.RunPull{}, false, nil
	}
	var list []wireRunPull
	if err := d.c.GetJSON(ctx, base+"/commits/"+run.SHA+"/pulls", &list); err != nil {
		return model.RunPull{}, false, err
	}
	list = slices.DeleteFunc(list, func(p wireRunPull) bool { return p.Head.Ref != run.Branch })
	if len(list) == 0 {
		return model.RunPull{}, false, nil
	}
	i := max(0, slices.IndexFunc(list, func(p wireRunPull) bool { return p.State == model.PRStateOpen }))
	return model.RunPull{Number: list[i].Number, Base: list[i].Base.Ref}, true, nil
}

// RunsBefore returns up to 20 completed runs of the same workflow on branch that were created before run and started before it, newest first.
// The runs of pull requests are left out, because the head branch of a fork may have the name of the base branch.
func (d *DiagSource) RunsBefore(ctx context.Context, run model.Run, branch string) ([]model.Run, error) {
	q := url.Values{
		"branch": {branch}, "status": {string(model.StatusCompleted)}, "created": {"<" + run.CreatedAt.UTC().Format(time.RFC3339)}, "per_page": {strconv.Itoa(runsBeforePage)},
	}
	raw, err := d.sameWorkflow(quietAfter(ctx, run), run, q)
	if err != nil {
		return nil, err
	}
	var out []model.Run
	observed := d.now()
	for _, w := range raw {
		r := convertRun(w, observed)
		r.Repo = run.Repo
		started := r.CreatedAt
		if r.StartedAt != nil {
			started = *r.StartedAt
		}
		if r.ID != run.ID && r.Branch == branch && started.Before(run.CreatedAt) && model.RefClassOf(r, branch) != model.RefPR && !model.NeverRan(r.Conclusion) {
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, func(a, b model.Run) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func (d *DiagSource) sameWorkflow(ctx context.Context, run model.Run, q url.Values) ([]wireRun, error) {
	if run.WorkflowPath != "" {
		return d.runs().listRaw(ctx, run.Repo, workflowFile(run.WorkflowPath), q)
	}
	q.Set("per_page", strconv.Itoa(maxLimit))
	raw, err := d.runs().listRaw(ctx, run.Repo, "", q)
	return slices.DeleteFunc(raw, func(w wireRun) bool { return w.Name != run.Workflow }), err
}

// RunsOf returns the runs of one commit, at most 100, newest first.
func (d *DiagSource) RunsOf(ctx context.Context, repo, sha string) ([]model.Run, error) {
	raw, err := d.runs().listRaw(ctx, repo, "", url.Values{"head_sha": {sha}, "per_page": {strconv.Itoa(maxLimit)}})
	if err != nil {
		return nil, err
	}
	out := make([]model.Run, 0, len(raw))
	observed := d.now()
	for _, w := range raw {
		r := convertRun(w, observed)
		r.Repo = repo
		out = append(out, r)
	}
	return out, nil
}

// HeadOf returns the newest commit of a pull request, the one its runs are of.
func (d *DiagSource) HeadOf(ctx context.Context, repo string, pull int) (string, error) {
	pr, err := d.pulls().pullRequest(ctx, repo, pull)
	return pr.HeadSHA, err
}

// ChangedFiles returns the paths a pull request changes, with the old path of a renamed file; whole is false when GitHub lists more than it gives.
func (d *DiagSource) ChangedFiles(ctx context.Context, repo string, pull int) (paths []string, whole bool, err error) {
	got, err := d.pulls().PullRequestFiles(ctx, repo, pull, "")
	if err != nil {
		return nil, false, err
	}
	for _, f := range got.Files {
		paths = append(paths, f.Filename)
		if f.PreviousFilename != "" {
			paths = append(paths, f.PreviousFilename)
		}
	}
	return paths, !got.Truncated, nil
}
