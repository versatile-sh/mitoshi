package card

import (
	"image/color"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	ground    = hex24(0x010101)
	bright    = hex24(0xf0f0f2)
	soft      = hex24(0xdadadd)
	muted     = hex24(0x95969d)
	hairline  = hex24(0x1f1f21)
	brand     = hex24(0xbaa1ff)
	brandLine = hex24(0x8b5cf6)

	passed  = state{"Passed", iconCheck, hex24(0x45b36b)}
	failed  = state{"Failed", iconCross, hex24(0xf7616c)}
	expired = state{"Timed out", iconClock, hex24(0xf7616c)}
	running = state{"Running", iconSpin, hex24(0x4fa8ff)}
	queued  = state{"Queued", iconClock, hex24(0xe5ab3a)}
	waiting = state{"Waiting", iconClock, hex24(0xe5ab3a)}
	stopped = state{"Cancelled", iconSlash, muted}
	skipped = state{"Skipped", iconSlash, muted}
	ended   = state{"Finished", iconCheck, muted}

	merged = state{"Merged", iconMerge, brand}
	closed = state{"Closed", iconPull, muted}
	draft  = state{"Draft", iconPull, muted}
	opened = state{"Open", iconPull, soft}

	healthy = state{"Healthy", iconCheck, passed.ink}
	shaky   = state{"Needs attention", iconAlert, waiting.ink}
	failing = state{"Failing", iconCross, failed.ink}
	unknown = state{"Not enough data", iconClock, muted}
)

type state struct {
	word string
	icon icon
	ink  color.RGBA
}

func stateOf(status model.Status, end model.Conclusion) state {
	switch status {
	case model.StatusInProgress:
		return running
	case model.StatusWaiting:
		return waiting
	case model.StatusCompleted:
		return stateAtEnd(end)
	}
	return queued
}

func stateAtEnd(end model.Conclusion) state {
	switch end {
	case model.ConclusionSuccess:
		return passed
	case model.ConclusionFailure, "startup_failure":
		return failed
	case model.ConclusionTimedOut:
		return expired
	case model.ConclusionCancelled:
		return stopped
	case model.ConclusionSkipped:
		return skipped
	case model.ConclusionActionRequired:
		return waiting
	}
	return ended
}

func broke(end model.Conclusion) bool {
	return end == model.ConclusionFailure || end == model.ConclusionTimedOut || end == "startup_failure"
}
