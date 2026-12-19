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
	"github.com/versatile-sh/mitoshi/internal/server/core"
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
	raw, _ := json.Marshal(aiPut{Version: version, Setting: s})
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
	has := func(role string, a Action) bool { return containsAction(roleActions[role], a) }
	for role, want := range map[string][2]bool{"viewer": {false, false}, "maintainer": {true, false}, "admin": {true, true}, "auditor": {false, false}} {
		if has(role, ActionUseAI) != want[0] || has(role, ActionAdminAI) != want[1] {
			t.Errorf("%s: use_ai=%v admin_ai=%v", role, has(role, ActionUseAI), has(role, ActionAdminAI))
		}
	}
	if !validAction(ActionUseAI) || !validAction(ActionAdminAI) {
		t.Fatal("new actions are not valid policy actions")
	}
}

func containsAction(list []Action, a Action) bool {
	for _, x := range list {
		if x == a {
			return true
		}
	}
	return false
}

func TestServerConfigAIBlockIsStrict(t *testing.T) {
	t.Parallel()
	base := strings.Replace(validConfig, `"session_key_env"`, `"ai": %s, "session_key_env"`, 1)
	for name, ai := range map[string]string{
		"unknown field": `{"enabled":false,"mystery":1}`,
		"disabled+set":  `{"enabled":false,"default":"x"}`,
		"no providers":  `{"enabled":true}`,
		"tenant fields": `{"enabled":true,"providers":[],"classes":["findings"]}`,
	} {
		if _, err := ParseConfig(strings.NewReader(strings.Replace(base, "%s", ai, 1))); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	if _, err := ParseConfig(strings.NewReader(strings.Replace(base, "%s", `{"enabled":false}`, 1))); err != nil {
		t.Fatalf("disabled block: %v", err)
	}
}
