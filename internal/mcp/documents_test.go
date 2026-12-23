package mcp

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestTheDocumentsNameTheToolsThatExist(t *testing.T) {
	t.Parallel()
	var here, all []string
	for _, tool := range NewCore(&githubBackend{}, "test").Tools() {
		here = append(here, tool.Name)
	}
	for _, e := range registered() {
		all = append(all, e.info.Name)
	}
	named := regexp.MustCompile("`((?:get|list|compare|analyze|search)_[a-z0-9_]+)`")
	for file, know := range map[string][]string{
		"docs/guide/15-agents.md": all, "docs/pt-br/guide/15-agents.md": all, "docs/guide/17-agent-task-guides.md": all,
		"llms.txt": here, "skills/mitoshi/SKILL.md": here, "skills/mitoshi-setup/SKILL.md": here,
	} {
		raw, err := os.ReadFile("../../" + file)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for _, m := range named.FindAllStringSubmatch(text, -1) {
			if !slices.Contains(know, m[1]) {
				t.Errorf("%s names the tool %s, and there is none", file, m[1])
			}
		}
		for _, name := range know {
			switch rows := strings.Count(text, "\n| `"+name+"` |"); {
			case strings.Contains(file, "15-agents") && rows != 1:
				t.Errorf("%s has %d rows for %s, want one", file, rows, name)
			case !strings.Contains(file, "/guide/") && !strings.Contains(text, "`"+name+"`"):
				t.Errorf("%s does not name the tool %s", file, name)
			}
		}
	}
}
