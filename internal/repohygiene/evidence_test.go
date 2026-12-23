package repohygiene

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

var securityPages = []string{"docs/SECURITY-HOMOLOGATION.md", "docs/SECURITY-MODEL.md"}

var (
	repository = os.DirFS("../..")
	inCode     = regexp.MustCompile("`([^`]+)`")
	testName   = regexp.MustCompile(`^(?:Test|Fuzz)[A-Z]\w*$`)
	testFunc   = regexp.MustCompile(`(?m)^func ((?:Test|Fuzz)\w+)\(`)
	ownFile    = regexp.MustCompile(`^(?:(?:\.github|action|cmd|deploy|docs|e2e|examples|internal|skills|tools|web)/\S+|\S+\.(?:go|sql|sh|py|tsx?))$`)
	shellWord  = regexp.MustCompile(`'([^']*)'|&&|;|[^\s';]+`)
	braces     = regexp.MustCompile(`^(.*)\{([^}]*)\}(.*)$`)
	writesHTML = regexp.MustCompile(`dangerouslySetInnerHTML|insertAdjacentHTML|createContextualFragment|setHTML|\.(?:inner|outer)HTML|document\.write|srcDoc`)
)

type row struct {
	page  string
	line  int
	about string
	cells map[string]string
}

func codeIn(text string) []string {
	var found []string
	for _, m := range inCode.FindAllStringSubmatch(text, -1) {
		found = append(found, m[1])
	}
	return found
}

func linesOf(t *testing.T, page string) []string {
	t.Helper()
	text, err := fs.ReadFile(repository, page)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(string(text), "\n")
}

func cellsOf(line string) []string {
	const kept = "\x00"
	cells := strings.Split(strings.Trim(strings.ReplaceAll(line, `\|`, kept), "| "), " | ")
	for i, cell := range cells {
		cells[i] = strings.TrimSpace(strings.ReplaceAll(cell, kept, "|"))
	}
	return cells
}

func rowsWithColumn(t *testing.T, column string) []row {
	t.Helper()
	var found []row
	for _, page := range securityPages {
		var head []string
		for i, line := range linesOf(t, page) {
			switch cells := cellsOf(line); {
			case !strings.HasPrefix(line, "|"):
				head = nil
			case head == nil:
				head = cells
			case strings.HasPrefix(line, "| ---"), strings.HasPrefix(line, "|---"), !slices.Contains(head, column):
			case len(cells) != len(head):
				t.Errorf("%s:%d has %d cells, want %d", page, i+1, len(cells), len(head))
			default:
				named := map[string]string{}
				for n, cell := range cells {
					named[head[n]] = cell
				}
				found = append(found, row{page: page, line: i + 1, about: cells[0], cells: named})
			}
		}
	}
	if len(found) == 0 {
		t.Fatalf("no table has a column %q", column)
	}
	return found
}

func expand(name string) []string {
	m := braces.FindStringSubmatch(name)
	if m == nil {
		return []string{strings.TrimSuffix(name, "/")}
	}
	var all []string
	for _, part := range strings.Split(m[2], ",") {
		all = append(all, expand(m[1]+part+m[3])...)
	}
	return all
}

func textOf(name string, without func(name string) bool) (string, error) {
	var all strings.Builder
	err := fs.WalkDir(repository, name, func(file string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.Name() == "node_modules":
			return fs.SkipDir
		case d.IsDir(), without(file):
			return nil
		}
		text, err := fs.ReadFile(repository, file)
		all.Write(text)
		all.WriteByte('\n')
		return err
	})
	return all.String(), err
}

func isTest(name string) bool { return strings.HasSuffix(name, "_test.go") }

var testNames = sync.OnceValues(func() (map[string]bool, error) {
	all := map[string]bool{}
	for _, folder := range []string{"cmd", "e2e", "internal", "tools"} {
		text, err := textOf(folder, func(name string) bool { return !isTest(name) })
		if err != nil {
			return nil, err
		}
		for _, m := range testFunc.FindAllStringSubmatch(text, -1) {
			all[m[1]] = true
		}
	}
	return all, nil
})

func TestTheSecurityPagesNameOnlyTestsAndFilesThatExist(t *testing.T) {
	t.Parallel()
	known, err := testNames()
	if err != nil {
		t.Fatal(err)
	}
	for _, page := range securityPages {
		for i, line := range linesOf(t, page) {
			for _, name := range codeIn(line) {
				switch {
				case testName.MatchString(name) && !known[name]:
					t.Errorf("%s:%d names the test %s, which does not exist", page, i+1, name)
				case !ownFile.MatchString(name):
				default:
					for _, file := range expand(name) {
						if _, err := fs.Stat(repository, file); err != nil {
							t.Errorf("%s:%d names %s, which does not exist: write each path from the root of the repository", page, i+1, file)
						}
					}
				}
			}
		}
	}
}

