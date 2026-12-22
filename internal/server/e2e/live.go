package e2e

import (
	"context"

	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// LiveReport is Report with the machines that already reported while the run still goes; live is what the samplers of its jobs sent.
func (s *Service) LiveReport(ctx context.Context, run model.Run, live []model.JobTests) (model.E2ERunReport, error) {
	rep, rec, err := s.report(ctx, run)
	if err == nil && rec != nil && run.Status != model.StatusCompleted {
		rep.Machines = e2estats.Machines(*rec, live)
	}
	return rep, err
}
