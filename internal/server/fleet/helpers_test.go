package fleet

import (
	"context"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type fakeHub struct {
	mu      sync.Mutex
	touched []string
}

func newFakeHub() *fakeHub { return &fakeHub{} }

func (h *fakeHub) Runs(string) []model.RunSummary { return nil }

func (h *fakeHub) View(context.Context, string, int64, int) (model.RunView, error) {
	return model.RunView{}, nil
}

func (h *fakeHub) Subscribe(string, int64) (<-chan model.Event, func()) {
	return make(chan model.Event), func() {}
}

func (h *fakeHub) Ingest(model.RunRef, []model.Sample) error { return nil }

func (h *fakeHub) Touch(repo string, _ int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.touched = append(h.touched, repo)
}

type fakePoller struct {
	*fakeHub
	repo string
	ran  chan struct{}
}

func (p *fakePoller) Run(ctx context.Context) error {
	close(p.ran)
	<-ctx.Done()
	return ctx.Err()
}
