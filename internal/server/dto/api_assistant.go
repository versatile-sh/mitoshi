package dto

import "github.com/versatile-sh/mitoshi/internal/config"

// FeaturesView is the feature set served to the UI, plus whether the AI assistant is on.
type FeaturesView struct {
	config.Features
	AI bool `json:"ai,omitempty"`
}
