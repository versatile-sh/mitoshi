package server

import (
	"context"
	"errors"
	"fmt"

	"github.com/versatile-sh/mitoshi/internal/platform/blob"
)

const auditBlobPresign = "blob.presign"

// PresignBlob returns a short-lived download URL for key when the store can sign and size is above the proxy limit, and records the signing in the audit log. The caller must have authorized actor to read repo before calling it.
func (s *Server) PresignBlob(ctx context.Context, actor, repo, key string, size int64, opt blob.PresignOptions) (string, bool) {
	p := s.deps.Platform
	if p == nil || p.Blobs == nil || size <= p.Presign.ProxyMaxBytes {
		return "", false
	}
	if err := s.auditW.Err(ctx, actor, auditBlobPresign, repo, fmt.Sprintf("key=%s ttl_s=%d size=%d", key, int(p.Presign.TTL.Seconds()), size)); err != nil {
		return "", false
	}
	u, err := p.Blobs.Presign(ctx, key, p.Presign.TTL, opt)
	if err != nil {
		if !errors.Is(err, blob.ErrUnsupported) {
			s.log.WarnContext(ctx, "presign failed", "repo", repo, "err", err.Error())
		}
		return "", false
	}
	return u, true
}
