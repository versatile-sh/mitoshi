package e2ereport

import (
	"cmp"
	"encoding/xml"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxProperties = 200

var (
	jvmClass     = regexp.MustCompile(`^(?:[a-z_][a-z0-9_]*\.)+[A-Z]\w*(?:[$.]\w+)*$`)
	dotnetClass  = regexp.MustCompile(`^[A-Z]\w*(?:[.+][A-Z]\w*)+$`)
	capabilities = regexp.MustCompile(`^([a-zA-Z]+)\.([0-9][0-9_]*)\.([a-zA-Z0-9_]+)\.`)
	filePath     = regexp.MustCompile(`(?i)\.(py|rb|[cm]?[jt]sx?|php|exs?|bats|rs|go|feature|swift|dart|lua|sh|cs|java|kt)$`)
	byExtension  = map[string]string{
		".py": model.StackPytest, ".rb": model.StackRSpec, ".php": model.StackPHPUnit, ".exs": model.StackElixir, ".bats": model.StackBats,
		".rs": model.StackRust, ".swift": model.StackSwift, ".java": model.StackJava, ".kt": model.StackJava, ".cs": model.StackDotnet,
	}
	byRoot = map[string]string{
		"nextest-run": model.StackRust, "pytest tests": model.StackPytest, "pytest": model.StackPytest, "jest tests": model.StackJest,
		"vitest tests": model.StackVitest, "mocha tests": model.StackMocha, "alltests": model.StackGoogleTest, "testresults": model.StackSwift,
	}
)

func looksLikeFile(p string) bool { return filePath.MatchString(p) }

type junitMarks struct {
	root   string
	bare   bool
	first  string
	props  map[string]string
	seen   int
	jvm    bool
	golang bool
	tells  bool
}

func (m *junitMarks) suite(t xml.StartElement) {
	m.props = nil
	m.first = cmp.Or(m.first, attr(t, "name"))
	m.tells = m.tells || hasAttr(t, "flakes")
	m.jvm = m.jvm || strings.Contains(attr(t, "noNamespaceSchemaLocation"), "surefire")
}

func (m *junitMarks) property(name, value string) {
	if m.seen++; m.seen > maxProperties {
		return
	}
	m.golang = m.golang || name == "go.version"
	m.jvm = m.jvm || strings.HasPrefix(name, "java.")
	switch name {
	case "specId", "suiteName", "capabilities", "file":
		if m.props == nil {
			m.props = map[string]string{}
		}
		m.props[name] = value
	}
}

func (m *junitMarks) webdriver() bool {
	return m.props["specId"] != "" && m.props["capabilities"] != ""
}

func (d *junitDecoder) stackOf(c junitCase) string {
	m, suite := &d.marks, junitSuite{}
	names := make([]string, 0, len(d.suites))
	for _, s := range d.suites {
		suite, names = s, append(names, s.name)
	}
	switch {
	case m.webdriver():
		return model.StackWebdriverIO
	case byRoot[strings.ToLower(m.root)] != "":
		return byRoot[strings.ToLower(m.root)]
	case byRoot[strings.ToLower(m.first)] != "":
		return byRoot[strings.ToLower(m.first)]
	case strings.HasPrefix(m.first, "rspec"):
		return model.StackRSpec
	case strings.HasSuffix(m.root, ".xctest"):
		return model.StackSwift
	case m.golang:
		return model.StackGo
	case c.asserts:
		return model.StackPHPUnit
	case strings.HasPrefix(c.class, "Elixir."):
		return model.StackElixir
	case m.jvm, strings.HasPrefix(path.Base(d.entry), "TEST-"):
		return model.StackJava
	case strings.HasSuffix(suite.name, ".dll"), strings.HasSuffix(suite.pack, ".dll"):
		return model.StackDotnet
	case m.bare && c.file != "" && scriptFile.MatchString(c.file) && (c.class == "test" || c.class == strings.Join(names, ".")):
		return model.StackNode
	}
	for _, p := range []string{c.file, suite.file, c.class, suite.name} {
		if s := byExtension[strings.ToLower(path.Ext(p))]; s != "" {
			return s
		}
	}
	if jvmClass.MatchString(c.class) {
		return model.StackJava
	}
	return model.StackJUnit
}

func (d *junitDecoder) addUnit(c junitCase) {
	u := unitCase{status: model.E2EAttemptPassed, took: milliseconds(c.time), media: c.media}
	u.line, _ = strconv.Atoi(c.line)
	u.spec, u.project, u.titles = d.placeOf(c)
	problems := append(c.problems["error"], c.problems["failure"]...)
	switch {
	case c.later:
		u.status = model.E2EAttemptSkipped
	case len(problems) > 0:
		u.status, u.faults = model.E2EAttemptFailed, problems[:min(len(problems), maxErrors)]
		if c.noise != "" {
			u.faults = []rawError{unitFault(c.noise)}
		}
	case c.skipped && c.noise != "":
		u.status, u.faults = model.E2EAttemptFailed, []rawError{unitFault(c.noise)}
	case c.skipped:
		u.status = model.E2EAttemptSkipped
	}
	total := 0
	for _, kind := range []string{"flakyFailure", "flakyError", "rerunFailure", "rerunError"} {
		total += c.counts[kind]
		for _, e := range c.problems[kind] {
			if len(u.before) < maxAttempts-1 {
				u.before = append(u.before, unitTry{fault: e})
			}
		}
	}
	u.untold = total - len(u.before)
	d.out.note(model.SkipTruncated, u.untold)
	d.unit.add(u)
	if len(d.suites) == 0 {
		return
	}
	s := &d.suites[len(d.suites)-1]
	if s.specs == 0 || s.spec != u.spec || s.project != u.project {
		s.specs++
		s.spec, s.project = u.spec, u.project
	}
	if start := timeOf(c.start); !start.IsZero() && u.took != nil {
		d.unit.ran(u.project, u.spec, start, duration(u.took))
		s.took = nil
	}
}

func (d *junitDecoder) endSuite(s junitSuite) {
	if d.unit == nil || s.specs == 0 || s.took == nil || s.start.IsZero() {
		return
	}
	switch d.out.Framework {
	case model.StackVitest, model.StackNode:
		return
	}
	if s.specs == 1 {
		d.unit.ran(s.project, s.spec, s.start, duration(s.took))
	} else {
		d.unit.whole.add(s.start, duration(s.took))
	}
}

func (d *junitDecoder) endUnit() {
	if d.out.Framework == model.StackGo {
		d.out.blameSubtests()
	}
	d.unit.raw = d.marks.tells || d.out.Framework == model.StackRust || d.out.Framework == model.StackWebdriverIO
	d.unit.finish(model.E2ELacksRunStatus)
}

func (d *junitDecoder) placeOf(c junitCase) (spec, project string, titles []string) {
	suite, file := junitSuite{}, c.file
	for _, s := range d.suites {
		suite, file = s, cmp.Or(file, s.file)
	}
	class, name := cmp.Or(c.class, suite.name), c.name
	switch d.out.Framework {
	case model.StackPytest:
		return pythonPlace(c.class, c.file, name)
	case model.StackRSpec:
		if file == "" {
			file = strings.ReplaceAll(class, ".", "/") + ".rb"
		}
		return slashed(file), "", []string{name}
	case model.StackWebdriverIO:
		return d.webdriverPlace(c, suite)
	case model.StackElixir:
		return strings.TrimPrefix(class, "Elixir."), "", []string{name}
	case model.StackPHPUnit:
		return cmp.Or(c.kind, class), "", []string{name}
	case model.StackGo:
		if strings.HasSuffix(suite.name, c.class) {
			class = suite.name
		}
		if problems := c.problems["failure"]; name == goMain && len(problems) > 0 && strings.Contains(problems[0].stack, "[build failed]") {
			name = goBuild
		}
		return class, "", []string{name}
	case model.StackNode:
		for _, s := range d.suites {
			titles = append(titles, s.name)
		}
		return file, "", append(titles, name)
	case model.StackJest, model.StackVitest, model.StackMocha:
		return scriptPlace(class, cmp.Or(file, suite.name), name)
	}
	if looksLikeFile(class) && class == file {
		return slashed(file), "", strings.Split(name, titleSep)
	}
	return class, "", strings.Split(withoutClass(class, name), titleSep)
}

func withoutClass(class, name string) string {
	if rest, ok := strings.CutPrefix(name, class+"."); ok && class != "" && rest != "" {
		return rest
	}
	return name
}

func pythonPlace(class, file, name string) (spec, project string, titles []string) {
	if looksLikeFile(class) {
		return slashed(class), "", strings.Split(name, titleSep)
	}
	module := class
	if class == "" {
		module = name
	}
	parts := strings.Split(module, ".")
	end := 1
	for end < len(parts) && (parts[end] == "" || parts[end][0] < 'A' || parts[end][0] > 'Z') {
		end++
	}
	if file == "" {
		file = strings.Join(parts[:end], "/") + ".py"
	}
	return slashed(file), "", append(append([]string{}, parts[end:]...), name)
}

func scriptPlace(class, file, name string) (spec, project string, titles []string) {
	if looksLikeFile(class) {
		file, class = class, ""
	}
	if name == file && class == "" {
		return slashed(file), "", []string{noSuiteRan}
	}
	name = strings.ReplaceAll(name, " > ", titleSep)
	if class == "" || class == file || strings.HasPrefix(model.TestKey("", name), model.TestKey("", class)) || strings.HasSuffix(name, class) {
		return slashed(file), "", strings.Split(name, titleSep)
	}
	return slashed(file), "", append([]string{class}, strings.Split(name, titleSep)...)
}

func (d *junitDecoder) webdriverPlace(c junitCase, suite junitSuite) (spec, project string, titles []string) {
	p := d.marks.props
	project, class := webdriverProject(c.class, p["capabilities"])
	own := strings.ReplaceAll(p["suiteName"], " ", "_")
	if above, ok := strings.CutSuffix(class, own); ok && own != "" {
		if above = strings.Trim(above, "."); above != "" {
			titles = strings.Split(above, ".")
		}
		titles = append(titles, p["suiteName"])
	} else {
		titles = append(titles, cmp.Or(class, suite.name))
	}
	return slashed(strings.TrimPrefix(cmp.Or(p["file"], c.file, suite.file, class), "file://")), project, append(titles, c.name)
}

func webdriverProject(class, given string) (project, rest string) {
	m := capabilities.FindStringSubmatch(class)
	if m == nil {
		m = capabilities.FindStringSubmatch(given + ".")
	}
	rest = strings.TrimPrefix(strings.TrimPrefix(class, given), ".")
	if m == nil {
		return given, rest
	}
	return m[1] + " on " + m[3], strings.TrimPrefix(class, m[0])
}
