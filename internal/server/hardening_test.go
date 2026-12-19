package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/mcpapi"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
)

func TestMethodNotAllowedIsProblemJSON(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	rec := do(s.Handler(), http.MethodPost, "/api/runs", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != httpx.ProblemType {
		t.Errorf("content type = %q", ct)
	}
	if rec.Header().Get("Allow") == "" {
		t.Error("Allow header missing")
	}
	if m := decode(t, rec); m["status"] != float64(405) || m["code"] == nil || m["request_id"] == "" {
		t.Errorf("body = %v", m)
	}
}

func TestDiagProblemSharesTheEnvelope(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodGet, "/api/run/logs", nil)
	rec := httptest.NewRecorder()
	httpx.ProblemFail(rec, req, http.StatusUnauthorized, "login required")
	m := decode(t, rec)
	if m["code"] != "unauthenticated" || m["type"] != "https://mitoshi.versatile.sh/problems/unauthenticated" {
		t.Errorf("401 = %v", m)
	}
	rec = httptest.NewRecorder()
	httpx.ProblemFail(rec, req, http.StatusBadGateway, "x")
	if m := decode(t, rec); m["code"] != "upstream_unavailable" {
		t.Errorf("502 = %v", m)
	}
}

func TestSettingsPatchOversizeIs413(t *testing.T) {
	t.Parallel()
	fk := &liveFake{}
	s, _ := newSettingsServer(t, fk.hooks(seedFile(t)), Options{Mode: core.ModeLocal})
	big := `{"general":{"repos":{"add":["` + strings.Repeat("a", settingsapi.MaxSettingsBody) + `"]}}}`
	rec := send(s.Handler(), http.MethodPatch, "/api/settings", big)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
}

func TestSettingsPatchCapsRepositoriesPerChange(t *testing.T) {
	t.Parallel()
	fk := &liveFake{}
	s, _ := newSettingsServer(t, fk.hooks(seedFile(t)), Options{Mode: core.ModeLocal})
	var add []string
	for i := 0; i <= settingsapi.MaxReposPerPatch; i++ {
		add = append(add, fmt.Sprintf("%q", fmt.Sprintf("o/r%d", i)))
	}
	rec := send(s.Handler(), http.MethodPatch, "/api/settings", `{"general":{"repos":{"add":[`+strings.Join(add, ",")+`]}}}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "at most") {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if len(fk.followed) != 0 {
		t.Errorf("followed = %v", fk.followed)
	}
}

func TestRotateIngestTokenSerializesPublishAndMemory(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	var mu sync.Mutex
	var last string
	publish := func(tok string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		last = tok
		return "", nil
	}
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if !s.guard.RotateIngestToken(publish) {
				t.Error("rotation failed")
			}
		}()
	}
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	if s.guard.IngestToken() != last {
		t.Errorf("memory token %q differs from published %q", s.guard.IngestToken(), last)
	}
}

func TestRotateIngestTokenKeepsOldOnPublishFailure(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{IngestToken: "old"})
	if s.guard.RotateIngestToken(func(string) (string, error) { return "", errors.New("disk") }) {
		t.Fatal("rotation reported success")
	}
	if s.guard.IngestToken() != "old" {
		t.Errorf("token = %q", s.guard.IngestToken())
	}
}

type flakyMeta struct {
	fakePRs
	branchErr atomic.Bool
	calls     atomic.Int32
}

func (f *flakyMeta) DefaultBranch(ctx context.Context, repo string) (string, error) {
	f.calls.Add(1)
	if f.branchErr.Load() {
		return "", errors.New("upstream")
	}
	return "main", nil
}

func TestRepoMetaDoesNotCacheFailures(t *testing.T) {
	t.Parallel()
	prs := &flakyMeta{}
	prs.branchErr.Store(true)
	s := prServer(t, newFakeHub(), prs, Options{}, nil)
	if got := s.api.RepoMeta(context.Background(), "o/r"); got.DefaultBranch != "" {
		t.Fatalf("branch = %q", got.DefaultBranch)
	}
	prs.branchErr.Store(false)
	if got := s.api.RepoMeta(context.Background(), "o/r"); got.DefaultBranch != "main" {
		t.Fatalf("branch after recovery = %q", got.DefaultBranch)
	}
	s.api.RepoMeta(context.Background(), "o/r")
	if prs.calls.Load() != 2 {
		t.Errorf("calls = %d, want 2 (failure retried, success cached)", prs.calls.Load())
	}
}

func TestCleanFieldKeepsValidUTF8(t *testing.T) {
	t.Parallel()
	in := strings.Repeat("é", mcpapi.MaxField)
	out := mcpapi.CleanField(in)
	if !utf8.ValidString(out) || len(out) > mcpapi.MaxField {
		t.Errorf("len = %d valid = %v", len(out), utf8.ValidString(out))
	}
}
