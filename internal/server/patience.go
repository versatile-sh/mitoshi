package server

import (
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/server/erasure"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const (
	mediaPatience       = 10 * time.Minute
	auditCheckPatience  = 5 * time.Minute
	auditExportPatience = 30 * time.Minute
	erasurePatience     = erasure.RunTimeout + time.Minute
)

var routePatience = map[string]time.Duration{
	"GET /api/stream":                httpx.Endless,
	"POST /api/assistant/chat":       policy.LongestTurn + time.Minute,
	"GET /api/run/e2e/media":         mediaPatience,
	"GET /api/run/e2e/replay":        mediaPatience,
	"GET /api/run/e2e/replay/page":   mediaPatience,
	"GET /api/run/e2e/replay/frame":  mediaPatience,
	"GET /api/run/e2e/replay/source": mediaPatience,
	"GET /api/admin/audit/verify":    auditCheckPatience,
	"GET /api/admin/audit/export":    auditExportPatience,
	"POST /api/admin/erasure/user":   erasurePatience,
	"POST /api/admin/erasure/repo":   erasurePatience,
	"POST /api/admin/erasure/org":    erasurePatience,
}
