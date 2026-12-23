package srvconfig

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/ai/provider/builtin"
	"github.com/versatile-sh/mitoshi/internal/outbound"
	"github.com/versatile-sh/mitoshi/internal/redact"
)

// BuildAIProviders builds the configured providers; a missing key variable or an unknown kind fails start-up.
func BuildAIProviders(a policy.Operator, getenv func(string) string, log *slog.Logger) (*provider.Set, error) {
	builtin.Register()
	return provider.Build(a.Providers, provider.Deps{
		Getenv: getenv, Redact: redact.Redact, Log: log,
		HTTP: &http.Client{Timeout: 0, CheckRedirect: outbound.NoRedirect, Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 60 * time.Second,
			MaxIdleConnsPerHost: 8, IdleConnTimeout: 90 * time.Second,
		}},
	})
}
