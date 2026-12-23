package diag

import (
	"regexp"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	goVet    = "go vet"
	maxTyped = 120
)

var (
	reLinter    = regexp.MustCompile(`(?i)\b(golangci-lint|go vet|staticcheck|semgrep|[\w-]*lint)\b`)
	reGoPackage = regexp.MustCompile(`^# (\[?)[^\s\]]+\]?(?: \[\S+\])?$`)
	echoed      = []string{"go build ", "go install ", "go run ", "go test ", goVet + " ", golangci + " ", "vxlint ", "staticcheck ", "semgrep ", "eslint "}
	afterScript = []string{"##[endgroup]", "shell: ", "with:", "env:"}
)

// shell follows the lines of a step and knows which command wrote the next one.
type shell struct {
	step     string
	commands []string
	title    bool
	script   bool
	compiles bool
	vets     bool
}

func (s *shell) read(l string) {
	if run, ok := strings.CutPrefix(l, "##[group]Run "); ok {
		*s = shell{step: s.step, commands: []string{run}, title: true}
		return
	}
	switch {
	case s.title && beginsWith(l, afterScript):
		s.title = false
	case s.title && s.script:
		s.commands = append(s.commands, l)
	case s.title:
		s.commands, s.script = []string{l}, true
	default:
		s.output(l)
	}
}

func (s *shell) output(l string) {
	if c := strings.TrimPrefix(strings.TrimPrefix(l, "+ "), "$ "); beginsWith(c+" ", echoed) {
		s.commands, s.script = []string{c}, true
	}
	if m := reGoPackage.FindStringSubmatch(l); m != nil {
		s.compiles, s.vets = true, m[1] != ""
	} else if strings.TrimLeft(l, " \t") == l {
		s.compiles, s.vets = false, false
	}
}

func (s *shell) linter() (name, command string, ok bool) {
	for _, c := range s.commands {
		if m := reLinter.FindStringSubmatch(c); m != nil {
			return linterName(m[1]), s.typed(c), true
		}
	}
	if len(s.commands) == 1 {
		command = s.typed(s.commands[0])
	}
	return "", command, stepKindOf(s.step) == model.FailLint
}

func (s *shell) typed(command string) string {
	if !s.script || len(command) > maxTyped {
		return ""
	}
	return command
}

func linterName(word string) string {
	if word = strings.ToLower(word); word == "lint" {
		return ""
	}
	return word
}

func lintHintOf(tool, command string) string {
	switch {
	case tool == goVet:
		return "Run `go vet ./...` locally and fix the reported pattern; vet findings fail `go test` too."
	case command == "":
		command = "the command of this step"
	default:
		command = "`" + command + "`"
	}
	return "Run " + command + " locally to see every issue; fix the code, or turn the rule off in the config of the linter with a reason."
}
