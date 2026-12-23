package live

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
)

var servedInMemory atomic.Int64

type inMemory struct{ http.Handler }

func (m inMemory) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, req)
	res := rec.Result()
	res.Request = req
	return res, nil
}

func serveInMemory(h http.HandlerFunc) (url string) {
	scheme := fmt.Sprintf("inmemory%d", servedInMemory.Add(1))
	http.DefaultTransport.(*http.Transport).RegisterProtocol(scheme, inMemory{h})
	return scheme + "://api"
}
