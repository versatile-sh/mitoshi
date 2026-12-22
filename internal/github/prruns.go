package github

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const branchRunsPage = 100

var _ model.PRRunsSource = (*prSource)(nil)

type wireBranchRun struct {
	wireRun
	HeadRepository struct {
		FullName string `json:"full_name"`
	} `json:"head_repository"`
	HeadCommit struct {
		Message string `json:"message"`
	} `json:"head_commit"`
}

func (p *prSource) runsWhere(ctx context.Context, repo string, q url.Values) ([]wireBranchRun, int, error) {
	root, err := repoPath(repo)
	if err != nil {
		return nil, 0, err
	}
	q.Set("per_page", strconv.Itoa(branchRunsPage))
	var out struct {
		Total int             `json:"total_count"`
		Runs  []wireBranchRun `json:"workflow_runs"`
	}
	if err := p.c.GetJSON(ctx, root+"/actions/runs?"+q.Encode(), &out); err != nil {
		return nil, 0, err
	}
	return out.Runs, out.Total, nil
}

func (p *prSource) convertBranchRun(repo string, w wireBranchRun) model.Run {
	r := convertRun(w.wireRun, p.now())
	r.Repo = repo
	return r
}

func newestRunFirst(a, b model.Run) int {
	return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(b.ID, a.ID))
}

// PullRequestBranch reads the newest runs of the branch of a pull request in one request after the pull request itself, without those of the same branch name in another fork.
// The runs of a closed pull request that have all ended are checked once an hour until it is opened again.
func (p *prSource) PullRequestBranch(ctx context.Context, repo string, number int) (model.PRBranch, error) {
	pr, err := p.readPR(ctx, repo, number)
	if err != nil {
		return model.PRBranch{}, err
	}
	raw, total, err := p.runsOfBranch(ctx, repo, pr)
	if err != nil {
		return model.PRBranch{}, err
	}
	out := model.PRBranch{Name: pr.Head.Ref, HeadSHA: pr.Head.SHA, Runs: []model.Run{}, Subjects: map[string]string{}, More: total > len(raw)}
	for _, w := range raw {
		if !strings.EqualFold(w.HeadRepository.FullName, pr.Head.Repo.FullName) {
			continue
		}
		subject, _, _ := strings.Cut(w.HeadCommit.Message, "\n")
		out.Subjects[w.HeadSHA] = strings.TrimSpace(subject)
		out.Runs = append(out.Runs, p.convertBranchRun(repo, w))
	}
	slices.SortFunc(out.Runs, newestRunFirst)
	return out, nil
}

func (p *prSource) runsOfBranch(ctx context.Context, repo string, pr wirePR) ([]wireBranchRun, int, error) {
	q := url.Values{"branch": {pr.Head.Ref}}
	if pr.State != "closed" || pr.ClosedAt == nil {
		return p.runsWhere(ctx, repo, q)
	}
	raw, total, err := p.runsWhere(quietSince(ctx, *pr.ClosedAt), repo, q)
	goesOn := slices.ContainsFunc(raw, func(w wireBranchRun) bool { return model.Status(w.Status) != model.StatusCompleted })
	if goesOn && p.c.modeOf(ctx) == modeStale {
		return p.runsWhere(ctx, repo, q)
	}
	return raw, total, err
}

// CommitRuns reads the runs of one commit, newest first, in one request.
func (p *prSource) CommitRuns(ctx context.Context, repo, sha string) ([]model.Run, error) {
	raw, _, err := p.runsWhere(ctx, repo, url.Values{"head_sha": {sha}})
	if err != nil {
		return nil, err
	}
	out := make([]model.Run, 0, len(raw))
	for _, w := range raw {
		out = append(out, p.convertBranchRun(repo, w))
	}
	slices.SortFunc(out, newestRunFirst)
	return out, nil
}
