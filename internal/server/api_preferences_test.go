package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const preferencesURL = "/api/me/preferences"

const sampleDoc = `{"org":"o","favourites":["o/web"]}`

func (f *ssoFixture) putPreferences(c *http.Cookie, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut, preferencesURL, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", ssoPublicURL)
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func preferencesOf(t *testing.T, rec *httptest.ResponseRecorder) model.Preferences {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var p model.Preferences
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return p
}

func TestPreferencesNeedASignedInLinkedUser(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	if got := f.get(preferencesURL, nil).Code; got != http.StatusUnauthorized {
		t.Fatalf("anonymous GET: %d", got)
	}
	if got := f.putPreferences(nil, sampleDoc).Code; got != http.StatusUnauthorized {
		t.Fatalf("anonymous PUT: %d", got)
	}
}

func TestPreferencesAreIsolatedPerUser(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	if p := preferencesOf(t, f.get(preferencesURL, alice)); len(p.Favourites) != 0 || p.UpdatedAt != nil {
		t.Fatalf("a new user starts empty: %+v", p)
	}
	saved := preferencesOf(t, f.putPreferences(alice, sampleDoc))
	if saved.UpdatedAt == nil || len(saved.Favourites) != 1 || saved.Favourites[0] != "o/web" {
		t.Fatalf("saved = %+v", saved)
	}
	again := preferencesOf(t, f.get(preferencesURL, alice))
	if len(again.Favourites) != 1 || again.Favourites[0] != "o/web" || again.Org != "o" {
		t.Fatalf("alice reads back %+v", again)
	}
	other := preferencesOf(t, f.get(preferencesURL, carol))
	if len(other.Favourites) != 0 || other.Org != "" {
		t.Fatalf("carol sees alice's preferences: %+v", other)
	}
	preferencesOf(t, f.putPreferences(carol, `{"org":"o","favourites":["o/secret"]}`))
	if p := preferencesOf(t, f.get(preferencesURL, alice)); len(p.Favourites) != 1 || p.Favourites[0] != "o/web" {
		t.Fatalf("carol's write reached alice: %+v", p)
	}
}

func TestPreferencesRefuseAnyUserNamedInTheRequest(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	preferencesOf(t, f.putPreferences(alice, sampleDoc))
	for _, target := range []string{preferencesURL + "?user=alice", preferencesURL + "?sub=alice&login=alice"} {
		if rec := f.get(target, carol); rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "o/web") {
			t.Fatalf("%s answers %d %s", target, rec.Code, rec.Body)
		}
	}
}

