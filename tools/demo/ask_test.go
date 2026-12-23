package main

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"
)

func TestAnAnswerIsAskedForUntilItIsWhole(t *testing.T) {
	t.Parallel()
	const whole = `{"pending":0}`
	for _, open := range []string{
		`{"pending":1}`, `{"reading":2}`, `{"looking":1}`, `{"coverage":{"pending":3}}`, `{"reads":{"pending":1}}`, `{"pull_reads":{"pending":1}}`, `{"usage_reads":{"pending":1}}`,
	} {
		asks := 0
		g := &writer{handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			answer := open
			if asks++; asks > 2 {
				answer = whole
			}
			_, _ = io.WriteString(w, answer)
		})}
		if got := g.get("any"); g.err != nil || string(got) != whole || asks != 3 {
			t.Errorf("after %s the generator took %s with %d asks, error %v", open, got, asks, g.err)
		}
	}
}

func TestNoTimeLimitOfTheServerCutsAnAnswer(t *testing.T) {
	t.Parallel()
	g := &writer{handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), -time.Second)
		defer cancel()
		if err := ctx.Err(); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `{}`)
	})}
	if got := g.get("any"); g.err != nil || string(got) != `{}` {
		t.Errorf("the answer is %q, error %v", got, g.err)
	}
}
