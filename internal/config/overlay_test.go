package config

import (
	"strings"
	"testing"
)

func TestOverlayReplacesOnlyStoredSections(t *testing.T) {
	t.Parallel()
	base := Default()
	got, err := base.Overlay(map[string][]byte{
		SettingDetectors: []byte(`{"disable":["slow-test"]}`),
		SettingPolling:   []byte(`{"fast_s":20}`),
	}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Disable) != 1 || got.Disable[0] != "slow-test" || got.Polling.FastS != 20 {
		t.Fatalf("overlay = %+v", got)
	}
	if len(base.Disable) != 0 {
		t.Fatal("overlay must not change the base")
	}
}

func TestValidateSettingRefusesUnknownFieldsAndKeys(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ key, body string }{
		{SettingDetectors, `{"nope":1}`},
		{SettingPolling, `[]`},
		{"other", `{}`},
	} {
		if err := ValidateSetting(tc.key, []byte(tc.body), noEnv); err == nil {
			t.Errorf("%s %s must be refused", tc.key, tc.body)
		}
	}
	if err := ValidateSetting(SettingPolling, []byte(`{"fast_s":20}`), noEnv); err != nil {
		t.Fatal(err)
	}
}

func TestManagedByFileNamesFileSetSections(t *testing.T) {
	t.Parallel()
	c := Default()
	if len(c.ManagedByFile()) != 0 {
		t.Fatalf("defaults manage nothing: %v", c.ManagedByFile())
	}
	c.Disable = []string{"x"}
	if got := strings.Join(c.ManagedByFile(), ","); got != SettingDetectors {
		t.Fatalf("managed = %q", got)
	}
}
