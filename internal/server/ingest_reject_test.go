package server

import (
	"net/http"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/server/core"
)

func TestIngestRejectedByTheHubIsNotStored(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		err  error
		code int
	}{
		"unfollowed": {live.ErrNotFollowed, http.StatusNotFound},
		"unknown":    {live.ErrUnknownRun, http.StatusConflict},
		"job":        {live.ErrUnknownJob, http.StatusUnprocessableEntity},
		"oversize":   {live.ErrOversize, http.StatusRequestEntityTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			hub := newFakeHub()
			hub.ingestErr = tc.err
			st := &fakeStore{}
			s := New(Deps{Hub: hub, UI: testUI, Store: st}, Options{Mode: core.ModeLocal, Repos: []string{"o/r"}, IngestToken: "secret"})
			rec := postIngest(s.Handler(), "/api/ingest?repo=o/r&run_id=5&run_attempt=1", "secret", ndjson(`{"job_id":1}`))
			if rec.Code != tc.code {
				t.Fatalf("code = %d, want %d", rec.Code, tc.code)
			}
			if len(st.samples) != 0 {
				t.Fatalf("rejected samples were stored: %v", st.samples)
			}
		})
	}
}
