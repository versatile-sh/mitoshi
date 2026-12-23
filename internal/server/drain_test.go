package server

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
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

func TestAChangeThatBeganIsFinishedWhenTheServerStops(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const work = drainDelay + 6*time.Second
		mux := http.NewServeMux()
		mux.HandleFunc("GET /page", func(w http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
			w.WriteHeader(http.StatusBadGateway)
		})
		mux.HandleFunc("POST /change", func(w http.ResponseWriter, r *http.Request) {
			ctx, done := httpx.Finish(r.Context())
			defer done()
			select {
			case <-ctx.Done():
				w.WriteHeader(http.StatusInternalServerError)
			case <-time.After(work):
				w.WriteHeader(http.StatusNoContent)
			}
		})
		ctx, stop := context.WithCancel(t.Context())
		l, stopped, start := make(callers, 2), make(chan time.Duration, 1), time.Now()
		go func() {
			if err := serveHTTPWith(ctx, mux, l, "", "", func() {}, drainDelay); err != nil {
				t.Error(err)
			}
			stopped <- time.Since(start)
		}()
		type answer struct {
			status int
			after  time.Duration
		}
		ask := func(request string) chan answer {
			near, far := net.Pipe()
			l <- far
			got := make(chan answer, 1)
			go func() {
				defer func() { _ = near.Close() }()
				if _, err := io.WriteString(near, request+" HTTP/1.1\r\nHost: mitoshi.test\r\nContent-Length: 0\r\n\r\n"); err != nil {
					t.Error(err)
				}
				resp, err := http.ReadResponse(bufio.NewReader(near), nil)
				if err != nil {
					t.Error(err)
					got <- answer{}
					return
				}
				_ = resp.Body.Close()
				got <- answer{resp.StatusCode, time.Since(start)}
			}()
			return got
		}
		page, change := ask("GET /page"), ask("POST /change")
		synctest.Wait()
		stop()
		if got, want := <-page, (answer{http.StatusBadGateway, drainDelay}); got != want {
			t.Errorf("a read got %+v, want %+v", got, want)
		}
		if got, want := <-change, (answer{http.StatusNoContent, work}); got != want {
			t.Errorf("a change got %+v, want %+v", got, want)
		}
		if took := <-stopped; took < work || took > work+time.Second {
			t.Errorf("the server stopped after %s, its last change took %s", took, work)
		}
	})
}

func TestEveryDeploymentWaitsUntilTheServerStopped(t *testing.T) {
	t.Parallel()
	seconds := func(file, pattern string) time.Duration {
		raw, err := os.ReadFile("../../deploy/" + file)
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(pattern).FindSubmatch(raw)
		if m == nil {
			t.Fatalf("%s has no %s", file, pattern)
		}
		n, err := strconv.Atoi(string(m[1]))
		if err != nil {
			t.Fatal(err)
		}
		return time.Duration(n) * time.Second
	}
	const values = "helm/mitoshi/values.yaml"
	for from, got := range map[string]time.Duration{
		"the least the chart takes": seconds("helm/mitoshi/templates/_helpers.tpl", `\(add \(int \.Values\.preStop\.sleepSeconds\) (\d+)\)`),
		"the values of the chart":   seconds(values, `(?m)^terminationGracePeriodSeconds: (\d+)$`) - seconds(values, `(?m)^  sleepSeconds: (\d+)$`),
		"compose":                   seconds("compose/docker-compose.yml", `(?m)^    stop_grace_period: (\d+)s$`),
		"compose with replicas":     seconds("compose/docker-compose.ha.yml", `(?m)^    stop_grace_period: (\d+)s$`),
		"systemd":                   seconds("systemd/mitoshi.service", `(?m)^TimeoutStopSec=(\d+)s$`),
	} {
		if need := drainDelay + shutdownTimeout; got <= need {
			t.Errorf("%s: the server is killed after %s, it may take %s to stop", from, got, need)
		}
	}
}
