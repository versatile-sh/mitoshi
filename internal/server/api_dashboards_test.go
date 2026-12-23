package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	dashboardsURL = "/api/dashboards"
	releasesURL   = dashboardsURL + "/releases"
)

const dashboardPolicy = `{
  "version": 1,
  "roles": {"admin": ["platform"], "maintainer": ["leads"], "viewer": ["team"]},
  "rules": [
    {"id": "admins", "effect": "allow", "subject": {"roles": ["admin"]}},
    {"id": "maintainers", "effect": "allow", "subject": {"roles": ["maintainer"]}},
    {"id": "viewers", "effect": "allow", "subject": {"roles": ["viewer"]}}
  ]
}`

func boardBody(version int64, name, parts string) string {
	return `{"version":` + strconv.FormatInt(version, 10) + `,"name":"` + name + `","root":{"dir":"row","size":1,"parts":[` + parts + `]}}`
}

const (
	costPart   = `{"id":"a","panel":"cost","size":0.5}`
	webPart    = `{"id":"b","panel":"repos","repo":"o/web","size":0.5}`
	secretPart = `{"id":"b","panel":"repos","repo":"o/secret","size":0.5}`
	hiddenPart = `{"id":"b","panel":"repos","hidden":true,"size":0.5}`
)

func dropBody(version int64) string {
	return `{"version":` + strconv.FormatInt(version, 10) + `}`
}

type dashboardFixture struct {
	*ssoFixture
	alice, bob, carol *http.Cookie
}

func newDashboardFixture(t *testing.T) *dashboardFixture {
	t.Helper()
	f := &dashboardFixture{ssoFixture: newSSOFixtureWith(t, dashboardPolicy)}
	f.allow("alice", "o/web", "o/secret")
	f.allow("bob", "o/web")
	f.allow("carol", "o/web")
	f.alice = f.signIn(t, "alice", []string{"platform"}, "alice")
	f.bob = f.signIn(t, "bob", []string{"leads"}, "bob")
	f.carol = f.signIn(t, "carol", []string{"team"}, "carol")
	return f
}

func (f *ssoFixture) change(c *http.Cookie, method, target, body string) *httptest.ResponseRecorder {
	return do(f.h, method, target, func(r *http.Request) {
		r.Body = io.NopCloser(strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", ssoPublicURL)
		if c != nil {
			r.AddCookie(c)
		}
	})
}

func boardOf(t *testing.T, rec *httptest.ResponseRecorder, status int) model.SharedBoard {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body)
	}
	var b model.SharedBoard
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	return b
}

type listedBoards struct {
	CanShare bool                `json:"can_share"`
	List     []model.SharedBoard `json:"list"`
}

