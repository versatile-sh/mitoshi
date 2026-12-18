package server

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/ai/provider/builtin"
	"github.com/versatile-sh/mitoshi/internal/report"
)

// AIConfig is the assistant block of the server file; provider keys are environment variable names, never values.
type AIConfig struct {
	Enabled   bool              `json:"enabled"`
	Providers []provider.Entry  `json:"providers"`
	Default   AIDefaultSelector `json:"default"`
}

// AIDefaultSelector names the provider, models and effort a turn uses unless the org setting narrows them.
type AIDefaultSelector struct {
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	Effort    string `json:"effort"`
	FastModel string `json:"fast_model"`
}

var aiEfforts = []string{"low", "medium", "high", "xhigh", "max"}

func (a AIConfig) validate() error {
	if !a.Enabled && len(a.Providers) == 0 {
		return nil
	}
	builtin.Register()
	if err := provider.Validate(a.Providers); err != nil {
		return err
	}
	if !a.Enabled {
		return nil
	}
	if len(a.Providers) == 0 {
		return errors.New("config: ai.providers is empty while ai.enabled is true")
	}
	d := a.Default
	var chosen *provider.Entry
	for i := range a.Providers {
		if a.Providers[i].ID == d.Provider {
			chosen = &a.Providers[i]
		}
	}
	if chosen == nil {
		return fmt.Errorf("config: ai.default.provider %q is not in ai.providers", d.Provider)
	}
	if !slices.Contains(chosen.Models, d.Model) {
		return fmt.Errorf("config: ai.default.model %q is not listed in provider %s", d.Model, chosen.ID)
	}
	if d.FastModel != "" && !slices.Contains(chosen.Models, d.FastModel) {
		return fmt.Errorf("config: ai.default.fast_model %q is not listed in provider %s", d.FastModel, chosen.ID)
	}
	if d.Effort != "" && !slices.Contains(aiEfforts, d.Effort) {
		return errors.New("config: ai.default.effort must be low, medium, high, xhigh or max")
	}
	return nil
}

// BuildProviders builds the configured providers; a missing key variable or an unknown kind fails start-up.
func (a AIConfig) BuildProviders(getenv func(string) string, log *slog.Logger) (*provider.Set, error) {
	builtin.Register()
	return provider.Build(a.Providers, provider.Deps{
		Getenv: getenv, Redact: report.Redact, Log: log,
		HTTP: &http.Client{Timeout: 0, Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 60 * time.Second,
			MaxIdleConnsPerHost: 8, IdleConnTimeout: 90 * time.Second,
		}},
	})
}
