package main

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type pastStore interface {
	model.Store
	model.E2EStore
	model.E2EStepper
	model.QuarantineStore
}

type factsOnce struct {
	pastStore
	mu   sync.Mutex
	read map[string]factsRead
}

type factsRead struct {
	of   map[string][]model.E2ETestFact
	more bool
}

func newPastStore() (model.Store, error) {
	memory, err := store.OpenWith("memory", store.Options{})
	if err != nil {
		return nil, err
	}
	past, ok := memory.(pastStore)
	if !ok {
		return nil, fmt.Errorf("the store in memory keeps no browser results")
	}
	return &factsOnce{pastStore: past, read: map[string]factsRead{}}, nil
}

func (s *factsOnce) E2EFacts(ctx context.Context, repo string, w model.E2EWindow) ([]model.E2ETestFact, bool, error) {
	if len(w.Tests) != 1 {
		return s.pastStore.E2EFacts(ctx, repo, w)
	}
	test := w.Tests[0]
	w.Tests = nil
	key := fmt.Sprintf("%s %+v", repo, w)
	s.mu.Lock()
	defer s.mu.Unlock()
	facts, ok := s.read[key]
	if !ok {
		all, more, err := s.pastStore.E2EFacts(ctx, repo, w)
		if err != nil {
			return nil, false, err
		}
		facts = factsRead{of: map[string][]model.E2ETestFact{}, more: more}
		for _, f := range all {
			facts.of[f.Test.ID] = append(facts.of[f.Test.ID], f)
		}
		s.read[key] = facts
	}
	return slices.Clone(facts.of[test]), facts.more, nil
}

func (s *factsOnce) PutE2E(ctx context.Context, rec model.E2ERecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.read)
	return s.pastStore.PutE2E(ctx, rec)
}

func (s *factsOnce) E2EStep(ctx context.Context, repo string, do func(context.Context, model.E2ETx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.read)
	return s.pastStore.E2EStep(ctx, repo, do)
}
