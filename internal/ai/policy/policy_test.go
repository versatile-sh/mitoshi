package policy

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/ai/provider/builtin"
)

func init() { builtin.Register() }

type meter struct {
	spend Spend
	err   error
}

func (m meter) Spent(context.Context, string, string, time.Time) (Spend, error) {
	return m.spend, m.err
}

func operator() Operator {
	return Operator{
		Enabled: true,
		Providers: []provider.Entry{
			{ID: "anthropic", Kind: "anthropic", Locality: provider.External, APIKeyEnv: "ANTHROPIC_API_KEY", Models: []string{"claude-opus-5-5", "claude-sonnet-5-5"}},
			{ID: "vllm", Kind: "openai_compat", Locality: provider.Private, BaseURL: "http://vllm.ai.svc:8000/v1", Models: []string{"llama"}},
		},
		Default: Default{Provider: "anthropic", Model: "claude-opus-5-5"},
		Budgets: Budgets{UserDayMicroUSD: 5_000_000, TenantDayMicroUSD: 50_000_000},
		Prices:  map[string]Price{"claude-opus-5-5": {InputMicroUSD: 5_000_000, OutputMicroUSD: 25_000_000}, "claude-sonnet-5-5": {InputMicroUSD: 3_000_000, OutputMicroUSD: 15_000_000}},
		Egress:  Egress{AllowedHosts: []string{"api.anthropic.com"}},
	}
}

func normalized(t *testing.T, o Operator) Operator {
	t.Helper()
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	return o
}

func tenantSetting() Setting {
	return Setting{Enabled: true, Provider: "anthropic", Model: "claude-opus-5-5", Classes: []Class{ClassRunMetadata, ClassFindings}}
}

func input(t *testing.T) Input {
	return Input{Operator: normalized(t, operator()), Setting: tenantSetting(), Caller: Caller{Tenant: "acme", User: "ana", UseAI: true}, Meter: meter{}, Now: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)}
}

func TestDecide(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		mod  func(*Input)
		want Code
	}{
		{"allowed", func(*Input) {}, CodeOK},
		{"caller without use_ai", func(in *Input) { in.Caller.UseAI = false }, CodeForbidden},
		{"operator layer disabled", func(in *Input) { in.Operator = Operator{} }, CodeOperatorDisabled},
		{"tenant layer disabled", func(in *Input) { in.Setting.Enabled = false }, CodeTenantDisabled},
		{"zero tenant setting", func(in *Input) { in.Setting = Setting{} }, CodeTenantDisabled},
		{"provider outside the allowlist", func(in *Input) { in.Setting.Provider = "evil" }, CodeProvider},
		{"model outside the allowlist", func(in *Input) { in.Setting.Model = "gpt-9" }, CodeModel},
		{"model of another provider", func(in *Input) { in.Setting.Model = "llama" }, CodeModel},
		{"no meter fails closed", func(in *Input) { in.Meter = nil }, CodeMeter},
		{"meter error fails closed", func(in *Input) { in.Meter = meter{err: errors.New("down")} }, CodeMeter},
		{"negative spend fails closed", func(in *Input) { in.Meter = meter{spend: Spend{UserMicroUSD: -1}} }, CodeMeter},
		{"user budget spent", func(in *Input) { in.Meter = meter{spend: Spend{UserMicroUSD: 5_000_000}} }, CodeBudgetUser},
		{"tenant budget spent", func(in *Input) { in.Meter = meter{spend: Spend{TenantMicroUSD: 50_000_000}} }, CodeBudgetTenant},
		{"tenant budget lower than the operator", func(in *Input) {
			in.Setting.Budgets.UserDayMicroUSD = 1_000_000
			in.Meter = meter{spend: Spend{UserMicroUSD: 1_000_000}}
		}, CodeBudgetUser},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			in := input(t)
			c.mod(&in)
			d := Decide(context.Background(), in)
			if d.Code != c.want || d.Allow != (c.want == CodeOK) {
				t.Fatalf("code = %q allow = %v, want %q", d.Code, d.Allow, c.want)
			}
			if !d.Allow && (len(d.Classes) > 0 || d.Offers(ClassRunMetadata)) {
				t.Fatalf("a denied decision offers data: %+v", d)
			}
		})
	}
}

func TestDecideNeverRaisesBudgetsAboveTheOperator(t *testing.T) {
	t.Parallel()
	in := input(t)
	in.Setting.Budgets = Budgets{UserDayMicroUSD: 999_000_000, TenantDayMicroUSD: 999_000_000}
	d := Decide(context.Background(), in)
	if d.Budgets != in.Operator.Budgets {
		t.Fatalf("budgets = %+v, want the operator's %+v", d.Budgets, in.Operator.Budgets)
	}
	in.Setting.Budgets = Budgets{UserDayMicroUSD: 1, TenantDayMicroUSD: 2}
	if d = Decide(context.Background(), in); d.Budgets != (Budgets{UserDayMicroUSD: 1, TenantDayMicroUSD: 2}) {
		t.Fatalf("lowered budgets = %+v", d.Budgets)
	}
}

