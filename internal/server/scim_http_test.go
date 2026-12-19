package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

var scimAddr atomic.Int64

type scimResp struct {
	code int
	hdr  http.Header
	body map[string]any
}

func scimCall(f *ssoFixture, method, path, body, token string) scimResp {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = fmt.Sprintf("198.51.100.%d:1", scimAddr.Add(1)%250+1)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/scim+json")
	}
	f.h.ServeHTTP(rec, req)
	out := scimResp{code: rec.Code, hdr: rec.Header()}
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	}
	return out
}

func scimOK(t *testing.T, f *ssoFixture, method, path, body string, want int) scimResp {
	t.Helper()
	r := scimCall(f, method, path, body, ssoScimToken)
	if r.code != want {
		t.Fatalf("%s %s = %d (%v), want %d", method, path, r.code, r.body, want)
	}
	if want != http.StatusNoContent && !strings.HasPrefix(r.hdr.Get("Content-Type"), "application/scim+json") {
		t.Fatalf("%s %s content type %q", method, path, r.hdr.Get("Content-Type"))
	}
	return r
}

func (r scimResp) str(k string) string {
	s, _ := r.body[k].(string)
	return s
}

func (r scimResp) resources() []map[string]any {
	raw, _ := r.body["Resources"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, v := range raw {
		out = append(out, v.(map[string]any))
	}
	return out
}

func scimUserBody(userName, ext string) string {
	return fmt.Sprintf(`{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],"userName":%q,"externalId":%q,"name":{"givenName":"A","familyName":"B"},"emails":[{"value":%q,"type":"work","primary":true}],"active":true}`, userName, ext, userName)
}

func scimUser(t *testing.T, f *ssoFixture, userName, ext string) string {
	t.Helper()
	return scimOK(t, f, http.MethodPost, "/scim/v2/Users", scimUserBody(userName, ext), http.StatusCreated).str("id")
}

func scimAuditActions(t *testing.T, f *ssoFixture) []string {
	t.Helper()
	var out []string
	for _, r := range f.auditRows(t, "_system") {
		out = append(out, r.Action)
	}
	return out
}

func urlEscape(s string) string {
	return strings.NewReplacer(" ", "%20", `"`, "%22", "@", "%40").Replace(s)
}

func TestSCIMRejectsMissingAndWrongToken(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	calls := []struct{ method, path, body string }{
		{"GET", "/scim/v2/ServiceProviderConfig", ""}, {"GET", "/scim/v2/ResourceTypes", ""}, {"GET", "/scim/v2/Schemas", ""},
		{"POST", "/scim/v2/Users", scimUserBody("a@corp.example", "1")}, {"GET", "/scim/v2/Users", ""}, {"GET", "/scim/v2/Users/x", ""},
		{"PUT", "/scim/v2/Users/x", scimUserBody("a@corp.example", "1")}, {"PATCH", "/scim/v2/Users/x", `{"Operations":[]}`}, {"DELETE", "/scim/v2/Users/x", ""},
		{"POST", "/scim/v2/Groups", `{"displayName":"g"}`}, {"GET", "/scim/v2/Groups", ""}, {"GET", "/scim/v2/Groups/x", ""},
		{"PUT", "/scim/v2/Groups/x", `{"displayName":"g"}`}, {"PATCH", "/scim/v2/Groups/x", `{"Operations":[]}`}, {"DELETE", "/scim/v2/Groups/x", ""},
	}
	for _, tok := range []string{"", "wrong", ssoScimToken + "x"} {
		for _, c := range calls {
			r := scimCall(f, c.method, c.path, c.body, tok)
			if r.code != http.StatusUnauthorized {
				t.Fatalf("%s %s token %q = %d", c.method, c.path, tok, r.code)
			}
			if r.hdr.Get("Content-Type") != "application/scim+json" || r.str("status") != "401" || r.body["schemas"] == nil {
				t.Fatalf("%s %s: not a SCIM error: %v", c.method, c.path, r.body)
			}
		}
	}
	if got := scimCall(f, "GET", "/scim/v2/Users", "", ssoScimToken).code; got != http.StatusOK {
		t.Fatalf("valid token: %d", got)
	}
}

func TestSCIMDiscovery(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	cfg := scimOK(t, f, "GET", "/scim/v2/ServiceProviderConfig", "", 200)
	if cfg.body["patch"].(map[string]any)["supported"] != true || cfg.body["filter"].(map[string]any)["supported"] != true || cfg.body["bulk"].(map[string]any)["supported"] != false {
		t.Fatalf("config = %v", cfg.body)
	}
	if schemes := cfg.body["authenticationSchemes"].([]any); len(schemes) != 1 || schemes[0].(map[string]any)["type"] != "oauthbearertoken" {
		t.Fatalf("schemes = %v", schemes)
	}
	rt := scimOK(t, f, "GET", "/scim/v2/ResourceTypes", "", 200)
	if rt.body["totalResults"] != float64(2) {
		t.Fatalf("resource types = %v", rt.body)
	}
	one := scimOK(t, f, "GET", "/scim/v2/ResourceTypes/Group", "", 200)
	if one.str("endpoint") != "/Groups" {
		t.Fatalf("group type = %v", one.body)
	}
	sc := scimOK(t, f, "GET", "/scim/v2/Schemas", "", 200)
	if sc.body["totalResults"] != float64(2) {
		t.Fatalf("schemas = %v", sc.body)
	}
	if got := scimOK(t, f, "GET", "/scim/v2/Schemas/urn:ietf:params:scim:schemas:core:2.0:User", "", 200).str("name"); got != "User" {
		t.Fatalf("user schema name = %q", got)
	}
	scimOK(t, f, "GET", "/scim/v2/Schemas/nope", "", 404)
}

func TestSCIMUserLifecycle(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	created := scimOK(t, f, "POST", "/scim/v2/Users", scimUserBody("alice@corp.example", "ext-a"), 201)
	id := created.str("id")
	if id == "" || created.hdr.Get("Location") != "/scim/v2/Users/"+id || created.body["active"] != true || created.body["meta"].(map[string]any)["resourceType"] != "User" {
		t.Fatalf("created = %v %v", created.body, created.hdr)
	}
	dup := scimCall(f, "POST", "/scim/v2/Users", scimUserBody("ALICE@corp.example", "other"), ssoScimToken)
	if dup.code != 409 || dup.str("scimType") != "uniqueness" || dup.str("status") != "409" {
		t.Fatalf("duplicate = %d %v", dup.code, dup.body)
	}
	for _, body := range []string{`{`, `{"userName":""}`, `{"userName":"x","active":"maybe"}`} {
		if r := scimCall(f, "POST", "/scim/v2/Users", body, ssoScimToken); r.code != 400 {
			t.Fatalf("body %q = %d", body, r.code)
		}
	}
	if got := scimOK(t, f, "GET", "/scim/v2/Users/"+id, "", 200); got.str("userName") != "alice@corp.example" {
		t.Fatalf("get = %v", got.body)
	}
	missing := scimCall(f, "GET", "/scim/v2/Users/nope", "", ssoScimToken)
	if missing.code != 404 || missing.str("status") != "404" || missing.hdr.Get("Content-Type") != "application/scim+json" {
		t.Fatalf("missing = %d %v", missing.code, missing.body)
	}
	put := scimOK(t, f, "PUT", "/scim/v2/Users/"+id, `{"userName":"alice@corp.example","externalId":"ext-a","displayName":"Alice P","name":{"givenName":"Alice","familyName":"P"},"emails":[{"value":"alice@corp.example","type":"work","primary":true},{"value":"a2@corp.example","type":"home"}]}`, 200)
	if put.str("displayName") != "Alice P" || len(put.body["emails"].([]any)) != 2 || put.body["active"] != true {
		t.Fatalf("put = %v", put.body)
	}
	patched := scimOK(t, f, "PATCH", "/scim/v2/Users/"+id, `{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[{"op":"Replace","path":"emails[type eq \"work\"].value","value":"alice@new.example"},{"op":"Add","path":"name.givenName","value":"Al"}]}`, 200)
	if patched.body["emails"].([]any)[0].(map[string]any)["value"] != "alice@new.example" || patched.body["name"].(map[string]any)["givenName"] != "Al" {
		t.Fatalf("patched = %v", patched.body)
	}
	if r := scimCall(f, "PATCH", "/scim/v2/Users/"+id, `{"Operations":[{"op":"explode","path":"active"}]}`, ssoScimToken); r.code != 400 || r.str("scimType") != "invalidSyntax" {
		t.Fatalf("bad patch = %d %v", r.code, r.body)
	}
	if r := scimCall(f, "PATCH", "/scim/v2/Users/nope", `{"Operations":[{"op":"replace","path":"active","value":false}]}`, ssoScimToken); r.code != 404 {
		t.Fatalf("patch missing = %d", r.code)
	}
	other := scimUser(t, f, "bob@corp.example", "ext-b")
	if r := scimCall(f, "PATCH", "/scim/v2/Users/"+other, `{"Operations":[{"op":"replace","path":"userName","value":"alice@corp.example"}]}`, ssoScimToken); r.code != 409 {
		t.Fatalf("rename onto an existing user = %d", r.code)
	}
	scimOK(t, f, "DELETE", "/scim/v2/Users/"+id, "", 204)
	scimOK(t, f, "GET", "/scim/v2/Users/"+id, "", 404)
	got := scimAuditActions(t, f)
	for _, a := range []string{"scim.user.create", "scim.user.update", "scim.user.patch", "scim.user.delete", "scim.deprovision"} {
		if !slices.Contains(got, a) {
			t.Errorf("audit lacks %s: %v", a, got)
		}
	}
}

func TestSCIMUserListFilterAndPaging(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	for i := range 5 {
		scimUser(t, f, fmt.Sprintf("user%d@corp.example", i), fmt.Sprintf("ext-%d", i))
	}
	byName := scimOK(t, f, "GET", "/scim/v2/Users?filter="+urlEscape(`userName eq "USER3@corp.example"`), "", 200)
	if byName.body["totalResults"] != float64(1) || byName.resources()[0]["externalId"] != "ext-3" {
		t.Fatalf("by userName = %v", byName.body)
	}
	byExt := scimOK(t, f, "GET", "/scim/v2/Users?filter="+urlEscape(`externalId eq "ext-4"`), "", 200)
	if byExt.body["totalResults"] != float64(1) || byExt.resources()[0]["userName"] != "user4@corp.example" {
		t.Fatalf("by externalId = %v", byExt.body)
	}
	none := scimOK(t, f, "GET", "/scim/v2/Users?filter="+urlEscape(`userName eq "ghost"`), "", 200)
	if none.body["totalResults"] != float64(0) || none.body["Resources"] == nil || len(none.resources()) != 0 {
		t.Fatalf("no match = %v", none.body)
	}
	if r := scimCall(f, "GET", "/scim/v2/Users?filter="+urlEscape(`userName co "a"`), "", ssoScimToken); r.code != 400 || r.str("scimType") != "invalidFilter" {
		t.Fatalf("bad filter = %d %v", r.code, r.body)
	}
	page := scimOK(t, f, "GET", "/scim/v2/Users?startIndex=2&count=2", "", 200)
	got := page.resources()
	if page.body["totalResults"] != float64(5) || page.body["startIndex"] != float64(2) || page.body["itemsPerPage"] != float64(2) || len(got) != 2 ||
		got[0]["userName"] != "user1@corp.example" || got[1]["userName"] != "user2@corp.example" {
		t.Fatalf("page = %v", page.body)
	}
	last := scimOK(t, f, "GET", "/scim/v2/Users?startIndex=5&count=100", "", 200)
	if len(last.resources()) != 1 || last.body["itemsPerPage"] != float64(1) {
		t.Fatalf("last page = %v", last.body)
	}
	beyond := scimOK(t, f, "GET", "/scim/v2/Users?startIndex=50", "", 200)
	if len(beyond.resources()) != 0 || beyond.body["totalResults"] != float64(5) {
		t.Fatalf("beyond = %v", beyond.body)
	}
	countOnly := scimOK(t, f, "GET", "/scim/v2/Users?count=0", "", 200)
	if len(countOnly.resources()) != 0 || countOnly.body["totalResults"] != float64(5) {
		t.Fatalf("count=0 = %v", countOnly.body)
	}
	clamped := scimOK(t, f, "GET", "/scim/v2/Users?startIndex=-4&count=-1", "", 200)
	if clamped.body["startIndex"] != float64(1) || len(clamped.resources()) != 0 {
		t.Fatalf("clamped = %v", clamped.body)
	}
	if r := scimCall(f, "GET", "/scim/v2/Users?startIndex=abc", "", ssoScimToken); r.code != 400 {
		t.Fatalf("non numeric startIndex = %d", r.code)
	}
}

func TestSCIMDeactivateRevokesSessionsAndReactivateRestoresSignIn(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		deactivate string
		reactivate string
	}{
		{"okta", `{"Operations":[{"op":"replace","value":{"active":false}}]}`, `{"Operations":[{"op":"replace","value":{"active":true}}]}`},
		{"entra", `{"Operations":[{"op":"Replace","path":"active","value":"False"}]}`, `{"Operations":[{"op":"Replace","path":"active","value":"True"}]}`},
		{"put", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newSSOFixture(t)
			c := f.signIn(t, "alice", []string{"platform"}, "alice")
			f.allow("alice", "o/web")
			bystander := f.signIn(t, "carol", []string{"contractors"}, "carol")
			f.allow("carol", "o/web")
			id := scimUser(t, f, "alice@corp.example", "ext-a")
			scimUser(t, f, "carol@corp.example", "ext-c")
			if got := f.get("/api/runs?repo=o/web", c).Code; got != 200 {
				t.Fatalf("before: %d", got)
			}
			if tc.deactivate == "" {
				scimOK(t, f, "PUT", "/scim/v2/Users/"+id, `{"userName":"alice@corp.example","externalId":"ext-a","active":false}`, 200)
			} else {
				scimOK(t, f, "PATCH", "/scim/v2/Users/"+id, tc.deactivate, 200)
			}
			if got := f.get("/api/runs?repo=o/web", c).Code; got != 401 {
				t.Fatalf("session survived deactivation: %d", got)
			}
			if got := f.get("/api/runs?repo=o/web", bystander).Code; got != 200 {
				t.Fatalf("another user was revoked: %d", got)
			}
			if res := f.idpLogin(t, nil, f.idToken("alice", []string{"platform"}, nil)); res.session != nil {
				t.Fatalf("deactivated user signed in: %d", res.code)
			}
			if got := scimOK(t, f, "GET", "/scim/v2/Users/"+id, "", 200); got.body["active"] != false {
				t.Fatalf("active = %v", got.body["active"])
			}
			if tc.reactivate == "" {
				scimOK(t, f, "PUT", "/scim/v2/Users/"+id, `{"userName":"alice@corp.example","externalId":"ext-a","active":true}`, 200)
			} else {
				scimOK(t, f, "PATCH", "/scim/v2/Users/"+id, tc.reactivate, 200)
			}
			if res := f.idpLogin(t, nil, f.idToken("alice", []string{"platform"}, nil)); res.session == nil {
				t.Fatalf("reactivated user cannot sign in: %d", res.code)
			}
			got := scimAuditActions(t, f)
			for _, a := range []string{"scim.deprovision", "scim.user.reactivate"} {
				if !slices.Contains(got, a) {
					t.Errorf("audit lacks %s: %v", a, got)
				}
			}
		})
	}
}

