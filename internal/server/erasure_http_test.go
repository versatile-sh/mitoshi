package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type eraseLog struct {
	mu    sync.Mutex
	calls []string
	err   error
}

var erasures sync.Map

func eraseLogOf(s *fakeStore) *eraseLog {
	v, _ := erasures.LoadOrStore(s, &eraseLog{})
	return v.(*eraseLog)
}

func (l *eraseLog) record(call string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, call)
	return l.err
}

func (l *eraseLog) real() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []string
	for _, c := range l.calls {
		if !strings.HasSuffix(c, ":dry") {
			out = append(out, c)
		}
	}
	return out
}

func erasureActions(s *fakeStore) []string {
	var out []string
	for _, a := range s.auditActions() {
		if strings.HasPrefix(a, "erasure.") {
			out = append(out, a)
		}
	}
	return out
}

func mark(dry bool) string {
	if dry {
		return ":dry"
	}
	return ":real"
}

func (s *fakeStore) EraseRepo(_ context.Context, repo string, dry bool) (store.ErasureReport, error) {
	err := eraseLogOf(s).record("repo:" + repo + mark(dry))
	return store.ErasureReport{Rows: map[string]int{"runs": 3, "samples": 40}}, err
}

func (s *fakeStore) EraseTenant(_ context.Context, tenant string, dry bool) (store.ErasureReport, error) {
	err := eraseLogOf(s).record("org:" + tenant + mark(dry))
	return store.ErasureReport{Rows: map[string]int{"runs": 9}}, err
}

func (s *fakeStore) EraseActors(_ context.Context, who model.ActorMatch, dry bool) (store.ErasureReport, error) {
	err := eraseLogOf(s).record("user:" + strings.Join(who.Exact, ",") + mark(dry))
	return store.ErasureReport{Rows: map[string]int{"audit": 12}}, err
}

func eraseAdmin(t *testing.T) (*bindingFixture, func(*http.Request)) {
	t.Helper()
	f, c := govAdmin(t)
	return f, govWrite(c, govOrigin)
}

func TestErasureRoleIsAdminOnly(t *testing.T) {
	t.Parallel()
	if !hasAction(rbac.RoleActions["admin"], rbac.ActionAdminErasure) {
		t.Fatal("admin lacks the erasure action")
	}
	for _, role := range []string{"viewer", "maintainer", "auditor"} {
		if hasAction(rbac.RoleActions[role], rbac.ActionAdminErasure) {
			t.Fatalf("%s may erase data", role)
		}
	}
	f, c := govViewer(t)
	for _, p := range []string{"/api/admin/erasure/user", "/api/admin/erasure/repo", "/api/admin/erasure/org"} {
		if code, _ := doBody(f.h, http.MethodPost, p, `{"dry_run":true,"repo":"o/web","owner":"o","login":"x"}`, govWrite(c, govOrigin)); code != http.StatusNotFound {
			t.Fatalf("viewer on %s: %d", p, code)
		}
	}
	if n := len(eraseLogOf(f.st).calls); n != 0 {
		t.Fatalf("a viewer reached the store %d times", n)
	}
}

func hasAction(list []rbac.Action, a rbac.Action) bool {
	for _, x := range list {
		if x == a {
			return true
		}
	}
	return false
}

func TestErasureNeedsALiveSessionAndAnOrigin(t *testing.T) {
	t.Parallel()
	f, c := govAdmin(t)
	body := `{"repo":"o/web","dry_run":true}`
	if code, _ := doBody(f.h, http.MethodPost, "/api/admin/erasure/repo", body, nil); code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", code)
	}
	if code, _ := doBody(f.h, http.MethodPost, "/api/admin/erasure/repo", body, govWrite(c, "")); code != http.StatusForbidden {
		t.Fatalf("no origin: %d", code)
	}
	if code, _ := doBody(f.h, http.MethodPost, "/api/admin/erasure/repo", body, govWrite(c, "https://evil.example")); code != http.StatusForbidden {
		t.Fatalf("foreign origin: %d", code)
	}
	if n := len(eraseLogOf(f.st).calls); n != 0 {
		t.Fatalf("rejected requests reached the store %d times", n)
	}
}