type tool struct {
	name  string
	class Class
}

func TestExternalProviderOffersOnlyTickedClasses(t *testing.T) {
	t.Parallel()
	tools := []tool{{"list_runs", ClassRunMetadata}, {"analyze_run", ClassFindings}, {"search_logs", ClassLogExcerpts}, {"samples", ClassSamples}, {"unknown", ""}, {"other", "made_up"}}
	d := Decide(context.Background(), input(t))
	got := Offered(d, tools, func(x tool) Class { return x.class })
	if len(got) != 2 || got[0].name != "list_runs" || got[1].name != "analyze_run" {
		t.Fatalf("offered = %+v", got)
	}
}

func TestPrivateProviderOffersEveryKnownClassWithoutTicks(t *testing.T) {
	t.Parallel()
	in := input(t)
	in.Setting = Setting{Enabled: true, Provider: "vllm", Model: "llama"}
	d := Decide(context.Background(), in)
	if !d.Allow {
		t.Fatalf("code = %q", d.Code)
	}
	for _, c := range AllClasses {
		if !d.Offers(c) {
			t.Errorf("private provider does not offer %q", c)
		}
	}
	if d.Offers("made_up") || d.Offers("") {
		t.Error("an unknown class was offered")
	}
}

func TestDecideCarriesOperatorLimitsAndRetention(t *testing.T) {
	t.Parallel()
	d := Decide(context.Background(), input(t))
	if d.Limits.MaxToolCalls != 8 || d.Limits.TurnSeconds != 120 || d.Limits.ActiveTurns != 2 {
		t.Fatalf("limits = %+v", d.Limits)
	}
	if d.RetentionDays != DefaultRetentionDays || d.AuditContent != AuditDigest {
		t.Fatalf("retention %d audit %q", d.RetentionDays, d.AuditContent)
	}
}

func TestSettingValidate(t *testing.T) {
	t.Parallel()
	op := normalized(t, operator())
	ok := tenantSetting().Normalized()
	if errs := ok.Validate(op); len(errs) != 0 {
		t.Fatalf("valid setting rejected: %v", errs)
	}
	cases := map[string]func(*Setting){
		"provider":                     func(s *Setting) { s.Provider = "evil" },
		"model":                        func(s *Setting) { s.Model = "llama" },
		"classes":                      func(s *Setting) { s.Classes = []Class{"secrets"} },
		"budgets.user_day_micro_usd":   func(s *Setting) { s.Budgets.UserDayMicroUSD = op.Budgets.UserDayMicroUSD + 1 },
		"budgets.tenant_day_micro_usd": func(s *Setting) { s.Budgets.TenantDayMicroUSD = -1 },
		"retention_days":               func(s *Setting) { s.RetentionDays = MaxRetentionDays + 1 },
		"audit_content":                func(s *Setting) { s.AuditContent = "raw" },
	}
	for field, mod := range cases {
		s := ok
		mod(&s)
		errs := s.Validate(op)
		if len(errs) != 1 || errs[0].Field != field {
			t.Errorf("%s: errors = %v", field, errs)
		}
	}
}

func TestSettingJSONHasNoURLOrKeyField(t *testing.T) {
	t.Parallel()
	for _, f := range []string{"base_url", "key_env", "api_key", "url"} {
		if strings.Contains(strings.ToLower(jsonKeys(Setting{})), f) {
			t.Errorf("tenant setting exposes %q", f)
		}
	}
}

