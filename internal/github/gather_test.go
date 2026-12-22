package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func largeReport(t *testing.T, name string) []byte {
	steps := strings.Join(slices.Repeat([]string{`{"title":"s"}`}, 200), ",")
	var specs []string
	for i := range 200 {
		specs = append(specs, fmt.Sprintf(`{"title":"%s %d","tests":[{"expectedStatus":"passed","projectName":"p","results":[{"status":"failed","retry":0,"steps":[%s]}]}]}`, name, i, steps))
	}
	return zipOf(t, map[string]string{"r.json": `{"config":{"version":"1"},"suites":[{"file":"a.spec.ts","specs":[` + strings.Join(specs, ",") + `]}],"stats":{"duration":5}}`})
}

func TestALargeRunWaitsForAnotherAndHoldsNothing(t *testing.T) {
	bodies := map[string][]byte{"1": largeReport(t, "a"), "2": largeReport(t, "b"), "3": zipOf(t, map[string]string{"r.json": fmt.Sprintf(e2eJSON, 1, 1)})}
	source := func(list string) (*DiagSource, *artifactServer) {
		srv := serveArtifacts(t, list, bodies, true)
		c := NewClient("tok", srv.URL)
		c.SetCache(&memCache{m: map[string]model.CacheEntry{}})
		return NewDiagSource(nopSource{}, c, nil), srv
	}
	const two = `{"total_count":2,"artifacts":[{"id":1,"name":"playwright-1","size_in_bytes":9},{"id":2,"name":"playwright-2","size_in_bytes":9}]}`
	read := func(ctx context.Context, d *DiagSource) (model.E2ERecord, error) {
		return d.E2EReport(ctx, model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 7, Attempt: 1}}, []string{"playwright-*"})
	}
	free, srv := source(two)
	want, err := read(t.Context(), free)
	if err != nil || len(want.Runs) != 1 || srv.api.Load() != 2 {
		t.Fatalf("%d downloads, err = %v", srv.api.Load(), err)
	}
	e2eLarge <- struct{}{}
	type answer struct {
		rec model.E2ERecord
		err error
	}
	start := func(ctx context.Context) (*artifactServer, chan answer) {
		d, srv := source(two)
		out := make(chan answer, 1)
		go func() {
			rec, err := read(ctx, d)
			out <- answer{rec, err}
		}()
		for deadline := time.Now().Add(time.Minute); srv.api.Load() < 2 || len(e2eSlots) > 0; time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%d downloads and %d artifacts held while the run waits", srv.api.Load(), len(e2eSlots))
			}
		}
		return srv, out
	}
	srv, waiting := start(t.Context())
	gone, leave := context.WithCancel(t.Context())
	_, left := start(gone)
	leave()
	if got := <-left; !errors.Is(got.err, context.Canceled) {
		t.Errorf("a cancelled wait answers %v", got.err)
	}
	small, _ := source(`{"total_count":1,"artifacts":[{"id":3,"name":"playwright-3","size_in_bytes":9}]}`)
	if rec, err := read(t.Context(), small); err != nil || len(rec.Runs) != 1 {
		t.Errorf("a small run must not wait: %+v, %v", rec, err)
	}
	select {
	case got := <-waiting:
		t.Fatalf("two large runs were read at the same time: %v", got.err)
	default:
	}
	<-e2eLarge
	if got := <-waiting; got.err != nil || !reflect.DeepEqual(got.rec, want) || srv.api.Load() != 2 {
		t.Errorf("after the wait: %d downloads, err = %v, same record %v", srv.api.Load(), got.err, reflect.DeepEqual(got.rec, want))
	}
	if len(e2eLarge)+len(e2eSlots)+len(e2eSeats) != 0 || e2eWaiting.Load() != 0 {
		t.Errorf("%d large runs, %d artifacts, %d seats and %d bytes were never given back", len(e2eLarge), len(e2eSlots), len(e2eSeats), e2eWaiting.Load())
	}
}

type slowArtifacts struct {
	*httptest.Server
	asked   atomic.Int32
	release chan struct{}
}

func serveSlowFirst(t *testing.T, body []byte, count int) *slowArtifacts {
	t.Helper()
	s := &slowArtifacts{release: make(chan struct{})}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/artifacts"):
			var list []string
			for i := range count {
				list = append(list, fmt.Sprintf(`{"id":%d,"name":"playwright-%02d","size_in_bytes":900}`, i+1, i))
			}
			_, _ = fmt.Fprintf(w, `{"total_count":%d,"artifacts":[%s]}`, count, strings.Join(list, ","))
			return
		case strings.HasSuffix(r.URL.Path, "/artifacts/1/zip"):
			<-s.release
		default:
			s.asked.Add(1)
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *slowArtifacts) read(t *testing.T) chan error {
	d, out := NewDiagSource(nopSource{}, NewClient("tok", s.URL), nil), make(chan error, 1)
	go func() {
		_, err := d.E2EReport(t.Context(), model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 7, Attempt: 1}}, []string{"playwright-*"})
		out <- err
	}()
	return out
}

func eventually(t *testing.T, what string, is func() bool) {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); !is(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s never happened", what)
		}
	}
}

func TestASlowArtifactDoesNotKeepTheOthersWaiting(t *testing.T) {
	const count = 4 * e2eReaders
	srv := serveSlowFirst(t, zipOf(t, map[string]string{"r.json": fmt.Sprintf(e2eJSON, 1, 1)}), count)
	done := srv.read(t)
	eventually(t, "the read of every other small artifact", func() bool { return srv.asked.Load() == count-1 && len(e2eSlots) == 1 })
	if n := e2eWaiting.Load(); len(e2eSeats) != 0 || n <= 0 || n > maxWaiting {
		t.Errorf("%d seats and %d bytes held while the first artifact is read", len(e2eSeats), n)
	}
	close(srv.release)
	if err := <-done; err != nil || len(e2eSlots)+len(e2eSeats) != 0 || e2eWaiting.Load() != 0 {
		t.Errorf("err = %v, %d slots, %d seats and %d bytes held at the end", err, len(e2eSlots), len(e2eSeats), e2eWaiting.Load())
	}
}

func TestLargeReportsThatWaitForTheirTurnAreFew(t *testing.T) {
	srv := serveSlowFirst(t, largeReport(t, "a"), e2eReaders-1)
	done := srv.read(t)
	const left = e2eReaders - 1 - e2eDecoders
	eventually(t, "the read of as many artifacts as there are seats", func() bool { return srv.asked.Load() == e2eReaders-2 && len(e2eSlots) == left })
	time.Sleep(20 * time.Millisecond)
	if len(e2eSlots) != left || len(e2eSeats) != e2eDecoders || e2eWaiting.Load() != 0 {
		t.Errorf("%d artifacts hold a slot, %d a seat and %d bytes wait", len(e2eSlots), len(e2eSeats), e2eWaiting.Load())
	}
	close(srv.release)
	if err := <-done; err != nil || len(e2eSlots)+len(e2eSeats)+len(e2eLarge) != 0 {
		t.Errorf("err = %v, %d slots and %d seats held at the end", err, len(e2eSlots), len(e2eSeats))
	}
}
