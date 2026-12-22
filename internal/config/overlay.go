package config

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
)

// Settings keys a database may hold in place of the matching file sections.
const (
	SettingDetectors = "detectors"
	SettingPolling   = "polling"
	SettingDashboard = "dashboard"
	SettingSinks     = "sinks"
)

var settingSections = map[string][]string{
	SettingDetectors: {"disable", "thresholds", "rules"},
	SettingPolling:   {"fast_s", "slow_s", "reconcile_s", "idle_max_s", "hook_window_s", "sync"},
	SettingDashboard: {"panels"},
	SettingSinks:     {"sinks"},
}

// SettingKeys lists the keys Overlay understands, in a fixed order.
func SettingKeys() []string {
	return []string{SettingDetectors, SettingPolling, SettingDashboard, SettingSinks}
}

func settingDocument(key string, body []byte) ([]byte, error) {
	allowed, ok := settingSections[key]
	if !ok {
		return nil, fmt.Errorf("config: %q is not a settings key", key)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil || m == nil {
		return nil, fmt.Errorf("config: the %s settings must be one JSON object", key)
	}
	extra := make([]string, 0, len(m))
	for k := range m {
		if !slices.Contains(allowed, k) {
			extra = append(extra, k)
		}
	}
	if len(extra) > 0 {
		sort.Strings(extra)
		return nil, fmt.Errorf("config: the %s settings do not accept %q", key, extra[0])
	}
	switch key {
	case SettingPolling, SettingDashboard:
		return json.Marshal(map[string]json.RawMessage{key: body})
	}
	return body, nil
}

// ValidateSetting decodes body with the strict file decoder and reports every problem, so a stored document and a file section cannot disagree.
func ValidateSetting(key string, body []byte, env Env) error {
	doc, err := settingDocument(key, body)
	if err != nil {
		return err
	}
	_, err = Parse("settings:"+key, doc, env)
	return err
}

// Overlay returns a copy of c whose detector, polling, dashboard or sinks section is replaced by the stored document of the same key; a key without a document keeps the file's section.
func (c *Config) Overlay(docs map[string][]byte, env Env) (*Config, error) {
	out := *c
	out.extra = slices.Clone(c.extra)
	for _, key := range SettingKeys() {
		body, ok := docs[key]
		if !ok {
			continue
		}
		doc, err := settingDocument(key, body)
		if err != nil {
			return nil, err
		}
		part, err := Parse("settings:"+key, doc, env)
		if err != nil {
			return nil, err
		}
		switch key {
		case SettingDetectors:
			out.Disable, out.Thresholds, out.Rules = part.Disable, part.Thresholds, part.Rules
			out.extra = append(out.extra, part.extra...)
		case SettingPolling:
			out.Polling = part.Polling
		case SettingDashboard:
			out.Dashboard = part.Dashboard
		case SettingSinks:
			out.Sinks, out.storedSinks = part.Sinks, true
		}
	}
	return &out, nil
}

// StoredSinks reports whether the sinks come from the stored settings and not from the file.
func (c *Config) StoredSinks() bool { return c.storedSinks }

// ManagedByFile reports which settings keys the file's own sections already set; the database may not override those.
func (c *Config) ManagedByFile() []string {
	var keys []string
	if len(c.Disable) > 0 || len(c.Thresholds) > 0 || len(c.Rules) > 0 {
		keys = append(keys, SettingDetectors)
	}
	if c.Polling != (Polling{}) {
		keys = append(keys, SettingPolling)
	}
	if len(c.Dashboard.Panels) > 0 {
		keys = append(keys, SettingDashboard)
	}
	if len(c.Sinks) > 0 {
		keys = append(keys, SettingSinks)
	}
	return keys
}
