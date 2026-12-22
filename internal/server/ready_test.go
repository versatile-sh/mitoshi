package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type pingStore struct {
	model.Store
	err error
}

func (p pingStore) Ping(context.Context) error { return p.err }

func TestHandleReady(t *testing.T) {
	cases := []struct {
		name  string
		store model.Store
		want  int
	}{
		{"store without ping", nil, http.StatusOK},
		{"ping ok", pingStore{}, http.StatusOK},
		{"ping fails", pingStore{err: errors.New("down")}, http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := &Server{deps: Deps{Store: c.store}}
			rec := httptest.NewRecorder()
			s.handleReady(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
			if rec.Code != c.want {
				t.Fatalf("status = %d, want %d", rec.Code, c.want)
			}
		})
	}
}

func TestHandleReadyAnswers503WhileDraining(t *testing.T) {
	s := &Server{deps: Deps{Store: pingStore{}}}
	s.Drain()
	rec := httptest.NewRecorder()
	s.handleReady(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

type countingStore struct {
	model.Store
	asked atomic.Int32
}

func (p *countingStore) Ping(context.Context) error { p.asked.Add(1); return nil }

func TestAFloodOfProbesAsksTheStoreOnce(t *testing.T) {
	t.Parallel()
	st := &countingStore{}
	s := &Server{deps: Deps{Store: st}}
	start := time.Now()
	var wg sync.WaitGroup
	for range 200 {
		wg.Go(func() {
			rec := httptest.NewRecorder()
			s.handleReady(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
			if rec.Code != http.StatusOK {
				t.Errorf("status = %d", rec.Code)
			}
		})
	}
	wg.Wait()
	if most := 1 + int32(time.Since(start)/readyFor); st.asked.Load() > most {
		t.Fatalf("the store was asked %d times, at most %d expected", st.asked.Load(), most)
	}
}
