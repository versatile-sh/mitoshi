package server

import (
	"context"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	_ model.UISource = (*rotating)(nil)
	_ model.UISource = sharedRotating{}
)

func (r *rotating) UIReport(ctx context.Context, run model.Run, globs []string) (model.UIReport, error) {
	src, _, err := r.of(ctx, run.Repo)
	if err != nil {
		return model.UIReport{}, err
	}
	return src.UIReport(ctx, run, globs)
}