func (f *ssoFixture) dashboardsOf(t *testing.T, c *http.Cookie) listedBoards {
	t.Helper()
	rec := f.get(dashboardsURL, c)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var out listedBoards
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (f *ssoFixture) dashboardRows(t *testing.T) []model.AuditEntry {
	t.Helper()
	var out []model.AuditEntry
	for _, e := range f.auditRows(t, "_system") {
		if strings.HasPrefix(e.Action, "dashboard.") {
			out = append(out, e)
		}
	}
	return out
}

func TestSharedDashboardsNeedASignedInPerson(t *testing.T) {
	t.Parallel()
	f := newDashboardFixture(t)
	for _, target := range []string{dashboardsURL, releasesURL} {
		if got := f.get(target, nil).Code; got != http.StatusUnauthorized {
			t.Errorf("GET %s: %d", target, got)
		}
	}
	for method, body := range map[string]string{http.MethodPut: boardBody(0, "Releases", costPart+","+webPart), http.MethodDelete: dropBody(1)} {
		if got := f.change(nil, method, releasesURL, body).Code; got != http.StatusUnauthorized {
			t.Errorf("%s: %d", method, got)
		}
	}
}

func TestADashboardIsSharedWithEverybodyByWhoMay(t *testing.T) {
	t.Parallel()
	f := newDashboardFixture(t)
	if got := f.dashboardsOf(t, f.carol); got.CanShare || got.List == nil || len(got.List) != 0 {
		t.Fatalf("before anybody shared one: %+v", got)
	}
	made := boardOf(t, f.change(f.bob, http.MethodPut, releasesURL, boardBody(0, "  Releases ", costPart+","+webPart)), http.StatusCreated)
	if made.ID != "releases" || made.Name != "Releases" || made.Version <= 0 || !made.UpdatedAt.Equal(f.now) {
		t.Fatalf("shared = %+v", made)
	}
	for who, tc := range map[string]struct {
		cookie *http.Cookie
		may    bool
	}{"an admin": {f.alice, true}, "a maintainer": {f.bob, true}, "a viewer": {f.carol, false}} {
		got := f.dashboardsOf(t, tc.cookie)
		if got.CanShare != tc.may || len(got.List) != 1 || got.List[0].Name != "Releases" || got.List[0].Version != made.Version {
			t.Errorf("%s: %+v", who, got)
		}
		b := boardOf(t, f.get(releasesURL, tc.cookie), http.StatusOK)
		if p := b.Root.Panels(); len(p) != 2 || p[1].Repo != "o/web" || p[1].Hidden {
			t.Errorf("%s reads %+v", who, b)
		}
	}
	if got := f.get(dashboardsURL+"/nothing", f.carol).Code; got != http.StatusNotFound {
		t.Errorf("a dashboard nobody shared: %d", got)
	}
}

func TestAViewerChangesNoSharedDashboard(t *testing.T) {
	t.Parallel()
	f := newDashboardFixture(t)
	made := boardOf(t, f.change(f.alice, http.MethodPut, releasesURL, boardBody(0, "Releases", costPart+","+webPart)), http.StatusCreated)
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"a change":  f.change(f.carol, http.MethodPut, releasesURL, boardBody(made.Version, "Mine", costPart+","+webPart)),
		"a new one": f.change(f.carol, http.MethodPut, dashboardsURL+"/mine", boardBody(0, "Mine", costPart+","+webPart)),
		"a removal": f.change(f.carol, http.MethodDelete, releasesURL, dropBody(made.Version)),
	} {
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if got := f.dashboardsOf(t, f.carol); len(got.List) != 1 || got.List[0].Name != "Releases" {
		t.Fatalf("after the refusals: %+v", got)
	}
}

func TestASharedDashboardNamesNoRepositoryToWhoMayNotReadIt(t *testing.T) {
	t.Parallel()
	f := newDashboardFixture(t)
	made := boardOf(t, f.change(f.alice, http.MethodPut, releasesURL, boardBody(0, "Releases", costPart+","+secretPart)), http.StatusCreated)
	if p := made.Root.Panels(); p[1].Repo != "o/secret" {
		t.Fatalf("who shared it reads %+v", p)
	}
	for _, target := range []string{dashboardsURL, releasesURL} {
		if body := f.get(target, f.carol).Body.String(); strings.Contains(body, "secret") {
			t.Fatalf("%s: %s", target, body)
		}
	}
	p := boardOf(t, f.get(releasesURL, f.carol), http.StatusOK).Root.Panels()
	if len(p) != 2 || !p[1].Hidden || p[1].Repo != "" || p[0].Hidden {
		t.Fatalf("carol reads %+v", p)
	}
}

func TestAnEditKeepsTheRepositoryItsAuthorMayNotRead(t *testing.T) {
	t.Parallel()
	f := newDashboardFixture(t)
	made := boardOf(t, f.change(f.alice, http.MethodPut, releasesURL, boardBody(0, "Releases", costPart+","+secretPart)), http.StatusCreated)
	rec := f.change(f.bob, http.MethodPut, releasesURL, boardBody(made.Version, "Every release", hiddenPart+","+costPart))
	next := boardOf(t, rec, http.StatusOK)
	if strings.Contains(rec.Body.String(), "secret") || !next.Root.Panels()[0].Hidden {
		t.Fatalf("bob reads %s", rec.Body)
	}
	if p := boardOf(t, f.get(releasesURL, f.alice), http.StatusOK).Root.Panels(); p[0].Repo != "o/secret" || p[0].Hidden {
		t.Fatalf("alice reads %+v", p)
	}
	for name, part := range map[string]string{
		"the name of one that is hidden": secretPart,
		"a hidden one on another panel":  strings.Replace(hiddenPart, `"b"`, `"c"`, 1),
		"the name of one that is not":    strings.Replace(secretPart, "o/secret", "o/nothing", 1),
	} {
		rec := f.change(f.bob, http.MethodPut, releasesURL, boardBody(next.Version, "Every release", costPart+","+part))
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "root.parts[1]") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	guess := f.change(f.bob, http.MethodPut, releasesURL, boardBody(next.Version, "A", costPart+","+secretPart)).Body.String()
	other := f.change(f.bob, http.MethodPut, releasesURL, boardBody(next.Version, "A", costPart+","+strings.Replace(secretPart, "o/secret", "o/nothing", 1))).Body.String()
	if problemsOf(t, guess) != problemsOf(t, other) {
		t.Fatalf("the answer tells a hidden repository from one that does not exist:\n%s\n%s", guess, other)
	}
}

func problemsOf(t *testing.T, body string) string {
	t.Helper()
	var p struct {
		Detail string             `json:"detail"`
		Errors []httpx.FieldError `json:"errors"`
	}
	if err := json.Unmarshal([]byte(body), &p); err != nil || len(p.Errors) == 0 {
		t.Fatalf("problem %s: %v", body, err)
	}
	return p.Detail + p.Errors[0].Field + p.Errors[0].Message
}

func TestTwoEditsOfOneVersionDoNotOverwriteEachOther(t *testing.T) {
	t.Parallel()
	f := newDashboardFixture(t)
	made := boardOf(t, f.change(f.alice, http.MethodPut, releasesURL, boardBody(0, "Releases", costPart+","+webPart)), http.StatusCreated)
	next := boardOf(t, f.change(f.bob, http.MethodPut, releasesURL, boardBody(made.Version, "By Bob", costPart+","+webPart)), http.StatusOK)
	if next.Version <= made.Version {
		t.Fatalf("version %d after %d", next.Version, made.Version)
	}
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"the second edit":        f.change(f.alice, http.MethodPut, releasesURL, boardBody(made.Version, "By Alice", costPart+","+webPart)),
		"another of the same id": f.change(f.alice, http.MethodPut, releasesURL, boardBody(0, "By Alice", costPart+","+webPart)),
		"a removal":              f.change(f.alice, http.MethodDelete, releasesURL, dropBody(made.Version)),
	} {
		if rec.Code != http.StatusConflict {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if b := boardOf(t, f.get(releasesURL, f.carol), http.StatusOK); b.Name != "By Bob" {
		t.Fatalf("the first edit is gone: %+v", b)
	}
	if rec := f.change(f.alice, http.MethodDelete, releasesURL, dropBody(next.Version)); rec.Code != http.StatusNoContent {
		t.Fatalf("a removal of the newest: %d %s", rec.Code, rec.Body)
	}
	if got := f.change(f.alice, http.MethodDelete, releasesURL, dropBody(next.Version)).Code; got != http.StatusNotFound {
		t.Fatalf("a second removal: %d", got)
	}
	if got := f.change(f.bob, http.MethodPut, releasesURL, boardBody(next.Version, "By Bob", costPart+","+webPart)).Code; got != http.StatusConflict {
		t.Fatalf("an edit of one that is gone: %d", got)
	}
}

func TestSharedDashboardsRefuseWhatCannotBeDrawn(t *testing.T) {
	t.Parallel()
	f := newDashboardFixture(t)
	both := costPart + "," + webPart
	cases := map[string]struct {
		target, body string
		want         int
	}{
		"an unknown field":  {releasesURL, strings.Replace(boardBody(0, "A", both), `"name"`, `"owner":"alice","name"`, 1), http.StatusBadRequest},
		"not json":          {releasesURL, `nope`, http.StatusBadRequest},
		"too large":         {releasesURL, boardBody(0, strings.Repeat("x", model.MaxSharedBoardBytes), both), http.StatusRequestEntityTooLarge},
		"no name":           {releasesURL, boardBody(0, " ", both), http.StatusUnprocessableEntity},
		"no panel":          {releasesURL, `{"version":0,"name":"A","root":{}}`, http.StatusUnprocessableEntity},
		"an id with a dot":  {dashboardsURL + "/a.b", boardBody(0, "A", both), http.StatusUnprocessableEntity},
		"a repo that is no": {releasesURL, boardBody(0, "A", strings.Replace(both, "o/web", "../etc", 1)), http.StatusUnprocessableEntity},
	}
	for name, tc := range cases {
		if rec := f.change(f.alice, http.MethodPut, tc.target, tc.body); rec.Code != tc.want {
			t.Errorf("%s: %d, want %d: %s", name, rec.Code, tc.want, rec.Body)
		}
	}
	for body, want := range map[string]int{"": http.StatusBadRequest, `{"version":"1"}`: http.StatusBadRequest, dropBody(0): http.StatusNotFound} {
		if got := f.change(f.alice, http.MethodDelete, releasesURL, body).Code; got != want {
			t.Errorf("a removal with the body %q: %d, want %d", body, got, want)
		}
	}
	if got := f.dashboardsOf(t, f.alice); len(got.List) != 0 || len(f.dashboardRows(t)) != 0 {
		t.Fatalf("a refused dashboard was kept or recorded: %+v", got)
	}
}

func TestSharedDashboardsHaveAnEnd(t *testing.T) {
	t.Parallel()
	f := newDashboardFixture(t)
	d, ok := f.store.(store.Dashboards)
	if !ok {
		t.Fatal("the store keeps no dashboards")
	}
	for i := range model.MaxSharedBoards {
		b := model.SharedBoard{ID: "b" + strconv.Itoa(i), Name: "B", UpdatedAt: f.now, Root: model.BoardNode{ID: "a", Panel: "cost", Size: 1}}
		if _, err := d.PutDashboard(t.Context(), b, 0); err != nil {
			t.Fatal(err)
		}
	}
	rec := f.change(f.alice, http.MethodPut, releasesURL, boardBody(0, "Releases", costPart+","+webPart))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "delete one first") {
		t.Fatalf("one more: %d %s", rec.Code, rec.Body)
	}
}

func TestChangesOfSharedDashboardsAreRecordedWithoutTheirContent(t *testing.T) {
	t.Parallel()
	f := newDashboardFixture(t)
	made := boardOf(t, f.change(f.alice, http.MethodPut, releasesURL, boardBody(0, "Releases", costPart+","+secretPart)), http.StatusCreated)
	same := boardOf(t, f.change(f.alice, http.MethodPut, releasesURL, boardBody(made.Version, "Releases", costPart+","+secretPart)), http.StatusOK)
	if same.Version != made.Version {
		t.Fatalf("saving the same again made version %d of %d", same.Version, made.Version)
	}
	next := boardOf(t, f.change(f.bob, http.MethodPut, releasesURL, boardBody(made.Version, "Every release", costPart+","+webPart)), http.StatusOK)
	f.change(f.alice, http.MethodDelete, releasesURL, dropBody(next.Version))
	rows := f.dashboardRows(t)
	want := []struct{ action, actor string }{{"dashboard.share", "alice"}, {"dashboard.update", "bob"}, {"dashboard.delete", "alice"}}
	if len(rows) != len(want) {
		t.Fatalf("rows = %+v", rows)
	}
	for i, w := range want {
		if e := rows[i]; e.Action != w.action || !strings.Contains(e.Actor, w.actor) || e.Target != "releases" || strings.Contains(e.Detail, "secret") || strings.Contains(e.Detail, "Release") {
			t.Errorf("row %d = %+v, want %s by %s", i, e, w.action, w.actor)
		}
	}
}

func TestAChangeThatCannotBeRecordedIsNotMade(t *testing.T) {
	t.Parallel()
	f, admin := govAdmin(t)
	kept := f.keepDashboards(t)
	f.st.mu.Lock()
	f.st.auditErr = errors.New("audit store down")
	f.st.mu.Unlock()
	rec := do(f.h, http.MethodPut, releasesURL, func(r *http.Request) {
		govWrite(admin, "https://va.example.com")(r)
		r.Header.Set("Content-Type", "application/json")
		r.Body = io.NopCloser(strings.NewReader(boardBody(0, "Releases", costPart+","+webPart)))
	})
	if rec.Code < http.StatusInternalServerError {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if all, err := kept.Dashboards(t.Context()); err != nil || len(all) != 0 {
		t.Fatalf("kept without a record: %+v %v", all, err)
	}
}

type keptBoards = store.Dashboards

type boardStore struct {
	*fakeStore
	keptBoards
}

func (f *bindingFixture) keepDashboards(t *testing.T) store.Dashboards {
	t.Helper()
	mem, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	kept := mem.(store.Dashboards)
	policy := rbac.BindingsPolicy()
	f.srv = newTestServer(t, newFakeHub(), &boardStore{fakeStore: f.st, keptBoards: kept}, Options{
		Mode: core.ModeServer, Auth: f.auth, Repos: []string{"o/web"}, SecureCookies: true, Policy: policy,
		Authz: &guard.PolicyAuthorizer{Auth: f.auth, Policy: policy},
	})
	f.h = f.srv.Handler()
	return kept
}

func TestAServerWithoutAccountsSharesNothing(t *testing.T) {
	t.Parallel()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s := New(Deps{Hub: newFakeHub(), UI: testUI, Store: st, LocalStore: st}, Options{Mode: core.ModeLocal, Repos: []string{"o/r"}})
	h := s.Handler()
	if _, said := decode(t, do(h, http.MethodGet, "/api/config", nil))["shared_dashboards"]; said {
		t.Error("the page is told that dashboards can be shared")
	}
	if got := do(h, http.MethodGet, dashboardsURL, nil).Code; got != http.StatusNotFound {
		t.Errorf("GET: %d", got)
	}
	if got := send(h, http.MethodPut, releasesURL, boardBody(0, "A", costPart+","+webPart)).Code; got != http.StatusNotFound {
		t.Errorf("PUT: %d", got)
	}
}

func TestThePageLearnsThatDashboardsCanBeShared(t *testing.T) {
	t.Parallel()
	f := newDashboardFixture(t)
	if got := decode(t, f.get("/api/config", f.carol))["shared_dashboards"]; got != true {
		t.Errorf("signed in: %v", got)
	}
	if _, said := decode(t, f.get("/api/config", nil))["shared_dashboards"]; said {
		t.Error("signed out: the page is told about dashboards")
	}
}

func TestATokenReadsSharedDashboardsAndChangesThemOnlyAsAnAdministrator(t *testing.T) {
	t.Parallel()
	f := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "admin"}}, "o/web")
	f.setMember(auth.Membership{Orgs: []string{"acme"}}, nil)
	f.readable["tok-alice|o/web"] = true
	f.keepDashboards(t)
	c := login(t, f.authFixture, f.h)
	with := func(scope string) func(method, body string) int {
		secret := createToken(t, f, c, `{"name":"`+scope+`","scopes":["`+scope+`"],"expires_in_days":1}`).Secret
		return func(method, body string) int {
			return do(f.h, method, releasesURL, func(r *http.Request) {
				r.Header.Set("Authorization", "Bearer "+secret)
				r.Header.Set("Origin", "https://va.example.com")
				r.Header.Set("Content-Type", "application/json")
				r.Body = io.NopCloser(strings.NewReader(body))
			}).Code
		}
	}
	body := boardBody(0, "Releases", costPart+","+webPart)
	read, admin := with("read"), with("admin")
	if got := read(http.MethodPut, body); got < 400 {
		t.Errorf("a token that reads shared a dashboard: %d", got)
	}
	if got := admin(http.MethodPut, body); got != http.StatusCreated {
		t.Errorf("a token of an administrator: %d", got)
	}
	if got := read(http.MethodGet, ""); got != http.StatusOK {
		t.Errorf("a token that reads: %d", got)
	}
}
