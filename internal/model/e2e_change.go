package model

import "context"

// E2ETx is what one step on the browser results of a repository can read and write.
type E2ETx interface {
	PutE2E(ctx context.Context, rec E2ERecord) error
	E2ERuns(ctx context.Context, repo string, w E2EWindow) ([]E2ERunSummary, bool, error)
	E2EFacts(ctx context.Context, repo string, w E2EWindow) ([]E2ETestFact, bool, error)
}

// E2EStepper runs do as one step: no other step on the browser results of repo starts before it ends. A write is the last thing do may ask for.
type E2EStepper interface {
	E2EStep(ctx context.Context, repo string, do func(ctx context.Context, tx E2ETx) error) error
}