func TestPreferencesRejectBadRequests(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	cases := map[string]struct {
		body string
		want int
	}{
		"unknown field":      {`{"org":"o","favourites":[],"admin":true}`, http.StatusBadRequest},
		"removed categories": {`{"org":"o","favourites":[],"categories":[]}`, http.StatusBadRequest},
		"trailing data":      {`{"org":"o"} {}`, http.StatusBadRequest},
		"not json":           {`nope`, http.StatusBadRequest},
		"too large":          {`{"org":"` + strings.Repeat("x", model.MaxPreferencesBytes) + `"}`, http.StatusRequestEntityTooLarge},
		"bad repository":     {`{"favourites":["../etc/passwd"]}`, http.StatusUnprocessableEntity},
		"bad organization":   {`{"org":"a/b"}`, http.StatusUnprocessableEntity},
	}
	for name, tc := range cases {
		if got := f.putPreferences(alice, tc.body).Code; got != tc.want {
			t.Errorf("%s: status %d, want %d", name, got, tc.want)
		}
	}
	rec := f.putPreferences(alice, `{"favourites":["nope"]}`)
	var body struct {
		Errors []httpx.FieldError `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Errors) != 1 || body.Errors[0].Field != "favourites[0]" {
		t.Fatalf("422 body = %s", rec.Body.String())
	}
	if p := preferencesOf(t, f.get(preferencesURL, alice)); p.UpdatedAt != nil {
		t.Fatalf("a rejected write stored something: %+v", p)
	}
}

func TestPreferencesKeepBoards(t *testing.T) {
	t.Parallel()
	const mine = `{"org":"o","favourites":[],"boards":{"open":"mine","list":[{"id":"mine","name":"Mine","root":{"dir":"row","size":1,"parts":[{"id":"a","panel":"cost","size":0.4},{"id":"b","panel":"repos","repo":"o/web","folded":true,"size":0.6}]}}]}}`
	f := newSSOFixture(t)
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	preferencesOf(t, f.putPreferences(alice, mine))
	read := f.get(preferencesURL, alice)
	if !strings.Contains(read.Body.String(), mine[len(`{"org":"o","favourites":[],`):len(mine)-1]) {
		t.Fatalf("read back = %s", read.Body.String())
	}
	if p := preferencesOf(t, f.putPreferences(alice, sampleDoc)); p.Boards.Count() != 1 || p.Boards.Open != "mine" {
		t.Fatalf("a client that knows no boards dropped them: %+v", p)
	}
	if p := preferencesOf(t, f.putPreferences(alice, `{"favourites":[],"boards":{"list":[]}}`)); p.Boards.Count() != 0 {
		t.Fatalf("the boards were not removed: %+v", p)
	}
	bad := f.putPreferences(alice, `{"boards":{"list":[{"id":"mine","name":"","root":{"id":"a","panel":"cost","size":1}}]}}`)
	if bad.Code != http.StatusUnprocessableEntity || !strings.Contains(bad.Body.String(), "boards.list[0].name") {
		t.Fatalf("a board without a name: %d %s", bad.Code, bad.Body.String())
	}
}

func TestPreferencesPutNeedsJSONAndAnAllowedOrigin(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	plain := httptest.NewRequest(http.MethodPut, preferencesURL, strings.NewReader(sampleDoc))
	plain.Header.Set("Origin", ssoPublicURL)
	plain.AddCookie(alice)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, plain)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("no content type: %d", rec.Code)
	}
	foreign := httptest.NewRequest(http.MethodPut, preferencesURL, strings.NewReader(sampleDoc))
	foreign.Header.Set("Content-Type", "application/json")
	foreign.Header.Set("Origin", "https://evil.example")
	foreign.AddCookie(alice)
	rec = httptest.NewRecorder()
	f.h.ServeHTTP(rec, foreign)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign origin: %d", rec.Code)
	}
}

func TestPreferencesChangesAreAuditedWithoutTheirContent(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	count := func() int {
		n := 0
		for _, e := range f.auditRows(t, "_system") {
			if e.Action == "preferences.update" {
				n++
				if strings.Contains(e.Detail, "o/web") {
					t.Fatalf("the audit entry carries the content: %q", e.Detail)
				}
				if !strings.Contains(e.Actor, "alice") || e.Target != "preferences" {
					t.Fatalf("entry = %+v", e)
				}
			}
		}
		return n
	}
	preferencesOf(t, f.putPreferences(alice, sampleDoc))
	if got := count(); got != 1 {
		t.Fatalf("audit rows after one change: %d", got)
	}
	preferencesOf(t, f.putPreferences(alice, sampleDoc))
	if got := count(); got != 1 {
		t.Fatalf("an unchanged save must not be audited again: %d", got)
	}
	preferencesOf(t, f.putPreferences(alice, `{"org":"o","favourites":[]}`))
	if got := count(); got != 2 {
		t.Fatalf("audit rows after a second change: %d", got)
	}
}

func TestPreferencesIgnoreCategoriesStoredByOlderVersions(t *testing.T) {
	t.Parallel()
	old := `{"org":"o","favourites":["o/web"],"categories":[{"id":"c1","org":"o","name":"Web","icon":"globe","repos":["o/web"]}],"updated_at":"2026-12-18T10:00:00Z"}`
	st := &prefsStore{fakeStore: &fakeStore{}, docs: map[string][]byte{settingsapi.LocalUserKey: []byte(old)}}
	s := New(Deps{Hub: newFakeHub(), UI: testUI, Store: st}, Options{Mode: core.ModeLocal, Repos: []string{"o/r"}})
	rec := do(s.Handler(), http.MethodGet, preferencesURL, nil)
	p := preferencesOf(t, rec)
	if p.Org != "o" || len(p.Favourites) != 1 || p.Favourites[0] != "o/web" || p.UpdatedAt == nil {
		t.Fatalf("read back = %+v", p)
	}
	if strings.Contains(rec.Body.String(), "categories") || strings.Contains(rec.Body.String(), "Web") {
		t.Fatalf("the answer carries the removed field: %s", rec.Body.String())
	}
}

func TestPreferencesFailClosedWhenTheAuditWriteFails(t *testing.T) {
	t.Parallel()
	st := &prefsStore{fakeStore: &fakeStore{auditErr: errors.New("audit store down")}, docs: map[string][]byte{}}
	s := New(Deps{Hub: newFakeHub(), UI: testUI, Store: st}, Options{Mode: core.ModeLocal, Repos: []string{"o/r"}})
	rec := send(s.Handler(), http.MethodPut, preferencesURL, sampleDoc)
	if rec.Code < 500 {
		t.Fatalf("status %d, want 5xx", rec.Code)
	}
	if s.metrics.AuditFailed.Load() != 1 {
		t.Fatalf("auditFailed = %d", s.metrics.AuditFailed.Load())
	}
}

type prefsStore struct {
	*fakeStore
	docs map[string][]byte
}

func (p *prefsStore) GetPreferences(_ context.Context, user string) ([]byte, bool, error) {
	d, ok := p.docs[user]
	return d, ok, nil
}

func (p *prefsStore) PutPreferences(_ context.Context, user string, doc []byte) error {
	p.docs[user] = doc
	return nil
}

func TestPreferencesLocalModeKeepsOneDocumentInTheStateStore(t *testing.T) {
	t.Parallel()
	st, err := store.Open("file:" + t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s := New(Deps{Hub: newFakeHub(), UI: testUI, Store: &fakeStore{}, LocalStore: st}, Options{Mode: core.ModeLocal, Repos: []string{"o/r"}})
	h := s.Handler()
	if got := decode(t, do(h, http.MethodGet, "/api/config", nil))["preferences"]; got != true {
		t.Fatalf("config.preferences = %v", got)
	}
	preferencesOf(t, send(h, http.MethodPut, preferencesURL, sampleDoc))
	if p := preferencesOf(t, do(h, http.MethodGet, preferencesURL, nil)); len(p.Favourites) != 1 || p.UpdatedAt == nil {
		t.Fatalf("local read back = %+v", p)
	}
}

func TestPreferencesAreNotStoredWithoutAnIdentity(t *testing.T) {
	t.Parallel()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	s := newTestServer(t, newFakeHub(), st, Options{Mode: core.ModeServer, Repos: []string{"o/r"}})
	h := s.Handler()
	if got := do(h, http.MethodGet, preferencesURL, nil).Code; got != http.StatusNotFound {
		t.Fatalf("GET: %d", got)
	}
	if got := send(h, http.MethodPut, preferencesURL, sampleDoc).Code; got != http.StatusNotFound {
		t.Fatalf("PUT: %d", got)
	}
	if got := decode(t, do(h, http.MethodGet, "/api/config", nil))["preferences"]; got != false {
		t.Fatalf("config.preferences = %v", got)
	}
}

func TestOverviewScopesToAnOrganization(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	s := New(Deps{Hub: hub, UI: testUI, Store: &fakeStore{}, ExtraRepos: func() []string { return []string{"o/a", "p/b"} }},
		Options{Mode: core.ModeLocal, Repos: []string{"o/a", "p/b"}})
	h := s.Handler()
	repos := func(target string) []string {
		var ov model.Overview
		rec := do(h, http.MethodGet, target, nil)
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &ov) != nil {
			t.Fatalf("%s: %d %s", target, rec.Code, rec.Body.String())
		}
		out := make([]string, len(ov.Repos))
		for i, r := range ov.Repos {
			out[i] = r.Repo
		}
		return out
	}
	if got := repos("/api/overview"); len(got) != 2 {
		t.Fatalf("no org: %v", got)
	}
	if got := repos("/api/overview?org=P"); len(got) != 1 || got[0] != "p/b" {
		t.Fatalf("org=P: %v", got)
	}
	if got := repos("/api/overview?org=nobody"); len(got) != 0 {
		t.Fatalf("org=nobody: %v", got)
	}
	if got := do(h, http.MethodGet, "/api/overview?org=a/b", nil).Code; got != http.StatusBadRequest {
		t.Fatalf("org=a/b: %d", got)
	}
}
