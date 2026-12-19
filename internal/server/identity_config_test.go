package server

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/retention"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func oidcConfigDoc(identity string) string {
	return strings.Replace(validConfig, `"session_key_env": "MITOSHI_SESSION_KEY"`,
		`"session_key_env": "MITOSHI_SESSION_KEY", "policy_file": "/etc/va/policy.json", "identity": `+identity, 1)
}

const goodIdentity = `{"provider": "oidc", "issuer": "https://idp.example.com/realms/acme", "client_id": "va",
  "client_secret_env": "MITOSHI_IDP_SECRET", "groups_claim": "roles", "scopes": ["openid", "email"], "scim_token_env": "MITOSHI_SCIM_TOKEN"}`

func TestIdentityDefaultsToGitHub(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(strings.NewReader(validConfig))
	if err != nil {
		t.Fatal(err)
	}
	if c.Identity.Provider != "github" || c.Identity.GroupsClaim != "groups" || len(c.Identity.Scopes) != 3 {
		t.Fatalf("identity = %+v", c.Identity)
	}
}

func TestIdentityOIDCConfigAndSecrets(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(strings.NewReader(oidcConfigDoc(goodIdentity)))
	if err != nil {
		t.Fatal(err)
	}
	if c.Identity.GroupsClaim != "roles" || c.PolicyFile != "/etc/va/policy.json" {
		t.Fatalf("config = %+v", c)
	}
	env := map[string]string{
		"MITOSHI_WEBHOOK_SECRET": "w", "MITOSHI_CLIENT_SECRET": "c", "MITOSHI_SESSION_KEY": strings.Repeat("k", 32),
		"MITOSHI_IDP_SECRET": "idp", "MITOSHI_SCIM_TOKEN": strings.Repeat("s", 32),
	}
	s, err := c.Resolve(func(k string) string { return env[k] })
	if err != nil || s.IDPSecret != "idp" || s.SCIMToken != strings.Repeat("s", 32) {
		t.Fatalf("secrets = %+v err=%v", s, err)
	}
	env["MITOSHI_SCIM_TOKEN"] = "short"
	if _, err := c.Resolve(func(k string) string { return env[k] }); err == nil {
		t.Fatal("short SCIM token accepted")
	}
	env["MITOSHI_SCIM_TOKEN"] = strings.Repeat("s", 32)
	env["MITOSHI_IDP_SECRET"] = ""
	if _, err := c.Resolve(func(k string) string { return env[k] }); err == nil {
		t.Fatal("missing IDP secret accepted")
	}
}

func TestIdentityConfigRefusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, doc, want string
	}{
		{"unknown provider", strings.Replace(goodIdentity, `"oidc"`, `"saml"`, 1), "provider"},
		{"http issuer", strings.Replace(goodIdentity, "https://idp", "http://idp", 1), "https"},
		{"no client id", strings.Replace(goodIdentity, `"client_id": "va"`, `"client_id": ""`, 1), "client_id"},
		{"literal secret", strings.Replace(goodIdentity, `"MITOSHI_IDP_SECRET"`, `"s3cr3t-literal-value"`, 1), "client_secret_env"},
		{"literal scim token", strings.Replace(goodIdentity, `"MITOSHI_SCIM_TOKEN"`, `"scim-literal"`, 1), "scim_token_env"},
		{"no openid scope", strings.Replace(goodIdentity, `"openid", `, "", 1), "openid"},
	}
	for _, tc := range tests {
		_, err := ParseConfig(strings.NewReader(oidcConfigDoc(tc.doc)))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want containing %q", tc.name, err, tc.want)
		}
	}
	noPolicy := strings.Replace(oidcConfigDoc(goodIdentity), `"policy_file": "/etc/va/policy.json", `, "", 1)
	if _, err := ParseConfig(strings.NewReader(noPolicy)); err == nil || !strings.Contains(err.Error(), "policy_file") {
		t.Errorf("oidc without policy: %v", err)
	}
	scimOnGitHub := oidcConfigDoc(`{"provider": "github", "scim_token_env": "MITOSHI_SCIM_TOKEN"}`)
	if _, err := ParseConfig(strings.NewReader(scimOnGitHub)); err == nil {
		t.Error("scim token accepted with provider github")
	}
}

type pruneStore struct {
	model.Store
	samplesBefore  time.Time
	analysesBefore time.Time
	calls          int
}

func (p *pruneStore) Prune(ctx context.Context, before time.Time) (int, error) {
	p.samplesBefore = before
	p.calls++
	return 3, nil
}

func (p *pruneStore) PruneAnalyses(ctx context.Context, before time.Time) (int, error) {
	p.analysesBefore = before
	p.calls++
	return 2, nil
}

func TestRetainAppliesSampleAndAnalysisRetention(t *testing.T) {
	t.Parallel()
	now := time.Unix(1700000000, 0)
	st := &pruneStore{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	retention.NewSweeper(st, Retention{RunsDays: 365, SamplesDays: 30}, true, newLogger(discard{}), func() time.Time { return now }).Run(ctx)
	if st.calls != 2 {
		t.Fatalf("prune calls = %d, want samples and analyses", st.calls)
	}
	if !st.samplesBefore.Equal(now.Add(-30*24*time.Hour)) || !st.analysesBefore.Equal(now.Add(-365*24*time.Hour)) {
		t.Fatalf("cutoffs = %v and %v", st.samplesBefore, st.analysesBefore)
	}
	var _ store.Pruner = st
}

func TestOpenStoreFileDSNUsesFileStore(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "history")
	dsn, err := openStore("file:" + dir)
	if err != nil || dsn != "file:"+dir {
		t.Fatalf("dsn = %q err=%v", dsn, err)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Fatalf("directory not created: %v", err)
	}
	st, err := store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	if _, ok := st.(store.Pruner); !ok {
		t.Fatal("file store cannot prune analyses")
	}
	if got, err := openStore("memory"); err != nil || got != "memory" {
		t.Fatalf("memory dsn = %q %v", got, err)
	}
	if _, err := openStore("file:"); err == nil {
		t.Fatal("empty directory accepted")
	}
}
