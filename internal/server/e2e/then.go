package e2e

import (
	"context"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Then hands every completed run to next once its reports were read; it must be called before Work.
func (s *Service) Then(next func(ctx context.Context, run model.Run)) { s.then = append(s.then, next) }

// Globs returns the patterns of the artifacts that may hold test reports.
func (s *Service) Globs() []string {
	if s.cfg.Globs == nil {
		return nil
	}
	return s.cfg.Globs()
}
