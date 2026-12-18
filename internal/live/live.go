// Package live polls runs adaptively and fans out RunView changes to subscribers.
package live

import (
	"context"
	"errors"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/engine"
	"github.com/versatile-sh/versatile-actions/internal/model"
)

// Options configures a Poller; zero durations mean the defaults.
type Options struct {
	Repos  []string
	Source model.Source
	Engine *engine.Engine
	Fast   time.Duration
	Slow   time.Duration
	Limit  int
}

// Poller keeps the runs of each repository and the views of watched runs current.
type Poller struct {
	opt Options
}

// New returns a Poller that does nothing until Run is called.
func New(opt Options) *Poller { return &Poller{opt: opt} }

// Run polls until ctx ends.
func (p *Poller) Run(ctx context.Context) error { return errors.New("live: not built yet") }

// Runs returns the latest runs list of repo.
func (p *Poller) Runs(repo string) []model.RunSummary { return nil }

// View returns the current view of a run and marks it watched.
func (p *Poller) View(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error) {
	return model.RunView{}, errors.New("live: not built yet")
}

// Subscribe streams events for repo, or for one run when id is not zero; call the func to stop.
func (p *Poller) Subscribe(repo string, id int64) (<-chan model.Event, func()) {
	ch := make(chan model.Event)
	return ch, func() {}
}

// Ingest adds pushed runner samples to a run and refreshes its view.
func (p *Poller) Ingest(ref model.RunRef, samples []model.Sample) {}

// Touch asks for an immediate refresh of a run, for example after a webhook.
func (p *Poller) Touch(repo string, id int64) {}
