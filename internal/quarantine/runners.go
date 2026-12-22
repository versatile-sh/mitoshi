package quarantine

import (
	"path"
	"regexp"
	"strings"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type runner struct {
	name   string
	stacks []string
	test   func(e model.QuarantineEntry) string
	whole  func(names []string) string
}

var runners = []runner{
	{"go", []string{model.StackGo}, goTest, joined("|", "")},
	{"playwright", []string{model.E2EPlaywright}, playwrightTest, joined("|", "(?!)")},
	{"jest", []string{model.StackJest}, fullName(" "), notOneOf},
	{"vitest", []string{model.StackVitest}, fullName("(?: > | )"), notOneOf},
	{"pytest", []string{model.StackPytest}, pytestTest, joined("\n", "")},
	{"cargo", []string{model.StackRust}, cargoTest, exactly},
	{"nextest", []string{model.StackRust}, nextestTest, noneOf},
	{"dotnet", []string{model.StackDotnet}, dotnetTest, joined("&", "FullyQualifiedName!=none")},
	{"maven", []string{model.StackJava}, mavenTest, joined(",", "!none")},
}

func joined(sep, empty string) func([]string) string {
	return func(names []string) string {
		if len(names) == 0 {
			return empty
		}
		return strings.Join(names, sep)
	}
}

func titles(e model.QuarantineEntry) []string { return strings.Split(e.Name, " › ") }

func goTest(e model.QuarantineEntry) string {
	parts := strings.Split(strings.Join(titles(e), "/"), "/")
	for i, p := range parts {
		parts[i] = "^" + regexp.QuoteMeta(p) + "$"
	}
	return strings.Join(parts, "/")
}

func playwrightTest(e model.QuarantineEntry) string {
	return regexp.QuoteMeta(strings.TrimSpace(e.Suite+" "+strings.Join(titles(e), " "))) + "(?= @|$)"
}

func fullName(between string) func(model.QuarantineEntry) string {
	return func(e model.QuarantineEntry) string {
		parts := titles(e)
		for i, p := range parts {
			parts[i] = regexp.QuoteMeta(p)
		}
		return strings.Join(parts, between)
	}
}

func notOneOf(names []string) string {
	if len(names) == 0 {
		return ".*"
	}
	return "^(?!(?:" + strings.Join(names, "|") + ")$)"
}

func pytestTest(e model.QuarantineEntry) string {
	file, class := e.Suite, ""
	if !strings.HasSuffix(file, ".py") {
		parts := strings.Split(e.Suite, ".")
		n := len(parts)
		for n > 1 && startsUpper(parts[n-1]) {
			n--
		}
		file, class = strings.Join(parts[:n], "/")+".py", strings.Join(parts[n:], "::")
	}
	if strings.HasSuffix(e.File, ".py") {
		file = e.File
	}
	id := []string{path.Clean(file)}
	if class != "" {
		id = append(id, class)
	}
	return "--deselect=" + strings.Join(append(id, titles(e)...), "::")
}

func startsUpper(s string) bool {
	for _, r := range s {
		return unicode.IsUpper(r)
	}
	return false
}

func cargoTest(e model.QuarantineEntry) string { return "--skip=" + strings.Join(titles(e), "::") }

func exactly(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return "--exact\n" + strings.Join(names, "\n")
}

var nextestText = strings.NewReplacer(`\`, `\\`, `)`, `\)`, `,`, `\,`)

func nextestTest(e model.QuarantineEntry) string {
	test := "test(=" + nextestText.Replace(strings.Join(titles(e), "::")) + ")"
	if e.Suite == "" {
		return test
	}
	return "(binary_id(=" + nextestText.Replace(e.Suite) + ") & " + test + ")"
}

func noneOf(names []string) string {
	if len(names) == 0 {
		return "all()"
	}
	return "not (" + strings.Join(names, " + ") + ")"
}

func method(e model.QuarantineEntry) string {
	name := strings.Join(titles(e), ".")
	if at := strings.IndexAny(name, "({["); at > 0 {
		name = name[:at]
	}
	return strings.TrimSpace(strings.TrimPrefix(name, e.Suite+"."))
}

var dotnetText = strings.NewReplacer(`\`, `\\`, `!`, `\!`, `&`, `\&`, `|`, `\|`, `=`, `\=`, `~`, `\~`)

func dotnetTest(e model.QuarantineEntry) string {
	return "FullyQualifiedName!=" + dotnetText.Replace(strings.TrimPrefix(e.Suite+"."+method(e), "."))
}

func mavenTest(e model.QuarantineEntry) string {
	name := method(e)
	if e.Suite == "" || strings.ContainsAny(e.Suite+name, ",#!*? ") {
		return ""
	}
	return "!" + e.Suite + "#" + name
}
