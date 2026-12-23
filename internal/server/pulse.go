package server

import (
	"log/slog"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func newPulse(st model.Store, log *slog.Logger) *store.Pulse {
	return store.NewPulse(st, func(b store.Behind) {
		text := "no server had written to the database for more than ten minutes, as after a restore; every session ended, and an API token that was revoked since works again"
		if b.Certain {
			text = "the database is older than this server knows it, so it was brought back from a backup; every session ended, and an API token that was revoked since works again"
		}
		until := ""
		if !b.Until.IsZero() {
			until = b.Until.Format(time.RFC3339)
		}
		log.Warn(text, "until", until, "sessions_ended", b.Sessions, "tokens", store.NameTokens(b.Tokens), "directory_people", b.People, "see", "Backup and restore in docs/DEPLOY.md")
	})
}
