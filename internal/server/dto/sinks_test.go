package dto

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/notify"
)

func TestHostOnlyDropsPathQueryAndUserinfo(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"https://hooks.example.com/services/T0/B0/secret?token=x": "hooks.example.com",
		"https://user:pass@alerts.example.org:8443/a":             "alerts.example.org",
		"not a url \x7f": "",
		"":               "",
	}
	for in, want := range cases {
		if got := hostOnly(in); got != want {
			t.Errorf("hostOnly(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMaskSinksShowsHostOnly(t *testing.T) {
	t.Setenv("MITOSHI_TEST_HOOK_URL", "https://hooks.example.com/services/secret")
	got := MaskSinks([]notify.Spec{{Type: notify.TypeSlack, URLEnv: "MITOSHI_TEST_HOOK_URL"}}, AllSinks)
	if len(got) != 1 || got[0].Target != "hooks.example.com" || got[0].ID != "slack-1" || len(got[0].On) != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestMaskSinksNamesTheHostOfAServiceWithoutAVariable(t *testing.T) {
	t.Parallel()
	got := MaskSinks([]notify.Spec{{Type: notify.TypePagerDuty, RoutingKeyEnv: "KEY"}, {Type: notify.TypeOpsgenie, TokenEnv: "KEY"}, {Type: notify.TypeTeams, URLEnv: "MITOSHI_TEST_UNSET_URL"}}, AllSinks)
	if got[0].Target != "events.pagerduty.com" || got[1].Target != "api.opsgenie.com" || got[2].Target != "" {
		t.Errorf("got %+v", got)
	}
}
