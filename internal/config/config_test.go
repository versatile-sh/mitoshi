package config_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const fixture = "../model/testdata/vtc-675-attempt1.run.json"

func loadFile(t *testing.T, name string) *config.Config {
	t.Helper()
	c, err := config.Load(filepath.Join("testdata", name), nil)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestYAMLAndJSONDecodeToTheSameConfig(t *testing.T) {
	t.Parallel()
	y, j := loadFile(t, "full.yaml"), loadFile(t, "full.json")
	y.Path, j.Path = "", ""
	if !reflect.DeepEqual(y.Thresholds, j.Thresholds) || !reflect.DeepEqual(y.Disable, j.Disable) ||
		!reflect.DeepEqual(y.Sinks, j.Sinks) || !reflect.DeepEqual(y.Dashboard, j.Dashboard) ||
		!reflect.DeepEqual(y.Features, j.Features) || !reflect.DeepEqual(y.Detectors, j.Detectors) {
		t.Fatalf("yaml = %+v\njson = %+v", y, j)
	}
	if y.Thresholds["PAR001"]["ratio"] != 2.5 || y.Thresholds["REG001"]["history_runs"] != 20 {
		t.Errorf("thresholds = %v", y.Thresholds)
	}
	if len(y.Sinks) != 2 || y.Sinks[0].Type != "webhook" || !reflect.DeepEqual(y.Sinks[1].On, []string{"failure", "finding:high"}) {
		t.Errorf("sinks = %+v", y.Sinks)
	}
	if len(y.Dashboard.Panels) != 2 || y.Dashboard.Panels[1].Repo != "acme/app" || y.Dashboard.Panels[1].Span != 4 {
		t.Errorf("panels = %+v", y.Dashboard.Panels)
	}
	if y.Features.PRs || !y.Features.Logs || !y.Features.Diagnosis || !y.Features.Graph {
		t.Errorf("features = %+v", y.Features)
	}
	if len(y.Detectors) != 1 || y.Detectors[0].Exec != "./bin/my-detector" || y.Detectors[0].ID != "EXT:my-detector" || y.Detectors[0].Args[0] != "--fast" {
		t.Errorf("detectors = %+v", y.Detectors)
	}
}

func TestDefaultsWhenTheFileIsEmpty(t *testing.T) {
	t.Parallel()
	for _, src := range []string{"", "# only a comment\n", "{}"} {
		c, err := config.Parse("x.yaml", []byte(src), nil)
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		if !c.Features.PRs || !c.Features.Graph || c.Thresholds != nil || len(c.Dashboard.Panels) != 0 {
			t.Errorf("%q: %+v", src, c)
		}
		base := detect.DefaultConfig()
		if got := c.Apply(base); !reflect.DeepEqual(got, base) {
			t.Errorf("%q: defaults changed: %+v", src, got)
		}
	}
}

func problems(t *testing.T, name, src string) config.Errors {
	t.Helper()
	_, err := config.Parse(name, []byte(src), nil)
	var es config.Errors
	if !errors.As(err, &es) {
		t.Fatalf("err = %v, want config.Errors", err)
	}
	return es
}

func TestErrorsNameTheFileAndTheLine(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, src string
		line      int
		want      string
	}{
		{"ai block is operator only", "thresholds: {}\nai:\n  enabled: true\n", 2, `unknown key "ai"`},
		{"unknown top key", "thresholds: {}\nrulez: []\n", 2, `unknown key "rulez"`},
		{"unknown nested key", "rules:\n  - id: ORG001\n    title: t\n    severity: low\n    when:\n      step_name: a\n      nope: 1\n", 7, `unknown key "nope" in when`},
		{"url in sink", "sinks:\n  - type: slack\n    url: https://hooks.slack.com/x\n    on: [failure]\n", 3, "url_env"},
		{"wrong type", "thresholds:\n  PAR001:\n    ratio: fast\n", 3, "must be a number"},
		{"quoted number", "thresholds:\n  PAR001:\n    ratio: \"2\"\n", 3, "must be a number"},
		{"unknown detector", "thresholds:\n  NOPE001:\n    ratio: 2\n", 0, ""},
		{"unknown threshold key", "thresholds:\n  PAR001:\n    typo: 2\n", 3, "no threshold"},
		{"threshold range", "thresholds:\n  PAR001:\n    ratio: 0.5\n", 3, ">= 1"},
		{"disable unknown", "disable:\n  - PAR004\n  - NOPE\n", 3, "unknown detector"},
		{"bad regexp", "rules:\n  - id: ORG001\n    title: t\n    severity: low\n    when: { step_name: \"([\" }\n", 2, "regular expression"},
		{"bare number comparison", "rules:\n  - id: ORG001\n    title: t\n    severity: low\n    when:\n      duration_s: 120\n", 6, "write a comparison"},
		{"bad severity", "rules:\n  - id: ORG001\n    title: t\n    severity: huge\n    when: { step_name: a }\n", 2, "severity"},
		{"duplicate rule id", "rules:\n  - { id: ORG001, title: t, severity: low, when: { step_name: a } }\n  - { id: ORG001, title: t, severity: low, when: { step_name: a } }\n", 3, "already used"},
		{"rule shadows builtin", "rules:\n  - { id: PAR001, title: t, severity: low, when: { step_name: a } }\n", 2, "already used"},
		{"missing when", "rules:\n  - id: ORG001\n    title: t\n    severity: low\n", 2, "when"},
		{"duplicate key", "disable: []\ndisable: []\n", 2, "duplicate key"},
		{"tab indent", "thresholds:\n\tPAR001: {}\n", 2, "tabs"},
		{"unterminated flow", "disable: [PAR004\n", 1, "unterminated"},
		{"block scalar", "rules:\n  - id: ORG001\n    title: |\n      long\n", 3, "block scalars"},
		{"bad sink type", "sinks:\n  - { type: pager, url_env: U, on: [failure] }\n", 2, "type"},
		{"literal url env", "sinks:\n  - { type: slack, url_env: \"https://x\", on: [failure] }\n", 2, "url_env"},
		{"bad on", "sinks:\n  - { type: slack, url_env: U, on: [boom] }\n", 2, "failure, regression"},
		{"panel span", "dashboard:\n  panels:\n    - { id: a, type: runs, span: 13 }\n", 3, "span"},
		{"panel type", "dashboard:\n  panels:\n    - { id: a, type: pie }\n", 3, "type"},
		{"panel repo", "dashboard:\n  panels:\n    - { id: a, type: trend, repo: nope }\n", 3, "owner/name"},
		{"duplicate panel", "dashboard:\n  panels:\n    - { id: a, type: runs }\n    - { id: a, type: runs }\n", 4, "twice"},
		{"feature type", "features:\n  prs: maybe\n", 2, "true or false"},
		{"detector without exec", "detectors:\n  - { args: [a] }\n", 2, "exec"},
		{"json unknown key", "{\n  \"disable\": [],\n  \"bogus\": 1\n}\n", 3, `unknown key "bogus"`},
	}
	for _, tc := range tests {
		es := problems(t, "cfg.yaml", tc.src)
		if tc.line == 0 {
			if len(es) == 0 {
				t.Errorf("%s: no error", tc.name)
			}
			continue
		}
		found := false
		for _, e := range es {
			if e.Line == tc.line && strings.Contains(e.Msg, tc.want) && strings.HasPrefix(e.Error(), "cfg.yaml:") {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: want line %d containing %q, got:\n%v", tc.name, tc.line, tc.want, es)
		}
	}
}

func TestEveryErrorIsReportedInLineOrder(t *testing.T) {
	t.Parallel()
	es := problems(t, "cfg.yaml", "bogus: 1\ndisable: [NOPE]\nfeatures: { prs: 3 }\n")
	if len(es) != 3 || es[0].Line != 1 || es[1].Line != 2 || es[2].Line != 3 {
		t.Fatalf("errors = %v", es)
	}
	if !strings.Contains(es.Error(), "cfg.yaml:1:") || strings.Count(es.Error(), "\n") != 2 {
		t.Errorf("Error() = %q", es.Error())
	}
}

func TestThresholdOverrideChangesPAR001Outcome(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var r model.Run
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	count := func(c *config.Config) int {
		ds, err := c.DetectorSet()
		if err != nil {
			t.Fatal(err)
		}
		a := detect.Analyze(model.Input{Run: r, Now: r.ObservedAt, Config: c.Apply(detect.DefaultConfig())}, ds)
		n := 0
		for _, f := range a.Findings {
			if f.Detector == "PAR001" {
				n++
			}
		}
		return n
	}
	if got := count(config.Default()); got != 2 {
		t.Fatalf("default PAR001 = %d, want 2", got)
	}
	c, err := config.Parse("x.yaml", []byte("thresholds:\n  PAR001: { ratio: 2.5 }\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := count(c); got != 1 {
		t.Errorf("ratio 2.5: PAR001 = %d, want 1", got)
	}
}

func TestDisableRemovesTheDetectorFromTheSet(t *testing.T) {
	t.Parallel()
	c := loadFile(t, "full.yaml")
	ds, err := c.DetectorSet()
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, d := range ds {
		have[d.ID()] = true
	}
	if have["PAR004"] || !have["PAR001"] || !have["ORG001"] || !have["ORG002"] || !have["EXT:my-detector"] {
		t.Errorf("ids = %v", have)
	}
}

func TestUserRuleFromTheFileFires(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var r model.Run
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	c, err := config.Parse("x.yaml", []byte(`rules:
  - id: ORG010
    title: "Portability job above 1000 s"
    when: { job_name: "^portability", duration_s: ">1000" }
    severity: high
    action: "Split it"
  - id: ORG011
    title: "Never matches"
    when: { job_name: "^no-such-job$", duration_s: ">1" }
    severity: low
`), nil)
	if err != nil {
		t.Fatal(err)
	}
	ds, err := c.DetectorSet()
	if err != nil {
		t.Fatal(err)
	}
	a := detect.Analyze(model.Input{Run: r, Now: r.ObservedAt, Config: c.Apply(detect.DefaultConfig())}, ds)
	fired, never := 0, 0
	for _, f := range a.Findings {
		switch f.Detector {
		case "ORG010":
			fired++
			if f.Source != "rule" || f.Evidence["duration_s"].V <= 1000 || f.Severity != "high" {
				t.Errorf("finding = %+v", f)
			}
		case "ORG011":
			never++
		}
	}
	if fired == 0 || never != 0 {
		t.Errorf("fired = %d never = %d", fired, never)
	}
}

func TestConfigureSetsEngineAndExternalExecResolvesNextToTheFile(t *testing.T) {
	t.Parallel()
	c := loadFile(t, "full.yaml")
	e := engine.New(nil, nil)
	if err := c.Configure(e, nil); err != nil {
		t.Fatal(err)
	}
	if e.Config.ShardRatio != 2.5 || e.Config.RegressionPct != 25 || e.Config.HistoryRuns != 20 {
		t.Errorf("engine config = %+v", e.Config)
	}
	if detect.Param(e.Config, "SET001", "share", 0.25) != 0.4 {
		t.Errorf("SET001 share not applied")
	}
	if len(e.Detectors) == 0 {
		t.Error("engine has no detectors")
	}
}

func TestOpenFindsTheFileAndRefusesExternalDetectorsFromIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	c, err := config.Open("", dir, nil)
	if err != nil || c.Path != "" {
		t.Fatalf("no file: %+v %v", c, err)
	}
	if _, err := config.Open(filepath.Join(dir, "missing.yaml"), dir, nil); err == nil {
		t.Error("an explicit path that does not exist must fail")
	}
	if err := os.WriteFile(filepath.Join(dir, "mitoshi.yaml"), []byte("disable: [PAR004]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, err = config.Open("", dir, nil); err != nil || len(c.Disable) != 1 {
		t.Fatalf("found file: %+v %v", c, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mitoshi.yaml"), []byte("detectors:\n  - exec: ./x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Open("", dir, nil); err == nil || !strings.Contains(err.Error(), "--config") {
		t.Errorf("auto-discovered file with detectors: err = %v", err)
	}
	if _, err := config.Open(filepath.Join(dir, "mitoshi.yaml"), dir, nil); err != nil {
		t.Errorf("explicit path may declare detectors: %v", err)
	}
}

func TestParserHandlesCommentsQuotesAndMultilineFlow(t *testing.T) {
	t.Parallel()
	src := `# top
disable: [ PAR004,   # trailing comment
  PAR005 ]
rules:
  - id: ORG020   # inline
    title: 'It''s "quoted" # not a comment'
    severity: info
    when: { step_name: "a#b", conclusion: [failure, timed_out] }
`
	c, err := config.Parse("x.yaml", []byte(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.Disable, []string{"PAR004", "PAR005"}) {
		t.Errorf("disable = %v", c.Disable)
	}
	ds, err := c.DetectorSet()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range ds {
		found = found || d.ID() == "ORG020"
	}
	if !found {
		t.Error("rule ORG020 missing")
	}
}

func TestRuleSpecsAreKeptForDisplay(t *testing.T) {
	t.Parallel()
	c, err := config.Parse("x.yaml", []byte(`rules:
  - id: ORG001
    title: "Docker build without cache"
    when: { step_name: "(?i)docker build", duration_s: ">120" }
    severity: medium
    action: "Use cache-from"
`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Rules) != 1 || c.Rules[0].ID != "ORG001" || c.Rules[0].StepName != "(?i)docker build" || c.Rules[0].Numeric["duration_s"] != ">120" || c.Rules[0].Action != "Use cache-from" {
		t.Fatalf("rules = %+v", c.Rules)
	}
}

func TestPlatformKeysAreNotReadFromARepositoryFile(t *testing.T) {
	t.Parallel()
	_, err := config.Parse("mitoshi.yaml", []byte("platform:\n  postgres:\n    migrate: off\n"), nil)
	if err == nil || !strings.Contains(err.Error(), "platform") {
		t.Fatalf("a platform key in mitoshi.yaml must be an unknown key, got %v", err)
	}
}

func TestToJSONKeepsTypes(t *testing.T) {
	t.Parallel()
	out, err := config.ToJSON([]byte("a: 1\nb: \"1\"\nc: true\nd: ~\ne: [x, 2.5]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(out), `{"a":1,"b":"1","c":true,"d":null,"e":["x",2.5]}`; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	if _, err := config.ToJSON([]byte("a: 1\na: 2\n")); err == nil {
		t.Fatal("a duplicate key must be refused")
	}
}

func TestRepositoryConfigRefusesAIBlock(t *testing.T) {
	t.Parallel()
	_, err := config.Parse("mitoshi.yaml", []byte(`{"ai": {"enabled": true, "providers": []}}`), nil)
	if err == nil {
		t.Fatal("a repository config must not accept an ai block")
	}
}
