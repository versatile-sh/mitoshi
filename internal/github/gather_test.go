package github

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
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
	if len(e2eLarge)+len(e2eSlots) != 0 {
		t.Errorf("%d large runs and %d artifacts were never given back", len(e2eLarge), len(e2eSlots))
	}
}
