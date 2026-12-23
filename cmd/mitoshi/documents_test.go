package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const root = "../../"

func readText(t *testing.T, file string) string {
	t.Helper()
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func TestTheDocumentsUseOnlyCommandsAndFlagsThatExist(t *testing.T) {
	t.Setenv("RUNNER_TEMP", t.TempDir())
	help := map[string]string{"version": "", "help": ""}
	for _, name := range names() {
		_, help[name], _ = runWith(name, "--help")
	}
	code := regexp.MustCompile("(?s)```[a-z]*\n(.*?)```|`([^`\n]+)`")
	typed := regexp.MustCompile(`(?m)(?:^|[\s($"])mitoshi +([a-z][a-z-]*)([^\n|)]*)`)
	flag := regexp.MustCompile(`(?:^|[\s\[])(--[a-z0-9-]+)`)
	looked := 0
	for _, place := range []string{"README.md", "llms.txt", "skills/*/*.md", "docs/*.md", "docs/guide/*.md", "docs/pt-br/guide/*.md"} {
		files, err := filepath.Glob(root + place)
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %v", place, err)
		}
		forAgents := place == "llms.txt" || strings.HasPrefix(place, "skills/")
		for _, file := range files {
			for _, piece := range code.FindAllStringSubmatch(readText(t, file), -1) {
				for _, m := range typed.FindAllStringSubmatch(strings.ReplaceAll(piece[1]+piece[2], "\\\n", " "), -1) {
					flags, ok := help[m[1]]
					if !ok && forAgents {
						t.Errorf("%s names mitoshi %s, and there is no such command", file, m[1])
					}
					for _, f := range flag.FindAllStringSubmatch(m[2], -1) {
						looked++
						if ok && f[1] != "--help" && !regexp.MustCompile(`(?m)^  `+f[1]+`(\s|$)`).MatchString(flags) {
							t.Errorf("%s gives %s to mitoshi %s, which does not take it", file, f[1], m[1])
						}
					}
				}
			}
		}
	}
	if looked < 200 {
		t.Errorf("only %d flags were looked at", looked)
	}
}

func TestTheShortPageForAgentsNamesEveryKeyOfTheConfiguration(t *testing.T) {
	var schema struct {
		Properties map[string]any `json:"properties"`
	}
	if err := json.Unmarshal([]byte(readText(t, root+"docs/config.schema.json")), &schema); err != nil || len(schema.Properties) < 10 {
		t.Fatalf("%d keys, %v", len(schema.Properties), err)
	}
	_, said, _ := strings.Cut(readText(t, root+"llms.txt"), "\n- `mitoshi.yaml`")
	said, _, _ = strings.Cut(said, "\n")
	for key := range schema.Properties {
		if !strings.Contains(said, "`"+key+"`") {
			t.Errorf("llms.txt does not name the key %s", key)
		}
	}
}
