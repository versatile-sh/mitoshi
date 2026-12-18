//go:build !unix

package sampler

import "github.com/versatile-sh/versatile-actions/internal/model"

func selfOverhead() *model.Overhead { return nil }
