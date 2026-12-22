package server

import (
	"context"
	"errors"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	_ model.PRDetailSource  = (*rotating)(nil)
	_ model.PRFilesSource   = (*rotating)(nil)
	_ model.PRContextSource = (*rotating)(nil)
	_ model.PRRunsSource    = (*rotating)(nil)
)

func pullsAs[T any](ctx context.Context, r *rotating, repo string) (T, error) {
	var none T
	p, err := r.prSource(ctx, repo)
	if err != nil {
		return none, err
	}
	src, ok := p.(T)
	if !ok {
		return none, errors.New("pull request read unavailable")
	}
	return src, nil
}

func (r *rotating) PullRequestDetail(ctx context.Context, repo string, number int) (model.PRSummary, []model.Check, error) {
	src, err := pullsAs[model.PRDetailSource](ctx, r, repo)
	if err != nil {
		return model.PRSummary{}, nil, err
	}
	return src.PullRequestDetail(ctx, repo, number)
}

func (r *rotating) PullRequestFiles(ctx context.Context, repo string, number int, head string) (model.PRFiles, error) {
	src, err := pullsAs[model.PRFilesSource](ctx, r, repo)
	if err != nil {
		return model.PRFiles{}, err
	}
	return src.PullRequestFiles(ctx, repo, number, head)
}

func (r *rotating) PullRequestContext(ctx context.Context, repo string, number int) (model.PRContext, error) {
	src, err := pullsAs[model.PRContextSource](ctx, r, repo)
	if err != nil {
		return model.PRContext{}, err
	}
	return src.PullRequestContext(ctx, repo, number)
}

func (r *rotating) PullRequestBranch(ctx context.Context, repo string, number int) (model.PRBranch, error) {
	src, err := pullsAs[model.PRRunsSource](ctx, r, repo)
	if err != nil {
		return model.PRBranch{}, err
	}
	return src.PullRequestBranch(ctx, repo, number)
}

func (r *rotating) CommitRuns(ctx context.Context, repo, sha string) ([]model.Run, error) {
	src, err := pullsAs[model.PRRunsSource](ctx, r, repo)
	if err != nil {
		return nil, err
	}
	return src.CommitRuns(ctx, repo, sha)
}
