package server

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform"
	"github.com/versatile-sh/mitoshi/internal/platform/leader"
	"github.com/versatile-sh/mitoshi/internal/server/auditstream"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func auditStreams(cfg srvconfig.Config, secrets srvconfig.Secrets, st model.Store, log *slog.Logger) (*auditstream.Streamer, error) {
	if len(cfg.Audit.Streams) == 0 {
		return nil, nil
	}
	tail, ok := st.(store.AuditTail)
	if !ok {
		return nil, errors.New("audit.streams needs a store that keeps the audit log")
	}
	host := ""
	if u, err := url.Parse(cfg.PublicURL); err == nil {
		host = u.Host
	}
	return auditstream.New(auditstream.Options{
		Tail: tail, Specs: cfg.Audit.Streams, Server: host, Log: log,
		Token: func(id string) string { return secrets.AuditStreams[id].Get() },
		Note: func(ctx context.Context, action, detail string) {
			if err := st.Audit(ctx, model.AuditEntry{T: time.Now(), Actor: "system", Action: action, Detail: detail}); err != nil {
				log.Warn("audit failed", "action", action, "err", err.Error())
			}
		},
	})
}

func runAuditStreams(ctx context.Context, rt *platform.Runtime, streams *auditstream.Streamer) {
	if streams == nil {
		return
	}
	go streams.Watch(ctx)
	if rt == nil || rt.Elector == nil {
		_ = streams.Run(ctx)
		return
	}
	_ = rt.Elector.Run(ctx, leader.AuditStream, streams.Run)
}
