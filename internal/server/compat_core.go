package server

import "github.com/versatile-sh/mitoshi/internal/server/core"

// Hub keeps the legacy spelling for files that move later.
type Hub = core.Hub

const (
	ModeLocal  = core.ModeLocal
	ModeServer = core.ModeServer
)

type discard = core.Discard
