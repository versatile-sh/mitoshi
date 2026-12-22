package e2e

import (
	"context"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Failures lists the stored results of one repository with the causes of their failures, newest first.
func (s *Service) Failures(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ERunFailures, bool, error) {
	if s.store == nil {
		return nil, false, nil
	}
	return s.store.E2EFailures(ctx, repo, w)
}
