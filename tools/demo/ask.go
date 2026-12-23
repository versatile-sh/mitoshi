package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
)

const mostAsks = 1000

type unhurried struct{ context.Context }

func (unhurried) Deadline() (time.Time, bool) { return time.Time{}, true }

var noHurry context.Context = unhurried{context.Background()}

func asked(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(noHurry, method, "http://127.0.0.1/api/"+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func beforeAsk(n int) { time.Sleep(time.Duration(min(n, 100)) * time.Millisecond) }
