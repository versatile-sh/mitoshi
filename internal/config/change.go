package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"slices"
)

var topKeys = []string{
	"thresholds", "disable", "rules", "detectors", "sinks", "exports", "dashboard", "features", "cost", "delivery", "repos", "polling", "tests", "github", "issues", "badges", "extensions",
}

func (c *Config) section(key string) []any {
	switch key {
	case "thresholds":
		return []any{c.Thresholds}
	case "disable":
		return []any{c.Disable}
	case "rules":
		return []any{c.Rules}
	case "detectors":
		return []any{c.Detectors}
	case "sinks":
		return []any{c.Sinks}
	case "exports":
		return []any{c.Exports}
	case "dashboard":
		return []any{c.Dashboard.Panels}
	case "features":
		return []any{c.Features}
	case "cost":
		return []any{c.CostPrices}
	case "delivery":
		return []any{c.Deliveries}
	case "repos":
		return []any{c.Repos}
	case "polling":
		return []any{c.Polling}
	case "tests":
		return []any{c.Tests}
	case "github":
		return []any{c.GitHub}
	case "issues":
		return []any{c.Jira}
	case "badges":
		return []any{c.Badges}
	}
	return []any{c.Extensions}
}

func empty(v any) bool {
	r := reflect.ValueOf(v)
	return (r.Kind() == reflect.Map || r.Kind() == reflect.Slice) && r.Len() == 0
}

// Changed lists the top-level keys that mean something else in next than in c, in the order of the documentation.
func (c *Config) Changed(next *Config) []string {
	out := []string{}
	for _, key := range topKeys {
		same := slices.EqualFunc(c.section(key), next.section(key), func(a, b any) bool { return reflect.DeepEqual(a, b) || empty(a) && empty(b) })
		if !same || key == "cost" && !reflect.DeepEqual(c.MonthlyBudget, next.MonthlyBudget) {
			out = append(out, key)
		}
	}
	return out
}

var analysisKeys = []string{"thresholds", "disable", "rules", "detectors", "cost"}

// AnalysisDigest names all of c that an analysis depends on, so what another configuration made can be told apart; the defaults have none.
func (c *Config) AnalysisDigest() string {
	parts := []any{c.added.Digest}
	plain := c.added.Digest == ""
	for _, key := range analysisKeys {
		for _, v := range c.section(key) {
			plain = plain && empty(v)
			parts = append(parts, v)
		}
	}
	if plain {
		return ""
	}
	raw, err := json.Marshal(parts)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

// Restart is a key whose new value waits for the next start, and why.
type Restart struct {
	Key string `json:"key"`
	Why string `json:"why"`
}

// NeedsRestart lists the keys of next that a running process, which started with c, cannot follow.
func (c *Config) NeedsRestart(next *Config) []Restart {
	out := []Restart{}
	if c.GitHub.Actions.Write != next.GitHub.Actions.Write {
		out = append(out, Restart{"github.actions.write", "the access token of the dashboard is made at the start"})
	}
	if c.GitHub.Actions.Approve != next.GitHub.Actions.Approve {
		out = append(out, Restart{"github.actions.approve", "what the server may write to GitHub is fixed at the start"})
	}
	if c.Polling.SyncMode() != next.Polling.SyncMode() {
		out = append(out, Restart{"polling.sync", "whether GitHub is read on a timer is fixed at the start"})
	}
	return out
}