func TestErasureDryRunCountsAndChangesNothing(t *testing.T) {
	t.Parallel()
	f, w := eraseAdmin(t)
	code, body := doBody(f.h, http.MethodPost, "/api/admin/erasure/repo", `{"repo":"O/Web","dry_run":true}`, w)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	var got struct {
		DryRun  bool           `json:"dry_run"`
		Tables  map[string]int `json:"tables"`
		Total   int            `json:"total"`
		Confirm string         `json:"confirm"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if !got.DryRun || got.Tables["runs"] != 3 || got.Tables["samples"] != 40 || got.Total != 43 || got.Confirm != "o/web" {
		t.Fatalf("report = %+v", got)
	}
	if len(eraseLogOf(f.st).real()) != 0 {
		t.Fatalf("a dry run erased: %v", eraseLogOf(f.st).calls)
	}
	if acts := erasureActions(f.st); !hasString(acts, "erasure.repo.preview") || hasString(acts, "erasure.repo.start") {
		t.Fatalf("audit = %v", acts)
	}
}

func hasString(in []string, s string) bool {
	for _, x := range in {
		if x == s {
			return true
		}
	}
	return false
}

func TestErasureRealRunNeedsTheTypedName(t *testing.T) {
	t.Parallel()
	f, w := eraseAdmin(t)
	for _, body := range []string{`{"repo":"o/web"}`, `{"repo":"o/web","confirm":""}`, `{"repo":"o/web","confirm":"o/other"}`, `{"repo":"o/web","confirm":"yes"}`} {
		code, resp := doBody(f.h, http.MethodPost, "/api/admin/erasure/repo", body, w)
		if code != http.StatusBadRequest || !strings.Contains(resp, "confirm must equal o/web") {
			t.Fatalf("%s: %d %s", body, code, resp)
		}
	}
	if len(eraseLogOf(f.st).calls) != 0 || len(erasureActions(f.st)) != 0 {
		t.Fatalf("an unconfirmed request had effects: %v %v", eraseLogOf(f.st).calls, erasureActions(f.st))
	}
}

func TestErasureRealRunIsAuditedWithCountsAndNoContent(t *testing.T) {
	t.Parallel()
	f, w := eraseAdmin(t)
	code, body := doBody(f.h, http.MethodPost, "/api/admin/erasure/repo", `{"repo":"o/web","confirm":"O/WEB"}`, w)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if got := eraseLogOf(f.st).real(); len(got) != 1 || got[0] != "repo:o/web:real" {
		t.Fatalf("store calls = %v", got)
	}
	acts := erasureActions(f.st)
	if len(acts) != 2 || acts[0] != "erasure.repo.start" || acts[1] != "erasure.repo.done" {
		t.Fatalf("audit = %v", acts)
	}
	done := govEntries(f.st, "erasure.repo.done")[0]
	if done.Target != "o/web" || !strings.Contains(done.Detail, "runs=3") || !strings.Contains(done.Detail, "samples=40") || done.Actor == "" {
		t.Fatalf("done entry = %+v", done)
	}
}

func TestErasureOfAPersonNeverWritesTheirIdentityToTheAudit(t *testing.T) {
	t.Parallel()
	f, w := eraseAdmin(t)
	code, body := doBody(f.h, http.MethodPost, "/api/admin/erasure/user", `{"login":"Mallory-Smith","confirm":"mallory-smith"}`, w)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	for _, a := range []string{"erasure.user.start", "erasure.user.done"} {
		e := govEntries(f.st, a)
		if len(e) != 1 {
			t.Fatalf("%s: %d entries", a, len(e))
		}
		if strings.Contains(strings.ToLower(e[0].Target+e[0].Detail), "mallory") || !strings.HasPrefix(e[0].Target, "user:") {
			t.Fatalf("%s leaks the identity: %+v", a, e[0])
		}
	}
	if got := eraseLogOf(f.st).real(); len(got) != 1 || !strings.HasPrefix(got[0], "user:mallory-smith") {
		t.Fatalf("store calls = %v", got)
	}
}

func TestErasureRefusesTheSignedInAdmin(t *testing.T) {
	t.Parallel()
	f, w := eraseAdmin(t)
	code, body := doBody(f.h, http.MethodPost, "/api/admin/erasure/user", `{"login":"alice","dry_run":true}`, w)
	if code != http.StatusConflict {
		t.Fatalf("%d %s", code, body)
	}
	if len(eraseLogOf(f.st).calls) != 0 {
		t.Fatal("the store was reached")
	}
}

func TestErasureRefusesProtectedAndMalformedTargets(t *testing.T) {
	t.Parallel()
	f, w := eraseAdmin(t)
	for _, tc := range []struct{ path, body string }{
		{"/api/admin/erasure/org", `{"owner":"_system","dry_run":true}`},
		{"/api/admin/erasure/org", `{"owner":"a/b","dry_run":true}`},
		{"/api/admin/erasure/org", `{"owner":"","dry_run":true}`},
		{"/api/admin/erasure/repo", `{"repo":"nope","dry_run":true}`},
		{"/api/admin/erasure/repo", `{"repo":"a/b/c","dry_run":true}`},
		{"/api/admin/erasure/user", `{"dry_run":true}`},
		{"/api/admin/erasure/user", `{"login":"a","sub":"b","dry_run":true}`},
		{"/api/admin/erasure/repo", `{"repo":"o/web","dry_run":true,"surprise":1}`},
	} {
		if code, body := doBody(f.h, http.MethodPost, tc.path, tc.body, w); code != http.StatusBadRequest {
			t.Errorf("%s %s: %d %s", tc.path, tc.body, code, body)
		}
	}
	if len(eraseLogOf(f.st).calls) != 0 {
		t.Fatalf("a refused target reached the store: %v", eraseLogOf(f.st).calls)
	}
}

func TestErasureFailsClosedWhenTheStartEntryCannotBeWritten(t *testing.T) {
	t.Parallel()
	f, w := eraseAdmin(t)
	f.st.mu.Lock()
	f.st.auditErr = errors.New("audit down")
	f.st.mu.Unlock()
	code, _ := doBody(f.h, http.MethodPost, "/api/admin/erasure/org", `{"owner":"acme","confirm":"acme"}`, w)
	if code != http.StatusInternalServerError {
		t.Fatalf("%d", code)
	}
	if len(eraseLogOf(f.st).real()) != 0 {
		t.Fatal("data was erased without an audit trail")
	}
}

func TestErasureReportsAPartialFailureAndCanBeRepeated(t *testing.T) {
	t.Parallel()
	f, w := eraseAdmin(t)
	log := eraseLogOf(f.st)
	log.err = errors.New("disk on fire")
	code, body := doBody(f.h, http.MethodPost, "/api/admin/erasure/org", `{"owner":"acme","confirm":"acme"}`, w)
	if code != http.StatusInternalServerError || !strings.Contains(body, "repeat the request") || strings.Contains(body, "disk on fire") {
		t.Fatalf("%d %s", code, body)
	}
	if acts := erasureActions(f.st); len(acts) != 2 || acts[1] != "erasure.org.failed" {
		t.Fatalf("audit = %v", acts)
	}
	log.mu.Lock()
	log.err = nil
	log.mu.Unlock()
	if code, body := doBody(f.h, http.MethodPost, "/api/admin/erasure/org", `{"owner":"acme","confirm":"acme"}`, w); code != http.StatusOK {
		t.Fatalf("retry: %d %s", code, body)
	}
}
