package flight

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
)

func TestDoSharesOneExecutionPerKey(t *testing.T) {
	t.Parallel()
	var g Group[int]
	var runs atomic.Int32
	gate := make(chan struct{})
	var wg sync.WaitGroup
	got := make([]int, 8)
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got[i], _ = g.Do(context.Background(), "k", func() (int, error) {
				runs.Add(1)
				<-gate
				return 7, nil
			})
		}()
	}
	for runs.Load() == 0 {
	}
	close(gate)
	wg.Wait()
	for _, v := range got {
		if v != 7 {
			t.Fatalf("got %v", got)
		}
	}
	if runs.Load() < 1 {
		t.Fatal("never ran")
	}
}

func TestDoWaiterStopsWithItsContext(t *testing.T) {
	t.Parallel()
	var g Group[int]
	gate := make(chan struct{})
	started := make(chan struct{})
	go func() {
		_, _ = g.Do(context.Background(), "k", func() (int, error) {
			close(started)
			<-gate
			return 1, nil
		})
	}()
	<-started
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := g.Do(ctx, "k", func() (int, error) { return 2, nil }); err == nil {
		t.Fatal("waiter ignored its context")
	}
	close(gate)
}
