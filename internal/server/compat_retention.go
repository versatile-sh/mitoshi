package server

import (
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/retention"
)

// Retention keeps the legacy spelling for files that move later.
type Retention = retention.Retention

// Sweeper keeps the legacy spelling for files that move later.
type Sweeper = retention.Sweeper

// SweepStatus keeps the legacy spelling for files that move later.
type SweepStatus = retention.SweepStatus

func days(n int) time.Duration { return retention.Days(n) }
