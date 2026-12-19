package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	aipolicy "github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/ai/provider/builtin"
	"github.com/versatile-sh/mitoshi/internal/server/aiapi"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

func aiOperator(t *testing.T) aipolicy.Operator {
	t.Helper()
	builtin.Register()
	op := aipolicy.Operator{
		Enabled: true,
		Providers: []provider.Entry{
			{ID: "anthropic", Kind: "anthropic", Locality: provider.External, APIKeyEnv: "ANTHROPIC_API_KEY", Models: []string{"claude-opus-5-5"}},
		},
		Default: aipolicy.Default{Provider: "anthropic", Model: "claude-opus-5-5"},
		Budgets: aipolicy.Budgets{UserDayMicroUSD: 5_000_000, TenantDayMicroUSD: 50_000_000},
		Prices:  map[string]aipolicy.Price{"claude-opus-5-5": {InputMicroUSD: 5_000_000, OutputMicroUSD: 25_000_000}},
	}
	if err := op.Normalize(); err != nil {
		t.Fatal(err)
	}
	return op
}

func aiBody(version int, mutate func(*aipolicy.Setting)) string {
	s := aipolicy.Setting{Enabled: true, Provider: "anthropic", Model: "claude-opus-5-5", Classes: []aipolicy.Class{aipolicy.ClassRunMetadata}}
	if mutate != nil {
		mutate(&s)
	}
	raw, _ := json.Marshal(aiapi.AIPut{Version: version, Setting: s})
	return string(raw)
}

func TestAIEndpointsAreHiddenFromNonAdmins(t *testing.T) {
	t.Parallel()
	f, c := govViewer(t)
	f.srv.opt.AI = core.AIOptions{Operator: aiOperator(t), Store: aipolicy.NewMemoryStore()}
	f.srv.resyncAPI()
	if code, _ := doBody(f.h, http.MethodGet, "/api/admin/ai", "", govWrite(c, "")); code != http.StatusNotFound {
		t.Fatalf("viewer GET = %d", code)
	}
	if code, _ := doBody(f.h, http.MethodPut, "/api/admin/ai", aiBody(0, nil), govWrite(c, govOrigin)); code != http.StatusNotFound {
		t.Fatalf("viewer PUT = %d", code)
	}
	if code, _ := doBody(f.h, http.MethodGet, "/api/admin/ai", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("anonymous GET = %d", code)
	}
	if len(govEntries(f.st, "ai.settings.update")) != 0 {
		t.Fatal("a refused write was audited as an update")
	}
}

func TestAISettingWriteIsVersionedValidatedAndAudited(t *testing.T) {
	t.Parallel()
	f, c := govAdmin(t)
	f.srv.opt.AI = core.AIOptions{Operator: aiOperator(t), Store: aipolicy.NewMemoryStore()}
	f.srv.resyncAPI()
	w := govWrite(c, govOrigin)

	code, body := doBody(f.h, http.MethodGet, "/api/admin/ai", "", w)
	if code != http.StatusOK || !strings.Contains(body, `"version":0`) || strings.Contains(body, "ANTHROPIC_API_KEY") || strings.Contains(body, "base_url") {
		t.Fatalf("GET = %d %s", code, body)
	}
	if code, body = doBody(f.h, http.MethodPut, "/api/admin/ai", aiBody(0, nil), w); code != http.StatusOK || !strings.Contains(body, `"version":1`) {
		t.Fatalf("PUT = %d %s", code, body)
	}
	if code, _ = doBody(f.h, http.MethodPut, "/api/admin/ai", aiBody(0, nil), w); code != http.StatusConflict {
		t.Fatalf("stale version = %d", code)
	}
	for name, mutate := range map[string]func(*aipolicy.Setting){
		"provider outside the allowlist": func(s *aipolicy.Setting) { s.Provider = "evil" },
		"budget above the operator":      func(s *aipolicy.Setting) { s.Budgets.UserDayMicroUSD = 99_000_000 },
		"unknown class":                  func(s *aipolicy.Setting) { s.Classes = []aipolicy.Class{"secrets"} },
	} {
		if code, _ = doBody(f.h, http.MethodPut, "/api/admin/ai", aiBody(1, mutate), w); code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d", name, code)
		}
	}
	if code, _ = doBody(f.h, http.MethodPut, "/api/admin/ai", `{"version":1,"setting":{"enabled":true,"base_url":"http://evil"}}`, w); code != http.StatusBadRequest {
		t.Errorf("tenant-supplied URL = %d", code)
	}
	if code, _ = doBody(f.h, http.MethodPut, "/api/admin/ai", aiBody(1, nil), govWrite(c, "https://evil.example")); code != http.StatusForbidden {
		t.Errorf("cross-site write = %d", code)
	}
	got := govEntries(f.st, "ai.settings.update")
	if len(got) != 1 || !strings.Contains(got[0].Detail, "before_digest=") || !strings.Contains(got[0].Detail, "after_digest=") {
		t.Fatalf("audit = %+v", got)
	}
}

func TestAISettingWriteFailsClosedWithoutAudit(t *testing.T) {
	t.Parallel()
	f, c := govAdmin(t)
	f.srv.opt.AI = core.AIOptions{Operator: aiOperator(t), Store: aipolicy.NewMemoryStore()}
	f.srv.resyncAPI()
	f.st.auditErr = errors.New("audit store down")
	w := govWrite(c, govOrigin)
	if code, _ := doBody(f.h, http.MethodPut, "/api/admin/ai", aiBody(0, nil), w); code != http.StatusInternalServerError {
		t.Fatalf("PUT with a down audit = %d", code)
	}
	f.st.auditErr = nil
	if _, body := doBody(f.h, http.MethodGet, "/api/admin/ai", "", w); !strings.Contains(body, `"version":0`) {
		t.Fatalf("the write survived a failed audit: %s", body)
	}
}

func TestAIWriteRefusedWhileOperatorHasItOff(t *testing.T) {
	t.Parallel()
	f, c := govAdmin(t)
	if code, _ := doBody(f.h, http.MethodPut, "/api/admin/ai", aiBody(0, nil), govWrite(c, govOrigin)); code != http.StatusConflict {
		t.Fatalf("PUT with operator AI off = %d", code)
	}
}

func TestAIActionsFollowTheRoleTable(t *testing.T) {
	t.Parallel()
	has := func(role string, a rbac.Action) bool { return containsAction(rbac.RoleActions[role], a) }
	for role, want := range map[string][2]bool{"viewer": {false, false}, "maintainer": {true, false}, "admin": {true, true}, "auditor": {false, false}} {
		if has(role, rbac.ActionUseAI) != want[0] || has(role, rbac.ActionAdminAI) != want[1] {
			t.Errorf("%s: use_ai=%v admin_ai=%v", role, has(role, rbac.ActionUseAI), has(role, rbac.ActionAdminAI))
		}
	}
	if !rbac.ValidAction(rbac.ActionUseAI) || !rbac.ValidAction(rbac.ActionAdminAI) {
		t.Fatal("new actions are not valid policy actions")
	}
}

func containsAction(list []rbac.Action, a rbac.Action) bool {
	for _, x := range list {
		if x == a {
			return true
		}
	}
	return false
}
