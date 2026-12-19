package server

import (
	"context"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func TestServeHTTPDrainsBeforeClosing(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var drained atomic.Bool
	done := make(chan error, 1)
	go func() {
		done <- serveHTTPWith(ctx, http.NotFoundHandler(), ln, "", "", func() { drained.Store(true) }, 10*time.Millisecond)
	}()
	cancel()
	select {
	case err := <-done:
		if err != nil || !drained.Load() {
			t.Fatalf("err = %v drained = %v", err, drained.Load())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serveHTTP did not return")
	}
}