func TestEachControlIsEnforcedWhereThePageSays(t *testing.T) {
	t.Parallel()
	for _, r := range rowsWithColumn(t, "Enforced at") {
		var file, text string
		for _, name := range codeIn(r.cells["Enforced at"]) {
			if ownFile.MatchString(name) {
				file = name
				text, _ = textOf(name, isTest)
				continue
			}
			if !regexp.MustCompile(`(?:^|\W)` + regexp.QuoteMeta(name) + `(?:\W|$)`).MatchString(text) {
				t.Errorf("%s:%d says that %s stands in %q, and it does not", r.page, r.line, name, file)
			}
		}
		if file == "" {
			t.Errorf("%s:%d names no file that enforces %q", r.page, r.line, r.about)
		}
	}
}

func TestEachImplementedControlNamesItsTest(t *testing.T) {
	t.Parallel()
	for _, r := range rowsWithColumn(t, "Status") {
		if r.cells["Status"] != "Implemented" {
			continue
		}
		var named []string
		for _, cell := range r.cells {
			named = append(named, codeIn(cell)...)
		}
		if !slices.ContainsFunc(named, testName.MatchString) {
			t.Errorf("%s:%d says that %q is implemented, and names no test", r.page, r.line, r.about)
		}
	}
}

func notFoundBy(command []string) []string {
	none := command[0] == "!"
	if none {
		command = command[1:]
	}
	tool, words, flags, without := command[0], command[1:], "(?m)", func(string) bool { return false }
	var patterns, files, problems []string
	for i := 0; i < len(words); i++ {
		switch word := words[i]; {
		case tool == "rg" && word == "-e":
			i++
			patterns = append(patterns, words[i])
		case tool == "rg" && word == "-g":
			i++
			without = func(name string) bool {
				fits, _ := path.Match(strings.TrimPrefix(words[i], "!**/"), path.Base(name))
				return fits
			}
		case strings.HasPrefix(word, "-"):
			if tool == "rg" && strings.Contains(word, "i") {
				flags = "(?mi)"
			}
		case tool == "rg" && len(patterns) == 0:
			patterns = append(patterns, word)
		case tool == "rg", tool == "cat", tool == "ls", ownFile.MatchString(word):
			files = append(files, expand(word)...)
		}
	}
	var text strings.Builder
	for _, file := range files {
		part, err := textOf(file, without)
		if err != nil {
			problems = append(problems, file+" does not exist")
		}
		text.WriteString(part)
	}
	for _, pattern := range patterns {
		if regexp.MustCompile(flags+pattern).MatchString(text.String()) == none {
			problems = append(problems, map[bool]string{false: "nothing fits ", true: "something fits "}[none]+pattern)
		}
	}
	return problems
}

func TestEachEvidenceCommandFindsWhatThePageSays(t *testing.T) {
	t.Parallel()
	for _, r := range rowsWithColumn(t, "Evidence command") {
		commands := codeIn(r.cells["Evidence command"])
		if len(commands) == 0 {
			t.Errorf("%s:%d has no command", r.page, r.line)
		}
		for _, command := range commands {
			var one []string
			for _, m := range append(shellWord.FindAllStringSubmatch(command, -1), []string{";"}) {
				if word := m[0]; word != ";" && word != "&&" {
					if strings.HasPrefix(word, "'") {
						word = m[1]
					}
					one = append(one, word)
					continue
				}
				if len(one) == 0 {
					continue
				}
				for _, problem := range notFoundBy(one) {
					t.Errorf("%s:%d: %s: %s", r.page, r.line, strings.Join(one, " "), problem)
				}
				one = nil
			}
		}
	}
}

func TestTheDashboardWritesNoHTMLFromData(t *testing.T) {
	t.Parallel()
	all, err := published()
	if err != nil {
		t.Fatal(err)
	}
	read := 0
	for name, text := range all {
		if !strings.HasPrefix(name, "web/src/") {
			continue
		}
		read++
		if found := writesHTML.Find(text); found != nil {
			t.Errorf("%s uses %s: show data as text, or as elements of a list like HtmlBody", name, found)
		}
	}
	if read < 500 {
		t.Errorf("only %d files of the dashboard were read", read)
	}
}