func TestSCIMDeleteUserRevokesSessionsAndLegacyIdsStillWork(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	c := f.signIn(t, "alice", []string{"platform"}, "alice")
	f.allow("alice", "o/web")
	id := scimUser(t, f, "alice@corp.example", "ext-a")
	scimOK(t, f, "DELETE", "/scim/v2/Users/"+id, "", 204)
	if got := f.get("/api/runs?repo=o/web", c).Code; got != 401 {
		t.Fatalf("session survived delete: %d", got)
	}
	d := f.signIn(t, "dave", []string{"platform"}, "dave")
	f.allow("dave", "o/web")
	scimOK(t, f, "DELETE", "/scim/v2/Users/dave", "", 204)
	if got := f.get("/api/runs?repo=o/web", d).Code; got != 401 {
		t.Fatalf("legacy id deprovision: %d", got)
	}
}

func TestSCIMGroupLifecycle(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	u1 := scimUser(t, f, "u1@corp.example", "e1")
	u2 := scimUser(t, f, "u2@corp.example", "e2")
	u3 := scimUser(t, f, "u3@corp.example", "e3")
	if r := scimCall(f, "POST", "/scim/v2/Groups", `{"displayName":"Eng","members":[{"value":"ghost"}]}`, ssoScimToken); r.code != 400 || r.str("scimType") != "invalidValue" {
		t.Fatalf("unknown member = %d %v", r.code, r.body)
	}
	if r := scimCall(f, "POST", "/scim/v2/Groups", `{"displayName":""}`, ssoScimToken); r.code != 400 {
		t.Fatalf("no name = %d", r.code)
	}
	created := scimOK(t, f, "POST", "/scim/v2/Groups", fmt.Sprintf(`{"schemas":["urn:ietf:params:scim:schemas:core:2.0:Group"],"displayName":"Eng","externalId":"g-eng","members":[{"value":%q}]}`, u1), 201)
	gid := created.str("id")
	if created.hdr.Get("Location") != "/scim/v2/Groups/"+gid || len(created.body["members"].([]any)) != 1 {
		t.Fatalf("created = %v", created.body)
	}
	if r := scimCall(f, "POST", "/scim/v2/Groups", `{"displayName":"eng"}`, ssoScimToken); r.code != 409 {
		t.Fatalf("duplicate group = %d", r.code)
	}
	scimOK(t, f, "PATCH", "/scim/v2/Groups/"+gid, fmt.Sprintf(`{"Operations":[{"op":"add","path":"members","value":[{"value":%q,"display":"u2"}]}]}`, u2), 200)
	got := scimOK(t, f, "GET", "/scim/v2/Groups/"+gid, "", 200)
	if len(got.body["members"].([]any)) != 2 {
		t.Fatalf("after okta add = %v", got.body)
	}
	scimOK(t, f, "PATCH", "/scim/v2/Groups/"+gid, fmt.Sprintf(`{"Operations":[{"op":"Add","path":"members","value":[{"value":%q}]},{"op":"Remove","path":"members[value eq \"%s\"]"}]}`, u3, u1), 200)
	got = scimOK(t, f, "GET", "/scim/v2/Groups/"+gid, "", 200)
	var ids []string
	for _, m := range got.body["members"].([]any) {
		ids = append(ids, m.(map[string]any)["value"].(string))
	}
	slices.Sort(ids)
	want := []string{u2, u3}
	slices.Sort(want)
	if !slices.Equal(ids, want) {
		t.Fatalf("after entra add/remove = %v want %v", ids, want)
	}
	if r := scimCall(f, "PATCH", "/scim/v2/Groups/"+gid, `{"Operations":[{"op":"add","path":"members","value":[{"value":"ghost"}]}]}`, ssoScimToken); r.code != 400 {
		t.Fatalf("add unknown member = %d", r.code)
	}
	slim := scimOK(t, f, "GET", "/scim/v2/Groups/"+gid+"?excludedAttributes=members", "", 200)
	if _, has := slim.body["members"]; has {
		t.Fatalf("members not excluded: %v", slim.body)
	}
	list := scimOK(t, f, "GET", "/scim/v2/Groups?filter="+urlEscape(`displayName eq "ENG"`), "", 200)
	if list.body["totalResults"] != float64(1) || list.resources()[0]["id"] != gid {
		t.Fatalf("filter = %v", list.body)
	}
	if none := scimOK(t, f, "GET", "/scim/v2/Groups?filter="+urlEscape(`displayName eq "ops"`), "", 200); none.body["totalResults"] != float64(0) {
		t.Fatalf("no match = %v", none.body)
	}
	scimOK(t, f, "POST", "/scim/v2/Groups", `{"displayName":"Ops"}`, 201)
	page := scimOK(t, f, "GET", "/scim/v2/Groups?startIndex=2&count=1", "", 200)
	if page.body["totalResults"] != float64(2) || page.body["itemsPerPage"] != float64(1) || page.resources()[0]["displayName"] != "Ops" {
		t.Fatalf("page = %v", page.body)
	}
	put := scimOK(t, f, "PUT", "/scim/v2/Groups/"+gid, fmt.Sprintf(`{"displayName":"Engineering","members":[{"value":%q}]}`, u1), 200)
	if put.str("displayName") != "Engineering" || len(put.body["members"].([]any)) != 1 {
		t.Fatalf("put = %v", put.body)
	}
	scimOK(t, f, "DELETE", "/scim/v2/Users/"+u1, "", 204)
	if after := scimOK(t, f, "GET", "/scim/v2/Groups/"+gid, "", 200); after.body["members"] != nil {
		t.Fatalf("deleted user stayed a member: %v", after.body)
	}
	scimOK(t, f, "DELETE", "/scim/v2/Groups/"+gid, "", 204)
	scimOK(t, f, "GET", "/scim/v2/Groups/"+gid, "", 404)
	scimOK(t, f, "DELETE", "/scim/v2/Groups/"+gid, "", 404)
	actions := scimAuditActions(t, f)
	for _, a := range []string{"scim.group.create", "scim.group.patch", "scim.group.update", "scim.group.delete"} {
		if !slices.Contains(actions, a) {
			t.Errorf("audit lacks %s: %v", a, actions)
		}
	}
}

