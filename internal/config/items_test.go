package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

const withItems = `# ours
rules: # by the platform team
  # what the packages cost

  # npm and friends
  - id: INSTALL
    title: "Installing takes long"
    when:
      step_name: "(?i)install" # any case
      duration_s: ">120"
    severity: medium

  # the one of the winter
  - {id: SLOW, title: Slow job, when: {duration_s: ">600"}, severity: low}
  - id: THIRD
    title: Third
    when: { job_name: build }
    severity: info
# after the rules
sinks:
- type: slack
  url_env: HOOK_URL
- type: generic
  url_env: OTHER_URL
  on: [failure]
`

func save(t *testing.T, name, text string, p Patch) (string, *Config) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, p, noEnv); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Load(path, noEnv)
	if err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	return string(b), c
}

func itemsOfSample(t *testing.T) (rules []detect.RuleSpec, sinks []notify.Spec) {
	t.Helper()
	c, err := Parse("mitoshi.yaml", []byte(withItems), noEnv)
	if err != nil {
		t.Fatal(err)
	}
	return c.Rules, c.Sinks
}

func TestSaveChangesOneRuleAndKeepsWhatIsWrittenAroundTheOthers(t *testing.T) {
	t.Parallel()
	rules, _ := itemsOfSample(t)
	rules[1].Title, rules[1].Action = "Slow: \"job\" # really", "Split it"
	rules = append(rules, detect.RuleSpec{ID: "NEW", Title: "true", Severity: "high", Conclusion: []string{"failure", "timed_out"}, Numeric: map[string]string{"queue_s": ">= 30", "cpu_p95": "<5"}})
	text, c := save(t, "mitoshi.yaml", withItems, Patch{Rules: &rules})
	want := strings.Replace(withItems, `  - {id: SLOW, title: Slow job, when: {duration_s: ">600"}, severity: low}
`, `  - id: SLOW
    title: "Slow: \"job\" # really"
    when: { duration_s: ">600" }
    severity: low
    action: "Split it"
`, 1)
	want = strings.Replace(want, "# after the rules", `  - id: NEW
    title: "true"
    when: { conclusion: ["failure", "timed_out"], cpu_p95: "<5", queue_s: ">= 30" }
    severity: high
# after the rules`, 1)
	if text != want {
		t.Errorf("got:\n%s", text)
	}
	if !reflect.DeepEqual(c.Rules, rules) {
		t.Errorf("read again: %+v, want %+v", c.Rules, rules)
	}
}

func TestSaveRemovesOneRuleWithItsOwnComment(t *testing.T) {
	t.Parallel()
	rules, _ := itemsOfSample(t)
	text, _ := save(t, "mitoshi.yaml", withItems, Patch{Rules: &[]detect.RuleSpec{rules[0], rules[2]}})
	if strings.Contains(text, "winter") || strings.Contains(text, "SLOW") || !strings.Contains(text, "# npm and friends") || !strings.Contains(text, "# after the rules") {
		t.Errorf("got:\n%s", text)
	}
	text, _ = save(t, "mitoshi.yaml", withItems, Patch{Rules: &[]detect.RuleSpec{rules[2]}})
	if !strings.Contains(text, "rules: # by the platform team\n  # what the packages cost\n\n  # npm and friends\n  - id: THIRD\n") {
		t.Errorf("without the first two:\n%s", text)
	}
	text, _ = save(t, "mitoshi.yaml", withItems, Patch{Rules: &[]detect.RuleSpec{}})
	if strings.Contains(text, "rules: #") || !strings.HasPrefix(text, "# ours\n# after the rules\nsinks:\n") {
		t.Errorf("without a rule:\n%s", text)
	}
}

func TestSaveChangesSinksByTheirPlaceWhenTheyHaveNoName(t *testing.T) {
	t.Parallel()
	_, sinks := itemsOfSample(t)
	sinks = []notify.Spec{sinks[1], {Type: notify.TypeOpsgenie, Name: "night watch", TokenFile: "secrets/token", On: []string{"finding:high"}, Repos: []string{"acme/*"}}}
	text, c := save(t, "mitoshi.yaml", withItems, Patch{Sinks: &sinks})
	want := withItems[:strings.Index(withItems, "- type: slack")] + `- type: generic
  url_env: OTHER_URL
  on: [failure]
- name: "night watch"
  type: opsgenie
  token_file: secrets/token
  on: ["finding:high"]
  repos: ["acme/*"]
`
	if text != want {
		t.Errorf("got:\n%s", text)
	}
	if !reflect.DeepEqual(c.Sinks, sinks) {
		t.Errorf("read again: %+v", c.Sinks)
	}
}

func TestSaveWritesItemsIntoEveryFormOfAFile(t *testing.T) {
	t.Parallel()
	rules, sinks := itemsOfSample(t)
	rules = append(rules, detect.RuleSpec{ID: "ODD", Title: "ünï \\ \u2028 \"quoted\"\ttab", Severity: "low", StepName: `^a\s+b$`, Numeric: map[string]string{}})
	for name, text := range map[string]string{
		"empty.yaml": "", "flow.yaml": "rules: [{id: OLD, title: Old, when: {duration_s: \">1\"}, severity: low}]\nfeatures: {logs: false}\n",
		"deep.yaml": "rules:\n      -\n        id: INSTALL\n        title: Old\n        when: {duration_s: \">1\"}\n        severity: low\n",
		"file.json": `{"features":{"logs":false},"rules":[]}`,
	} {
		out, c := save(t, name, text, Patch{Rules: &rules, Sinks: &sinks})
		if !reflect.DeepEqual(c.Rules, rules) || !reflect.DeepEqual(c.Sinks, sinks) {
			t.Errorf("%s:\n%s\nrules %+v\nsinks %+v", name, out, c.Rules, c.Sinks)
		}
		if strings.Contains(out, `\u003`) {
			t.Errorf("%s: a comparison is hard to read:\n%s", name, out)
		}
		if strings.Contains(text, "logs") && c.Features.Logs {
			t.Errorf("%s: the other keys are gone:\n%s", name, out)
		}
	}
}

func TestAStoredDocumentOfRulesAndSinksIsReadBack(t *testing.T) {
	t.Parallel()
	rules, sinks := itemsOfSample(t)
	body, err := json.Marshal(map[string]any{"rules": rules, "sinks": sinks})
	if err != nil {
		t.Fatal(err)
	}
	c, err := Parse("stored", body, noEnv)
	if err != nil {
		t.Fatalf("%v in %s", err, body)
	}
	if !reflect.DeepEqual(c.Rules, rules) || !reflect.DeepEqual(c.Sinks, sinks) {
		t.Errorf("got %+v and %+v from %s", c.Rules, c.Sinks, body)
	}
}

func TestSaveNamesADetectorOfAnExtensionInTheDisableList(t *testing.T) {
	t.Parallel()
	text, c := save(t, "mitoshi.yaml", "", Patch{Disable: &[]string{"PAR001", "my-tool:INSTALL"}})
	if text != "disable:\n  - PAR001\n  - \"my-tool:INSTALL\"\n" || !reflect.DeepEqual(c.Disable, []string{"PAR001", "my-tool:INSTALL"}) {
		t.Errorf("got %q, %v", text, c.Disable)
	}
}
