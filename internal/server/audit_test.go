package server

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/governance"
)

type govFixture struct {
	*ssoFixture
	admin, auditor, contractor *http.Cookie
}

func newGovFixture(t *testing.T) *govFixture {
	t.Helper()
	f := newSSOFixtureWith(t, ssoSystemPolicy)
	g := &govFixture{ssoFixture: f}
	g.admin = f.signIn(t, "alice", []string{"platform"}, "alice")
	g.auditor = f.signIn(t, "dave", []string{"auditors"}, "dave")
	g.contractor = f.signIn(t, "carol", []string{"contractors"}, "carol")
	return g
}

func (g *govFixture) record(t *testing.T, n int, actor, action, detail string) {
	t.Helper()
	for i := 0; i < n; i++ {
		e := model.AuditEntry{T: g.now.Add(time.Duration(i) * time.Minute), Actor: actor, Action: action, Target: "o/web", Detail: detail}
		if err := g.store.Audit(context.Background(), e); err != nil {
			t.Fatal(err)
		}
	}
}

func (g *govFixture) post(target, body string, c *http.Cookie, origin string) *httptest.ResponseRecorder {
	return do(g.h, http.MethodPost, target, func(r *http.Request) {
		r.Body = io.NopCloser(strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if c != nil {
			r.AddCookie(c)
		}
	})
}

func TestAuditListFiltersAndPaginates(t *testing.T) {
	t.Parallel()
	g := newGovFixture(t)
	g.record(t, 5, "zed", "export.test", "allow rule=r reason=ok")
	g.record(t, 2, "amy", "export.test", "deny rule=r reason=no")
	var seen []governance.AuditRow
	cursor := ""
	for page := 0; page < 10; page++ {
		rec := g.get("/api/admin/audit?tenant=o&action=export.test&limit=3&cursor="+cursor, g.admin)
		var v governance.AuditPageView
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &v) != nil {
			t.Fatalf("page %d: %d %s", page, rec.Code, rec.Body.String())
		}
		seen = append(seen, v.Entries...)
		if !v.More {
			break
		}
		if v.Next == "" {
			t.Fatal("more without a cursor")
		}
		cursor = v.Next
	}
	if len(seen) != 7 {
		t.Fatalf("seen = %d, want 7 across pages", len(seen))
	}
	for i := 1; i < len(seen); i++ {
		if seen[i].Seq == seen[i-1].Seq {
			t.Fatalf("duplicate seq %d across pages", seen[i].Seq)
		}
	}
	rec := g.get("/api/admin/audit?tenant=o&action=export.test&decision=deny&actor=AM", g.admin)
	var v governance.AuditPageView
	if json.Unmarshal(rec.Body.Bytes(), &v) != nil || len(v.Entries) != 2 || v.Entries[0].Decision != "deny" {
		t.Fatalf("filtered = %s", rec.Body.String())
	}
	if got := g.get("/api/admin/audit?tenant=o&decision=maybe", g.admin).Code; got != 400 {
		t.Fatalf("bad decision: %d", got)
	}
	if got := g.get("/api/admin/audit?tenant=o&cursor=%21%21", g.admin).Code; got != 400 {
		t.Fatalf("bad cursor: %d", got)
	}
	if got := g.get("/api/admin/audit?tenant=o&since=yesterday", g.admin).Code; got != 400 {
		t.Fatalf("bad since: %d", got)
	}
}

func TestAuditVerifyEndpointReportsIntactChain(t *testing.T) {
	t.Parallel()
	g := newGovFixture(t)
	g.record(t, 3, "zed", "verify.test", "")
	rec := g.get("/api/admin/audit/verify?tenant=o", g.auditor)
	var report governance.ChainReport
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &report) != nil || !report.OK || len(report.Tenants) != 1 || report.Tenants[0].Entries == 0 {
		t.Fatalf("verify = %d %s", rec.Code, rec.Body.String())
	}
	if got := g.get("/api/admin/audit/verify?tenant=o", g.contractor).Code; got != 404 {
		t.Fatalf("contractor: %d", got)
	}
	if got := g.get("/api/admin/audit/verify?tenant=o", nil).Code; got != 401 {
		t.Fatalf("anonymous: %d", got)
	}
}

