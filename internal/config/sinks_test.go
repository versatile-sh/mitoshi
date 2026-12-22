package config

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/notify"
)

func parseSink(body string) ([]notify.Spec, error) {
	c, err := Parse("mitoshi.yaml", []byte("sinks:\n  - { type: slack, url_env: U, "+body+" }\n"), nil)
	if err != nil {
		return nil, err
	}
	return c.Sinks, nil
}

func TestASinkNamesItsRepositories(t *testing.T) {
	t.Parallel()
	got, err := parseSink(`repos: ["acme/*", beta/shop]`)
	if err != nil || len(got) != 1 || !slices.Equal(got[0].Repos, []string{"acme/*", "beta/shop"}) {
		t.Fatalf("sinks = %+v, %v", got, err)
	}
	for _, bad := range []string{"repos: []", "repos: [acme]", `repos: ["*"]`, "repos: acme/app", "repos:"} {
		if got, err := parseSink(bad); err == nil {
			t.Errorf("%s was read as %+v: a mistake must not widen a sink to every repository", bad, got)
		}
	}
}

type sinkSchema struct {
	Type struct {
		Enum []string `json:"enum"`
	} `json:"type"`
	On struct {
		Items struct {
			Pattern string `json:"pattern"`
		} `json:"items"`
	} `json:"on"`
	Repos struct {
		Items struct {
			Pattern string `json:"pattern"`
		} `json:"items"`
	} `json:"repos"`
}

func readSinkSchema(t *testing.T) sinkSchema {
	t.Helper()
	raw, err := os.ReadFile("../../docs/config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Properties struct {
			Sinks struct {
				Items struct {
					Properties sinkSchema `json:"properties"`
				} `json:"items"`
			} `json:"sinks"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Properties.Sinks.Items.Properties
}

func TestTheSchemaOfASinkAcceptsWhatTheFileAccepts(t *testing.T) {
	t.Parallel()
	schema := readSinkSchema(t)
	for _, typ := range schema.Type.Enum {
		err := notify.Spec{Type: typ, URLEnv: "U"}.Validate()
		if err != nil && strings.Contains(err.Error(), "must be webhook") {
			t.Errorf("the schema has type %q, which the file refuses", typ)
		}
	}
	accepts := func(field, value string) bool {
		s := notify.Spec{Type: notify.TypeSlack, URLEnv: "U"}
		if field == "on" {
			s.On = []string{value}
		} else {
			s.Repos = []string{value}
		}
		return s.Validate() == nil
	}
	for field, c := range map[string]struct {
		pattern string
		values  []string
	}{
		"on":    {schema.On.Items.Pattern, []string{"failure", "regression", "finding:high", "finding:info", "finding", "finding:", "finding:all", "", "Failure", "failures", "broken_test", "broken", "flaky_rate:0", "flaky_rate:20", "flaky_rate:99", "flaky_rate", "flaky_rate:100", "flaky_rate:05", "flaky_rate:x"}},
		"repos": {schema.Repos.Items.Pattern, []string{"acme/app", "acme/*", "a.b-c_d/e", "acme", "*", "*/*", "acme/ap*", "acme/", ""}},
	} {
		re := regexp.MustCompile(c.pattern)
		for _, v := range c.values {
			if re.MatchString(v) != accepts(field, v) {
				t.Errorf("%s %q: schema %v, file %v", field, v, re.MatchString(v), accepts(field, v))
			}
		}
	}
}
