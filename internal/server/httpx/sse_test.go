package httpx

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type callers chan net.Conn

func (l callers) Accept() (net.Conn, error) {
	if c, ok := <-l; ok {
		return c, nil
	}
	return nil, net.ErrClosed
}

func (callers) Close() error   { return nil }
func (callers) Addr() net.Addr { return &net.TCPAddr{} }

func onBothProtocols(t *testing.T, read func(t *testing.T, resp *http.Response), stream func(t *testing.T, sse *SSEWriter)) {
	t.Helper()
	one, two := new(http.Protocols), new(http.Protocols)
	one.SetHTTP1(true)
	two.SetUnencryptedHTTP2(true)
	for name, protocol := range map[string]*http.Protocols{"HTTP/1.1": one, "HTTP/2.0": two} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				l := make(callers, 1)
				srv := &http.Server{WriteTimeout: 30 * time.Second, Protocols: protocol, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					sse := NewSSE(w)
					stream(t, sse)
				})}
				go func() { _ = srv.Serve(l) }()
				client := &http.Transport{Protocols: protocol, DialContext: func(context.Context, string, string) (net.Conn, error) {
					near, far := net.Pipe()
					l <- far
					return near, nil
				}}
				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://mitoshi.test/", nil)
				if err != nil {
					t.Fatal(err)
				}
				resp, err := client.RoundTrip(req)
				if err != nil {
					t.Fatal(err)
				}
				if resp.Proto != name {
					t.Errorf("the stream came with %s", resp.Proto)
				}
				read(t, resp)
				_ = resp.Body.Close()
				client.CloseIdleConnections()
				close(l)
				_ = srv.Close()
			})
		})
	}
}

const moreThanAWindow = 5 << 20

func TestAStreamEndsWhenItsReaderTakesNothing(t *testing.T) {
	t.Parallel()
	onBothProtocols(t, func(*testing.T, *http.Response) { time.Sleep(time.Hour) }, func(t *testing.T, sse *SSEWriter) {
		start := time.Now()
		if sse.Send("", 1, strings.Repeat("x", moreThanAWindow)) == nil {
			t.Error("a message that nobody read counts as sent")
		}
		if took := time.Since(start); took != 15*time.Second {
			t.Errorf("the stream waited %s for its reader, want 15 seconds", took)
		}
	})
}

func TestAStreamStaysOpenForASlowReader(t *testing.T) {
	t.Parallel()
	onBothProtocols(t, func(_ *testing.T, resp *http.Response) {
		for {
			if _, err := io.CopyN(io.Discard, resp.Body, 64<<10); err != nil {
				return
			}
			time.Sleep(10 * time.Second)
		}
	}, func(t *testing.T, sse *SSEWriter) {
		start := time.Now()
		if err := sse.Send("", 1, strings.Repeat("x", moreThanAWindow)); err != nil {
			t.Errorf("a reader that takes 64 KiB in 10 seconds lost its stream after %s: %v", time.Since(start), err)
		}
		if took := time.Since(start); took < time.Minute {
			t.Errorf("the reader took the message in %s, which proves nothing", took)
		}
	})
}

func TestAStreamStaysOpenWhileNothingHappens(t *testing.T) {
	t.Parallel()
	onBothProtocols(t, func(t *testing.T, resp *http.Response) {
		got, err := io.ReadAll(resp.Body)
		if want := "id: 7\nevent: tests\ndata: {\"n\":1}\n\ndata: 2\n\n: ping\n\n"; err != nil || string(got) != want {
			t.Errorf("the reader got %q, %v, want %q", got, err, want)
		}
		if h := resp.Header; h.Get("Content-Type") != "text/event-stream" || h.Get("Cache-Control") != "no-store" || h.Get("X-Accel-Buffering") != "no" {
			t.Errorf("the stream has the headers %v", h)
		}
	}, func(t *testing.T, sse *SSEWriter) {
		for _, step := range []func() error{
			func() error { return sse.Send("tests", 7, map[string]int{"n": 1}) },
			func() error { return sse.Send("", 0, 2) },
			func() error { return sse.Comment("ping") },
		} {
			time.Sleep(time.Hour)
			if err := step(); err != nil {
				t.Errorf("a stream that was quiet for an hour is closed: %v", err)
			}
		}
	})
}
