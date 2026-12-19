package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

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
