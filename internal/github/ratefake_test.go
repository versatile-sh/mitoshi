package github

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"time"
)

type rateServer struct {
	*httptest.Server
	mu        sync.Mutex
	limit     int
	remaining int
	n         int
}

func newRateServer(limit, remaining int) *rateServer {
	s := &rateServer{limit: limit, remaining: remaining}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.n++
		s.remaining--
		rem := s.remaining
		s.mu.Unlock()
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(rem))
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10))
		_, _ = w.Write([]byte(`{}`))
	}))
	return s
}

func (s *rateServer) hits() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n
}
