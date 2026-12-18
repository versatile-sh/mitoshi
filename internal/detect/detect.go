// Package detect holds the deterministic detectors of versatile-actions and their default configuration.
package detect

import "github.com/versatile-sh/versatile-actions/internal/model"

// All returns every built-in detector in a stable order.
func All() []model.Detector { return nil }

// DefaultConfig returns the documented default thresholds and prices.
func DefaultConfig() model.Config { return model.Config{} }