func TestAuditExportIsAdminOnlyAndAudited(t *testing.T) {
	t.Parallel()
	g := newGovFixture(t)
	g.record(t, 1, "=HYPERLINK(x)", "export.test", "allow rule=r reason=ok")
	if got := g.get("/api/admin/audit/export?tenant=o", nil).Code; got != 401 {
		t.Fatalf("anonymous: %d", got)
	}
	for name, c := range map[string]*http.Cookie{"contractor": g.contractor, "auditor": g.auditor} {
		if got := g.get("/api/admin/audit/export?tenant=o", c).Code; got != 404 {
			t.Fatalf("%s: %d, want 404", name, got)
		}
	}
	if got := g.get("/api/admin/audit/export?tenant=o&format=xml", g.admin).Code; got != 400 {
		t.Fatalf("bad format: %d", got)
	}
	rec := g.get("/api/admin/audit/export?tenant=o&format=csv&action=export.test", g.admin)
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "audit.csv") {
		t.Fatalf("export = %d %v", rec.Code, rec.Header())
	}
	rows, err := csv.NewReader(rec.Body).ReadAll()
	if err != nil || len(rows) != 2 || rows[0][0] != "tenant" || rows[1][3] != "'=HYPERLINK(x)" {
		t.Fatalf("csv = %v err=%v", rows, err)
	}
	nd := g.get("/api/admin/audit/export?tenant=o&format=ndjson&action=export.test", g.admin)
	var row governance.AuditRow
	if nd.Code != 200 || json.Unmarshal([]byte(strings.TrimSpace(nd.Body.String())), &row) != nil || row.Actor != "=HYPERLINK(x)" {
		t.Fatalf("ndjson = %d %s", nd.Code, nd.Body.String())
	}
	exports := 0
	for _, e := range g.auditRows(t, "_system") {
		if e.Action == "audit.export" && strings.Contains(e.Detail, "format=csv") {
			exports++
		}
	}
	if exports != 1 {
		t.Fatalf("audited csv exports = %d, want 1", exports)
	}
}

func TestPolicyCheckDryRun(t *testing.T) {
	t.Parallel()
	g := newGovFixture(t)
	const body = `{"subject":{"login":"x","groups":["contractors"]},"action":"%s","resource":{"owner":"o","name":"web","topics":["public-ci"],"visibility":"public"}}`
	check := func(action string) (governance.PolicyCheckResult, int) {
		rec := g.post("/api/admin/policy/check", strings.Replace(body, "%s", action, 1), g.auditor, ssoPublicURL)
		var out governance.PolicyCheckResult
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out, rec.Code
	}
	got, code := check("read_runs")
	if code != 200 || !got.Allow || got.Rule != "contractors-public-ci" || got.Matched == nil || got.Matched.Effect != "allow" {
		t.Fatalf("read_runs = %+v %d", got, code)
	}
	got, code = check("export")
	if code != 200 || got.Allow || got.Rule != "default-deny" || got.Matched != nil {
		t.Fatalf("export = %+v %d", got, code)
	}
	if _, code = check("nuke"); code != 400 {
		t.Fatalf("unknown action: %d", code)
	}
	if rec := g.post("/api/admin/policy/check", strings.Replace(body, "%s", "read_runs", 1), g.contractor, ssoPublicURL); rec.Code != 404 {
		t.Fatalf("contractor: %d", rec.Code)
	}
	if rec := g.post("/api/admin/policy/check", strings.Replace(body, "%s", "read_runs", 1), g.admin, ""); rec.Code != 403 {
		t.Fatalf("no origin: %d", rec.Code)
	}
	if rec := g.post("/api/admin/policy/check", `{"unknown":1}`, g.admin, ssoPublicURL); rec.Code != 400 {
		t.Fatalf("unknown field: %d", rec.Code)
	}
	if rec := g.post("/api/admin/policy/check", `{}`, nil, ssoPublicURL); rec.Code != 401 {
		t.Fatalf("anonymous: %d", rec.Code)
	}
}

func TestPolicyRulesViewIsAdminOnly(t *testing.T) {
	t.Parallel()
	g := newGovFixture(t)
	rec := g.get("/api/admin/policy/rules", g.admin)
	var v governance.PolicyRulesView
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &v) != nil || len(v.Rules) != 4 || len(v.Grants["admin"]) == 0 {
		t.Fatalf("rules = %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "erin-gh") {
		t.Fatal("account links must not be exposed")
	}
	if got := g.get("/api/admin/policy/rules", g.contractor).Code; got != 404 {
		t.Fatalf("contractor: %d", got)
	}
}

func TestComplianceEndpointIsAdminOnly(t *testing.T) {
	t.Parallel()
	g := newGovFixture(t)
	rec := g.get("/api/admin/compliance", g.admin)
	var v governance.ComplianceView
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &v) != nil || v.Version == "" || v.SBOM.Embedded || v.SBOM.Note == "" {
		t.Fatalf("compliance = %d %s", rec.Code, rec.Body.String())
	}
	if got := g.get("/api/admin/compliance", g.contractor).Code; got != 404 {
		t.Fatalf("contractor: %d", got)
	}
}
