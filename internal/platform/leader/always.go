package leader

import (
	"context"
	"time"
)

type alwaysLease struct{ never chan struct{} }

func (a alwaysLease) lost() <-chan struct{} { return a.never }
func (alwaysLease) release()                {}

// Always is the elector of single-process deployments: this process leads every role.
type Always struct{ *core }

// NewAlways returns an elector that always leads; retry is the pause before a role whose duty returned runs again, five seconds when zero.
func NewAlways(retry time.Duration, onError func(Role, error)) *Always {
	acquire := func(context.Context, Role) (lease, bool, error) {
		return alwaysLease{never: make(chan struct{})}, true, nil
	}
	return &Always{core: newCore(retry, acquire, onError)}
}
