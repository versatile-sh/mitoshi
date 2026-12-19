package srvconfig

import (
	"testing"
	"time"
)

func TestTokensConfigBounds(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		cfg TokensConfig
		ok  bool
	}{
		"empty keeps the defaults":  {TokensConfig{}, true},
		"both set":                  {TokensConfig{DefaultDays: 30, MaxDays: 180}, true},
		"default above the ceiling": {TokensConfig{DefaultDays: 200, MaxDays: 100}, false},
		"negative default":          {TokensConfig{DefaultDays: -1}, false},
		"ceiling past ten years":    {TokensConfig{MaxDays: MaxTokenDays + 1}, false},
		"only a ceiling":            {TokensConfig{MaxDays: 60}, true},
	} {
		if err := tc.cfg.Validate(); (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got := (TokensConfig{DefaultDays: 30, MaxDays: 180}); got.Default() != 30*24*time.Hour || got.Max() != 180*24*time.Hour {
		t.Errorf("durations = %v %v", got.Default(), got.Max())
	}
}
