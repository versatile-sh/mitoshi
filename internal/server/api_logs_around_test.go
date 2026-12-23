package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
)

func TestTheLinesAroundALineComeFromLogsThatAreHere(t *testing.T) {
	t.Parallel()
	fake := &logFake{cached: map[int64]string{11: diagLog}}
	h := logServer(t, fake, nil).Handler()
	for _, place := range []string{"at=2026-12-01T10:00:21Z", "line=8"} {
		rec := do(h, http.MethodGet, "/api/logs/around?repo=o/r&id=1&attempt=1&job=11&"+place, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d: %s", place, rec.Code, rec.Body)
		}
		var out model.LogAround
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out.From != 8 || out.To != 8 || len(out.Lines) != 6 || out.Lines[1] != (model.NumberedLine{N: 3, Text: "go test ./..."}) {
			t.Fatalf("%s: around = %+v", place, out)
		}
	}
	for target, want := range map[string]int{
		"repo=o/r&id=1&job=12&at=2026-12-01T10:00:21Z":     http.StatusNotFound,
		"repo=o/r&id=1&job=11&at=2026-12-01T11:00:00Z":     http.StatusNotFound,
		"repo=o/other&id=1&job=11&at=2026-12-01T10:00:21Z": http.StatusNotFound,
		"repo=o/r&id=1&job=11&line=99":                     http.StatusNotFound,
		"repo=o/r&id=1&job=11&at=noon":                     http.StatusBadRequest,
		"repo=o/r&id=1&job=11&line=0":                      http.StatusBadRequest,
		"repo=o/r&id=1&job=0&at=2026-12-01T10:00:21Z":      http.StatusBadRequest,
		"repo=o/r&id=0&job=11&at=2026-12-01T10:00:21Z":     http.StatusBadRequest,
	} {
		if code := do(h, http.MethodGet, "/api/logs/around?"+target, nil).Code; code != want {
			t.Errorf("%s: %d, want %d", target, code, want)
		}
	}
	if fake.uncontrol.Load() != 0 {
		t.Fatal("a log was asked for that is not here")
	}
}

func TestTheLinesAroundALineComeFromTheBlobStoreWhenStored(t *testing.T) {
	t.Parallel()
	plat, _ := platformFor(t, logs.ModeFailed)
	view := diagView("o/r")
	if _, err := plat.Logs.Ingest(context.Background(), view.Run, view.Run.Jobs[0], model.JobLog{Text: diagLog, SkippedLines: 4, Truncated: true}); err != nil {
		t.Fatal(err)
	}
	fake := newDiagFake()
	h := diagServer(t, fake, func(s *Server) { s.deps.Platform = plat; s.resyncAPI() })
	rec := do(h, http.MethodGet, "/api/logs/around?repo=o/r&id=1&attempt=1&job=10&at=2026-12-01T10:00:21Z", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"from":12`) {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if fake.logCalls.Load() != 0 {
		t.Fatal("the source was asked although the log is stored")
	}
}