func TestOperatorNormalize(t *testing.T) {
	t.Parallel()
	mutate := func(f func(*Operator)) Operator {
		o := operator()
		f(&o)
		return o
	}
	bad := map[string]Operator{
		"fake kind outside tests":   mutate(func(o *Operator) { o.Providers[0].Kind = "fake" }),
		"default model unlisted":    mutate(func(o *Operator) { o.Default.Model = "other" }),
		"fast model unlisted":       mutate(func(o *Operator) { o.Default.FastModel = "other" }),
		"bad effort":                mutate(func(o *Operator) { o.Default.Effort = "turbo" }),
		"no providers":              mutate(func(o *Operator) { o.Providers = nil }),
		"no budgets":                mutate(func(o *Operator) { o.Budgets = Budgets{} }),
		"unknown default":           mutate(func(o *Operator) { o.Default.Provider = "nope" }),
		"duplicate id":              mutate(func(o *Operator) { o.Providers[1].ID = "anthropic" }),
		"bad kind":                  mutate(func(o *Operator) { o.Providers[0].Kind = "grpc" }),
		"bad locality":              mutate(func(o *Operator) { o.Providers[0].Locality = "lan" }),
		"external without key":      mutate(func(o *Operator) { o.Providers[0].APIKeyEnv = "" }),
		"key env not a name":        mutate(func(o *Operator) { o.Providers[0].APIKeyEnv = "sk-live-abc" }),
		"external model no price":   mutate(func(o *Operator) { delete(o.Prices, "claude-sonnet-5-5") }),
		"external http":             mutate(func(o *Operator) { o.Providers[0].BaseURL = "http://api.anthropic.com" }),
		"external host not egress":  mutate(func(o *Operator) { o.Providers[0].BaseURL = "https://proxy.example.com" }),
		"url with credentials":      mutate(func(o *Operator) { o.Providers[1].BaseURL = "http://u:p@vllm:8000" }),
		"url with query":            mutate(func(o *Operator) { o.Providers[1].BaseURL = "http://vllm:8000/v1?x=1" }),
		"openai compat without url": mutate(func(o *Operator) { o.Providers[1].BaseURL = "" }),
		"limit out of range":        mutate(func(o *Operator) { o.Limits.MaxToolCalls = 99 }),
		"negative price":            mutate(func(o *Operator) { o.Prices["claude-opus-5-5"] = Price{InputMicroUSD: -1} }),
		"bad egress host":           mutate(func(o *Operator) { o.Egress.AllowedHosts = []string{"a b"} }),
		"model with space":          mutate(func(o *Operator) { o.Providers[1].Models = []string{"a b"} }),
	}
	for name, o := range bad {
		if err := o.Normalize(); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	o := operator()
	if err := o.Normalize(); err != nil || o.Limits.MaxToolCalls != 8 {
		t.Fatalf("valid operator: %v %+v", err, o.Limits)
	}
	var off Operator
	if err := off.Normalize(); err != nil {
		t.Fatalf("zero operator must be valid and off: %v", err)
	}
}

func TestMemoryStoreVersionsAndFailsClosedOnRecord(t *testing.T) {
	t.Parallel()
	st := NewMemoryStore()
	ctx := context.Background()
	digest := func(Setting) string { return "d" }
	v1, err := st.Put(ctx, "acme", 0, tenantSetting(), digest, nil)
	if err != nil || v1.Version != 1 {
		t.Fatalf("first put: %v %+v", err, v1)
	}
	if _, err := st.Put(ctx, "acme", 0, tenantSetting(), digest, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale version: %v", err)
	}
	boom := errors.New("audit down")
	if _, err := st.Put(ctx, "acme", 1, Setting{}, digest, func(Versioned, Versioned) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("record failure: %v", err)
	}
	got, _ := st.Get(ctx, "acme")
	if got.Version != 1 || !got.Setting.Enabled {
		t.Fatalf("a failed audit committed the write: %+v", got)
	}
	other, _ := st.Get(ctx, "other")
	if other.Version != 0 || other.Setting.Enabled {
		t.Fatalf("tenants are not isolated: %+v", other)
	}
}

func jsonKeys(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func TestEmbeddingsConfigNeedsAnOpenAICompatibleProviderListedModelAndBoundedDimensions(t *testing.T) {
	good := Embeddings{Enabled: true, Provider: "vllm", Model: "llama", Dimensions: 768}
	cases := map[string]Embeddings{
		"unknown provider": {Enabled: true, Provider: "nope", Model: "llama", Dimensions: 768},
		"anthropic":        {Enabled: true, Provider: "anthropic", Model: "claude-opus-5-5", Dimensions: 768},
		"unlisted model":   {Enabled: true, Provider: "vllm", Model: "other", Dimensions: 768},
		"zero dimensions":  {Enabled: true, Provider: "vllm", Model: "llama"},
		"too many":         {Enabled: true, Provider: "vllm", Model: "llama", Dimensions: 2001},
	}
	for name, e := range cases {
		o := operator()
		o.Retrieval.Embeddings = e
		if err := o.Normalize(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	o := operator()
	o.Retrieval.Embeddings = good
	if err := o.Normalize(); err != nil {
		t.Fatalf("a valid embeddings block was refused: %v", err)
	}
	off := operator()
	off.Enabled = false
	off.Retrieval.Embeddings = good
	if err := off.Normalize(); err == nil {
		t.Fatal("embeddings enabled while ai is disabled was accepted")
	}
	pinned := operator()
	pinned.Providers[1].Dimensions = 1024
	pinned.Retrieval.Embeddings = good
	if err := pinned.Normalize(); err == nil {
		t.Fatal("dimensions that differ from the provider's fixed size were accepted")
	}
}
