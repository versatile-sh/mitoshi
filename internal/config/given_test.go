package config

import (
	"os"
	"testing"
)

func mistakes(t *testing.T, text string) string {
	t.Helper()
	_, err := Parse("mitoshi.yaml", []byte(text), func(string) string { return "" })
	if err == nil {
		t.Fatalf("no mistake in\n%s", text)
	}
	return err.Error()
}

func TestAMistakeShowsWhatIsThereAndWhatIsRight(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"github: { budget_percent: 500 }":        `github.budget_percent must be between 1 and 100, got "500"`,
		"features: { prs: maybe }":               `features.prs must be true or false, got "maybe"`,
		`features: { prs: "true" }`:              `features.prs must be true or false without quotes, got "true"`,
		`thresholds: { PAR001: { ratio: "2" } }`: `thresholds.PAR001.ratio must be a number without quotes, got "2"`,
		"thresholds: { PAR001: high }":           `thresholds.PAR001 must hold its settings, got "high"`,
		"exports: { prometheus: true }":          `exports.prometheus must hold its settings (enabled), got "true"`,
		"polling: { sync: always }":              `polling.sync must be on-demand or background, got "always"`,
		"polling: { fast_s: 1.5 }":               `polling.fast_s must be a whole number, got "1.5"`,
		"polling: { fast_s: 0 }":                 `polling.fast_s must be between 1 and 3600, got "0"`,
		"tests: { media: all }":                  `tests.media must be off or on_demand, got "all"`,
		"tests: { limits: { flaky: -1 } }":       `tests.limits.flaky must be 0 or more, got "-1"`,
		"repos: acme/shop":                       `repos must be a list, got "acme/shop"`,
		"delivery: { acme/shop: prod }":          `delivery.acme/shop must be environment:NAME, workflow:NAME or branch:NAME, got "prod"`,
		"delivery: { acme/shop: [main] }":        "delivery.acme/shop must be text, got a list",
		"cost: { budget: { monthly_usd: ~ } }":   "cost.budget.monthly_usd must be a number, got nothing",
		"disable: { PAR004: true }":              "disable must be a list, got settings",
		"disable: [par04]":                       `cannot disable unknown detector "par04"; did you mean PAR004?`,
		"disable: [slow-things]":                 `cannot disable unknown detector "slow-things"; docs/guide/09-detectors-and-diagnosis.md lists them`,
	} {
		if got := mistakes(t, text+"\n"); got != "mitoshi.yaml:1: "+want {
			t.Errorf("%s\n%s\nwant\n%s", text, got, want)
		}
	}
	if _, err := os.Stat("../../docs/guide/09-detectors-and-diagnosis.md"); err != nil {
		t.Error(err)
	}
}

func TestEveryMistakeOfAPanelAndASinkIsNamedAtOnce(t *testing.T) {
	t.Parallel()
	got := mistakes(t, `sinks:
  - { type: slack, on: [failures, failure, finding:big], repos: [shop] }
dashboard:
  panels:
    - { type: run, span: 13, height: 0, repo: shop }
    - { id: My Runs, type: nowhere }
`)
	want := `mitoshi.yaml:2: sink: url_env must name an environment variable such as MITOSHI_HOOK_URL, or url_file a file
mitoshi.yaml:2: sink: on "failures" must be failure, regression, finding:<critical|high|medium|low|info>, broken_test or flaky_rate:<0-99>
mitoshi.yaml:2: sink: on "finding:big" must be failure, regression, finding:<critical|high|medium|low|info>, broken_test or flaky_rate:<0-99>
mitoshi.yaml:2: sink: repos "shop" must be owner/name or owner/*
mitoshi.yaml:5: a panel needs an id, a short name of its own
mitoshi.yaml:5: a panel: type "run" is no panel of the gallery; did you mean runs?
mitoshi.yaml:5: a panel: repo must look like owner/name, got "shop"
mitoshi.yaml:5: a panel: span must be between 1 and 12, got 13
mitoshi.yaml:5: a panel: height must be between 1 and 100, got 0
mitoshi.yaml:6: panel id "My Runs" must be lower-case letters, digits, dashes or underscores, at most 40, and begin with a letter or a digit
mitoshi.yaml:6: panel My Runs: type "nowhere" is no panel of the gallery; docs/CONFIG.md lists them`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
