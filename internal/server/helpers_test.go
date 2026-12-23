package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type ingestCall struct {
	ref     model.RunRef
	samples []model.Sample
}

type fakeHub struct {
	mu        sync.Mutex
	runs      map[string][]model.RunSummary
	views     map[int64]model.RunView
	view      model.RunView
	viewErr   error
	events    chan model.Event
	cancelled chan struct{}
	once      sync.Once
	ingested  []ingestCall
	ingestErr error
	touched   []string
	batches   []model.TestBatch
	testsErr  error
	liveTests []model.JobTests
}

func newFakeHub() *fakeHub {
	return &fakeHub{
		runs:      map[string][]model.RunSummary{},
		events:    make(chan model.Event, 8),
		cancelled: make(chan struct{}),
	}
}

func (h *fakeHub) Runs(repo string) []model.RunSummary {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.runs[repo]
}

func (h *fakeHub) View(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error) {
	if v, ok := h.views[id]; ok {
		return v, nil
	}
	return h.view, h.viewErr
}

func (h *fakeHub) Subscribe(repo string, id int64) (<-chan model.Event, func()) {
	return h.events, func() { h.once.Do(func() { close(h.cancelled) }) }
}

func (h *fakeHub) Ingest(ref model.RunRef, samples []model.Sample) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ingestErr != nil {
		return h.ingestErr
	}
	h.ingested = append(h.ingested, ingestCall{ref, samples})
	return nil
}

func (h *fakeHub) Touch(repo string, id int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.touched = append(h.touched, repo)
}

func (h *fakeHub) touchedCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.touched)
}

type fakeStore struct {
	model.Store
	mu       sync.Mutex
	samples  map[int64][]model.Sample
	audits   []model.AuditEntry
	auditErr error
	runs     []model.Run
	quar     model.QuarantineStore
	tok      model.TokenStore
}

func (s *fakeStore) quarantine() model.QuarantineStore {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.quar == nil {
		mem, err := store.Open("memory")
		if err != nil {
			panic(err)
		}
		s.quar = mem.(model.QuarantineStore)
	}
	return s.quar
}

func (s *fakeStore) ListQuarantine(ctx context.Context, repo string) ([]model.QuarantineEntry, error) {
	return s.quarantine().ListQuarantine(ctx, repo)
}

func (s *fakeStore) PutQuarantine(ctx context.Context, e model.QuarantineEntry) (bool, error) {
	return s.quarantine().PutQuarantine(ctx, e)
}

func (s *fakeStore) DeleteQuarantine(ctx context.Context, repo, suite, name string) (bool, error) {
	return s.quarantine().DeleteQuarantine(ctx, repo, suite, name)
}

func (s *fakeStore) Samples(ctx context.Context, ref model.RunRef) (map[int64][]model.Sample, error) {
	return s.samples, nil
}

func (s *fakeStore) PutSamples(ctx context.Context, ref model.RunRef, in []model.Sample) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.samples == nil {
		s.samples = map[int64][]model.Sample{}
	}
	for _, x := range in {
		s.samples[x.JobID] = append(s.samples[x.JobID], x)
	}
	return nil
}

func (s *fakeStore) Audit(ctx context.Context, e model.AuditEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.auditErr != nil {
		return s.auditErr
	}
	s.audits = append(s.audits, e)
	return nil
}

func (s *fakeStore) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	return s.runs, nil
}

func (s *fakeStore) auditActions() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.audits))
	for _, a := range s.audits {
		out = append(out, a.Action)
	}
	return out
}

var testUI = fstest.MapFS{
	"index.html":    {Data: []byte("<!doctype html><title>va</title>")},
	"assets/app.js": {Data: []byte("console.log(1)")},
	"assets/a.css":  {Data: []byte("body{}")},
}

func newTestServer(t *testing.T, hub *fakeHub, st model.Store, opt Options) *Server {
	t.Helper()
	if opt.Repos == nil {
		opt.Repos = []string{"o/r"}
	}
	deps := Deps{Hub: hub, UI: testUI, Now: func() time.Time { return time.Unix(1700000000, 0) }}
	if st != nil {
		deps.Store = st
	}
	s := New(deps, opt)
	t.Cleanup(func() {
		if n := s.metrics.OutOfReach.Load(); n != 0 {
			t.Errorf("%d reads or writes of a request went to a repository or tenant that no check had allowed", n)
		}
	})
	return s
}

func do(h http.Handler, method, target string, mutate func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if mutate != nil {
		mutate(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func (s *Server) resyncAPI() {
	*s.api = *s.newAPI()
	*s.mcpH = *s.newMCP()
	*s.aiH = *s.newAI()
	*s.followH = *s.newFollowAPI()
	*s.streamH = *s.newStream()
}
