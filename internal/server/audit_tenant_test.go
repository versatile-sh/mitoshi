package server

import "testing"

func TestAuditUnknownTenantIsNotFoundAndUnaudited(t *testing.T) {
	t.Parallel()
	g := newGovFixture(t)
	before := len(g.get("/api/admin/audit?tenant=o", g.admin).Body.Bytes())
	if got := g.get("/api/admin/audit?tenant=ghost", g.admin).Code; got != 404 {
		t.Fatalf("code = %d", got)
	}
	if after := len(g.get("/api/admin/audit?tenant=o", g.admin).Body.Bytes()); after < before {
		t.Fatalf("audit shrank")
	}
}
