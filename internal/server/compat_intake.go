package server

import (
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/server/intake"
)

const (
	maxIngestBody    = intake.MaxIngestBody
	maxIngestSamples = intake.MaxIngestSamples
	maxWebhookBody   = intake.MaxWebhookBody
	// LocalWebhookSecretEnv keeps the legacy spelling for files that move later.
	LocalWebhookSecretEnv = intake.LocalWebhookSecretEnv
)

type hookApplier = intake.HookApplier

func localWebhookSecret(getenv func(string) string) []byte { return intake.LocalWebhookSecret(getenv) }

func withTuning(o live.Options, p config.Polling) live.Options { return intake.WithTuning(o, p) }
