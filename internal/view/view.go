// Package view derives the RunView the dashboard and agents read from a run, its history, samples and findings.
package view

import "github.com/versatile-sh/versatile-actions/internal/model"

// Build computes the RunView of in.Run.
func Build(in model.Input, findings []model.Finding) model.RunView { return model.RunView{Run: in.Run} }