func newSCIMRoleFixture(t *testing.T) *ssoFixture {
	t.Helper()
	return newSSOFixtureTweaked(t, ssoPolicy, func(a *auth.Auth, o *Options) {
		store, err := rbac.NewBindingStore(nil, "")
		if err != nil {
			t.Fatal(err)
		}
		a.Bindings = store
		o.SCIMRoles = []rbac.GroupRole{{Group: "Platform Admins", Role: "admin"}}
	})
}

func TestSCIMGroupMembershipGrantsAndRevokesRoles(t *testing.T) {
	t.Parallel()
	f := newSCIMRoleFixture(t)
	if res := f.idpLogin(t, nil, f.idToken("alice", []string{"nobody"}, nil)); res.session != nil {
		t.Fatalf("a person with no binding and no SCIM group signed in: %d", res.code)
	}
	uid := scimUser(t, f, "alice@corp.example", "ext-a")
	gid := scimOK(t, f, "POST", "/scim/v2/Groups", fmt.Sprintf(`{"displayName":"Platform Admins","members":[{"value":%q}]}`, uid), 201).str("id")
	scimOK(t, f, "POST", "/scim/v2/Groups", `{"displayName":"Unmapped"}`, 201)
	c := f.signIn(t, "alice", []string{"nobody"}, "alice")
	f.allow("alice", "o/web")
	var grants []rbac.Grant
	for _, u := range f.auth.Users() {
		if u.Sub == "alice" {
			grants = u.Grants
		}
	}
	if len(grants) != 1 || grants[0].Role != "admin" || grants[0].Source != "scim: group=Platform Admins" {
		t.Fatalf("grants = %+v", grants)
	}
	if got := f.get("/api/runs?repo=o/web", c).Code; got != 200 {
		t.Fatalf("auditor through SCIM: %d", got)
	}
	scimOK(t, f, "PATCH", "/scim/v2/Groups/"+gid, fmt.Sprintf(`{"Operations":[{"op":"remove","path":"members[value eq \"%s\"]"}]}`, uid), 200)
	if got := f.get("/api/runs?repo=o/web", c).Code; got != 401 {
		t.Fatalf("session kept its role after leaving the group: %d", got)
	}
	scimOK(t, f, "PATCH", "/scim/v2/Groups/"+gid, fmt.Sprintf(`{"Operations":[{"op":"add","path":"members","value":[{"value":%q}]}]}`, uid), 200)
	c = f.signIn(t, "alice", []string{"nobody"}, "alice")
	if got := f.get("/api/runs?repo=o/web", c).Code; got != 200 {
		t.Fatalf("rejoined: %d", got)
	}
	scimOK(t, f, "PATCH", "/scim/v2/Users/"+uid, `{"Operations":[{"op":"replace","path":"active","value":false}]}`, 200)
	if got := f.get("/api/runs?repo=o/web", c).Code; got != 401 {
		t.Fatalf("deactivated member: %d", got)
	}
	scimOK(t, f, "PATCH", "/scim/v2/Users/"+uid, `{"Operations":[{"op":"replace","path":"active","value":true}]}`, 200)
	if res := f.idpLogin(t, nil, f.idToken("alice", []string{"nobody"}, nil)); res.session == nil {
		t.Fatalf("reactivated member cannot sign in: %d", res.code)
	}
	scimOK(t, f, "DELETE", "/scim/v2/Groups/"+gid, "", 204)
	if res := f.idpLogin(t, nil, f.idToken("alice", []string{"nobody"}, nil)); res.session != nil {
		t.Fatalf("deleted group still grants the role: %d", res.code)
	}
}

func TestSCIMUnmappedGroupGrantsNothing(t *testing.T) {
	t.Parallel()
	f := newSCIMRoleFixture(t)
	uid := scimUser(t, f, "alice@corp.example", "ext-a")
	scimOK(t, f, "POST", "/scim/v2/Groups", fmt.Sprintf(`{"displayName":"Unmapped","members":[{"value":%q}]}`, uid), 201)
	if res := f.idpLogin(t, nil, f.idToken("alice", []string{"nobody"}, nil)); res.session != nil {
		t.Fatalf("unmapped group granted access: %d", res.code)
	}
}
