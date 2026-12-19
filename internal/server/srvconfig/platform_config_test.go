package srvconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

func withPlatform(t *testing.T, store, platform string) (Config, error) {
	t.Helper()
	doc := strings.Replace(validConfig, `"session_key_env"`, `"store": "`+store+`", "platform": `+platform+`, "session_key_env"`, 1)
	return ParseConfig(strings.NewReader(doc))
}

func TestPlatformPostgresKeysDecode(t *testing.T) {
	t.Parallel()
	c, err := withPlatform(t, "postgres://owner@db/mitoshi", `{"postgres": {
		"direct_dsn": "postgres://owner@db-direct/mitoshi", "migrate": "verify",
		"pool": {"max_conns": 20, "min_conns": 2, "max_conn_lifetime_s": 1800},
		"partitions": {"ahead_days": 9}}}`)
	if err != nil {
		t.Fatal(err)
	}
	o := c.Platform.Postgres.StoreOptions()
	if o.Migrate != pg.Verify || o.DirectDSN != "postgres://owner@db-direct/mitoshi" || o.Pool.MaxConns != 20 ||
		o.Pool.MinConns != 2 || o.Pool.MaxConnLifetime != 30*time.Minute || o.PartitionsAhead != 9 {
		t.Fatalf("options = %+v", o)
	}
}

func TestPlatformPostgresRefusesBadValues(t *testing.T) {
	t.Parallel()
	pgDSN := "postgres://owner@db/mitoshi"
	tests := []struct{ name, store, platform, want string }{
		{"unknown key", pgDSN, `{"postgres": {"migrat": "auto"}}`, "migrat"},
		{"unknown section", pgDSN, `{"jobs": {}}`, "jobs"},
		{"unknown queue key", pgDSN, `{"queue": {"worker": 2}}`, "worker"},
		{"too many workers", pgDSN, `{"queue": {"workers": 5000}}`, "workers"},
		{"lease too short", pgDSN, `{"queue": {"lease_s": 1}}`, "lease_s"},
		{"negative poll", pgDSN, `{"queue": {"poll_s": -1}}`, "poll_s"},
		{"too many attempts", pgDSN, `{"queue": {"max_attempts": 500}}`, "max_attempts"},
		{"retry too long", pgDSN, `{"leader": {"retry_s": 9000}}`, "retry_s"},
		{"bad mode", pgDSN, `{"postgres": {"migrate": "sometimes"}}`, "migrate"},
		{"memory store", "memory", `{"postgres": {"migrate": "verify"}}`, "postgres:// store"},
		{"password in direct dsn", pgDSN, `{"postgres": {"direct_dsn": "postgres://u:hunter2@db/x"}}`, "password"},
		{"direct dsn scheme", pgDSN, `{"postgres": {"direct_dsn": "mysql://db/x"}}`, "direct_dsn"},
		{"min above max", pgDSN, `{"postgres": {"pool": {"max_conns": 2, "min_conns": 5}}}`, "min_conns"},
		{"ahead too large", pgDSN, `{"postgres": {"partitions": {"ahead_days": 4000}}}`, "ahead_days"},
	}
	for _, tc := range tests {
		_, err := withPlatform(t, tc.store, tc.platform)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to mention %q", tc.name, err, tc.want)
		}
	}
}

func TestLoadConfigReadsYAMLThroughTheSubsetParser(t *testing.T) {
	t.Parallel()
	doc := `listen: "0.0.0.0:8443"
public_url: https://va.example.com
repos: ["acme/*"]
store: "postgres://owner@db/mitoshi"
github:
  app_id: 1
  private_key_file: /etc/va/app.pem
  installation_id: 2
  webhook_secret_env: MITOSHI_WEBHOOK_SECRET
  client_id: "Iv1.abc"
  client_secret_env: MITOSHI_CLIENT_SECRET
session_key_env: MITOSHI_SESSION_KEY
platform:
  postgres:
    migrate: verify
    pool: { max_conns: 20, min_conns: 2 }
    partitions:
      ahead_days: 9
`
	path := filepath.Join(t.TempDir(), "server.yaml")
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	pc := c.Platform.Postgres
	if pc.Migrate != "verify" || pc.Pool.MaxConns != 20 || pc.Partitions.AheadDays != 9 || c.GitHub.AppID != 1 {
		t.Fatalf("platform = %+v github = %+v", pc, c.GitHub)
	}
	bad := filepath.Join(t.TempDir(), "bad.yml")
	if err := os.WriteFile(bad, []byte(doc+"typo_key: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(bad); err == nil || !strings.Contains(err.Error(), "typo_key") {
		t.Fatalf("an unknown YAML key must be refused, got %v", err)
	}
}

func TestPlatformRuntimeKeysDecodeAndDefaultOff(t *testing.T) {
	t.Parallel()
	off, err := withPlatform(t, "memory", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if rc := off.Platform.RuntimeConfig(nil); rc.Queue || rc.Leader || rc.Bus {
		t.Fatalf("ports enabled by default: %+v", rc)
	}
	on, err := withPlatform(t, "memory", `{"queue": {"enabled": true, "workers": 8, "lease_s": 90, "poll_s": 2, "max_attempts": 7},
		"leader": {"enabled": true, "retry_s": 3}, "bus": {"enabled": true}}`)
	if err != nil {
		t.Fatal(err)
	}
	rc := on.Platform.RuntimeConfig(nil)
	if !rc.Queue || !rc.Leader || !rc.Bus || rc.QueueConfig.Workers != 8 || rc.QueueConfig.Lease != 90*time.Second ||
		rc.QueueConfig.Poll != 2*time.Second || rc.QueueConfig.MaxAttempts != 7 || rc.LeaderRetry != 3*time.Second {
		t.Fatalf("runtime config = %+v", rc)
	}
}
