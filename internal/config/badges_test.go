package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func parseBadge(entry string) (*Config, error) {
	return Parse("mitoshi.yaml", []byte("badges:\n  - "+entry+"\n"), nil)
}

func TestABadgeIsOpenForExactlyTheRepositoriesOfTheList(t *testing.T) {
	t.Parallel()
	c, err := Parse("mitoshi.yaml", []byte(`badges:
  - { repo: "Acme/Shop", branches: ["release/1.x"], workflows: ["e2e", "browser tests"] }
  - repo: acme/kit.js
`), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := Badge{Repo: "Acme/Shop", Branches: []string{"release/1.x"}, Workflows: []string{"e2e", "browser tests"}}
	for _, repo := range []string{"Acme/Shop", "acme/shop", "ACME/SHOP"} {
		if got := c.BadgeFor(repo); got == nil || !reflect.DeepEqual(*got, want) {
			t.Errorf("%s: %+v", repo, got)
		}
	}
	if got := c.BadgeFor("acme/kit.js"); got == nil || got.Branches == nil || got.Workflows == nil || len(got.Branches)+len(got.Workflows) != 0 {
		t.Errorf("an entry with a repository only: %+v", got)
	}
	for name, repo := range map[string]string{
		"another one of the owner":     "acme/api",
		"every one of the owner":       "acme/*",
		"longer name":                  "acme/shop2",
		"shorter name":                 "acme/sho",
		"a letter that folds to one k": "acme/\u212ait.js",
		"a letter that folds to one s": "acme/\u017fhop",
		"full width":                   "acme/\uff53hop",
		"any character":                "acme/kit_js",
		"line at the end":              "acme/shop\n",
		"space at the end":             "acme/shop ",
		"zero byte":                    "acme/shop\x00",
		"path":                         "acme/shop/runs",
		"owner alone":                  "acme",
		"nothing":                      "",
	} {
		if got := c.BadgeFor(repo); got != nil {
			t.Errorf("%s: %q opens the badge of %s", name, repo, got.Repo)
		}
	}
	var none *Config
	if none.BadgeFor("acme/shop") != nil || Default().BadgeFor("acme/shop") != nil {
		t.Error("a badge is open without an entry")
	}
}

func TestABadgeEntryIsRefusedWhenItOpensMoreThanOneRepositoryOrNone(t *testing.T) {
	t.Parallel()
	many := strings.TrimSuffix(strings.Repeat("a, ", maxBadgeNames+1), ", ")
	for name, entry := range map[string]string{
		"no repository":            `{ branches: ["main"] }`,
		"whole owner":              `{ repo: "acme/*" }`,
		"every repository":         `{ repo: "*" }`,
		"owner alone":              `{ repo: "acme" }`,
		"list of repositories":     `{ repo: ["acme/shop"] }`,
		"look-alike letter":        "{ repo: \"acme/\u212ait\" }",
		"not a mapping":            `acme/shop`,
		"unknown key":              `{ repo: "acme/shop", public: true }`,
		"empty branch":             `{ repo: "acme/shop", branches: [""] }`,
		"branch with a space":      `{ repo: "acme/shop", branches: [" main"] }`,
		"workflow with a tab":      `{ repo: "acme/shop", workflows: ["a\tb"] }`,
		"workflow as long as this": `{ repo: "acme/shop", workflows: ["` + strings.Repeat("a", maxBadgeName+1) + `"] }`,
		"too many branches":        `{ repo: "acme/shop", branches: [` + many + `] }`,
		"too many workflows":       `{ repo: "acme/shop", workflows: [` + many + `] }`,
		"workflow that is a map":   `{ repo: "acme/shop", workflows: [{ a: 1 }] }`,
	} {
		if c, err := parseBadge(entry); err == nil {
			t.Errorf("%s: read as %+v", name, c.Badges)
		} else if !strings.Contains(err.Error(), "mitoshi.yaml:2: ") {
			t.Errorf("%s: the error names no line: %v", name, err)
		}
	}
	if _, err := Parse("mitoshi.yaml", []byte("badges:\n  - { repo: acme/shop }\n  - { repo: Acme/Shop }\n"), nil); err == nil || !strings.Contains(err.Error(), "listed twice") {
		t.Errorf("two entries for one repository: %v", err)
	}
	if _, err := Parse("mitoshi.yaml", []byte("badges: { repo: acme/shop }\n"), nil); err == nil {
		t.Error("badges is a list")
	}
	var long strings.Builder
	for i := range maxBadges + 1 {
		long.WriteString("  - { repo: acme/a" + strconv.Itoa(i) + " }\n")
	}
	if _, err := Parse("mitoshi.yaml", []byte("badges:\n"+long.String()), nil); err == nil {
		t.Error("the list has no limit")
	}
}

func TestAFileOfACheckoutCannotOpenABadge(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "mitoshi.yaml")
	if err := os.WriteFile(file, []byte("badges: [{ repo: acme/shop }]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(string) string { return "" }
	if _, err := Open("", dir, env); err == nil || !strings.Contains(err.Error(), "--config") {
		t.Errorf("a checked out repository opens a door of the server: %v", err)
	}
	if c, err := Open(file, dir, env); err != nil || c.BadgeFor("acme/shop") == nil {
		t.Errorf("a file the operator names is refused: %v", err)
	}
}

func TestTheSchemaOfABadgeAcceptsWhatTheFileAccepts(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../docs/config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	type names struct {
		MaxItems int `json:"maxItems"`
		Items    struct {
			MaxLength int `json:"maxLength"`
		} `json:"items"`
	}
	var doc struct {
		Properties struct {
			Badges struct {
				MaxItems int `json:"maxItems"`
				Items    struct {
					Required   []string `json:"required"`
					Properties struct {
						Repo struct {
							Pattern string `json:"pattern"`
						} `json:"repo"`
						Branches  names `json:"branches"`
						Workflows names `json:"workflows"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"badges"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	schema := doc.Properties.Badges
	want := names{MaxItems: maxBadgeNames}
	want.Items.MaxLength = maxBadgeName
	if entry := schema.Items; schema.MaxItems != maxBadges || strings.Join(entry.Required, " ") != "repo" || entry.Properties.Branches != want || entry.Properties.Workflows != want {
		t.Errorf("schema = %+v", schema)
	}
	repo := regexp.MustCompile(schema.Items.Properties.Repo.Pattern)
	for _, v := range []string{"acme/shop", "Acme/kit.js", "acme/*", "acme", "*", "acme/shop/runs", "acme/ shop"} {
		if _, err := parseBadge(`{ repo: "` + v + `" }`); repo.MatchString(v) != (err == nil) {
			t.Errorf("repo %q: schema %v, file %v", v, repo.MatchString(v), err == nil)
		}
	}
}
