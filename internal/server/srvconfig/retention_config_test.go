package srvconfig

import (
	"strings"
	"testing"
)

func TestParseConfigRetentionAndInlinePolicy(t *testing.T) {
	t.Parallel()
	body := strings.Replace(validConfig, `"session_key_env": "MITOSHI_SESSION_KEY"`,
		`"session_key_env": "MITOSHI_SESSION_KEY", "retention": {"audit_days": 90}, `+
			`"policy": {"version": 1, "rules": [{"id": "a", "effect": "allow", "subject": {"logins": ["x"]}, "actions": ["read_runs"]}]}`, 1)
	c, err := ParseConfig(strings.NewReader(body))
	if err != nil || c.Retention.AuditDays != 90 || c.Retention.SamplesDays != 30 {
		t.Fatalf("config = %+v err=%v", c.Retention, err)
	}
	p, err := c.LoadedPolicy()
	if err != nil || p == nil || len(p.Rules) != 1 {
		t.Fatalf("policy = %+v err=%v", p, err)
	}
	both := strings.Replace(body, `"policy":`, `"policy_file": "p.json", "policy":`, 1)
	if _, err := ParseConfig(strings.NewReader(both)); err == nil {
		t.Fatal("policy and policy_file together must be refused")
	}
	short := strings.Replace(body, `"audit_days": 90`, `"audit_days": 5`, 1)
	if _, err := ParseConfig(strings.NewReader(short)); err == nil {
		t.Fatal("audit_days under 30 must be refused")
	}
}
