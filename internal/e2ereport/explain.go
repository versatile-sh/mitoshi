package e2ereport

import (
	"cmp"
	"path"
	"regexp"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	onlyPlace  = regexp.MustCompile(`^\s*([^\s:]+(?::[\\/][^\s:]+)?):(\d+)\s*\n`)
	panicked   = regexp.MustCompile(`(?m)^thread '[^\n]*' (?:\(\d+\) )?panicked at ([^\n]+?):(\d+)(?::\d+)?:?$`)
	rustNote   = regexp.MustCompile(`(?s)\nnote: run with .*$`)
	javaCall   = regexp.MustCompile(`^\s*at (\S+)\.[^.\s(]+\((\w+\.\w+):(\d+)\)`)
	dotnetCall = regexp.MustCompile(` in (.+?\.\w+):line (\d+)`)
	unitCall   = regexp.MustCompile(`^(?:\s*at \S|\s*File "|\s*#\d+ |\S+:\d+(?::\d+)?:in |Failure/Error:|self = |stack backtrace:|Traceback |\s*❯ \S|(?:async )?def \w+\(|[>E] {3})`)
	anyPlace   = regexp.MustCompile(`((?:[A-Za-z]:)?[\w./\\@+-]+\.(?:py|rb|php|exs?|swift|bats|c|cc|cpp|h|hpp|[cm]?[jt]sx?)):(\d+)`)
)

func (r *Report) explain(e rawError, spec string) rawError {
	if m := onlyPlace.FindStringSubmatch(e.message); m != nil && strings.TrimSpace(e.message[len(m[0]):]) != "" {
		e.file, e.line, e.message = m[1], leading(m[2]), e.message[len(m[0]):]
	}
	switch r.Framework {
	case model.StackRust:
		return explainRust(e)
	case model.StackGo:
		e = r.explainGo(e)
	case model.StackPHPUnit:
		if first, rest, ok := strings.Cut(e.message, "\n"); ok && strings.HasPrefix(first, spec+"::") {
			e.message = rest
		}
	}
	if e.file == "" {
		e.file, e.line = r.calledAt(e, spec)
	}
	if e.file != "" {
		file := slashes(e.file)
		e.file = strings.TrimPrefix(file, workspaceOf(file))
	}
	return e
}

func unitFault(text string) rawError {
	text = strings.ReplaceAll(diag.StripANSI(text), "\r\n", "\n")
	at := 0
	for l := range strings.Lines(text) {
		if strings.TrimSpace(text[:at]) != "" && unitCall.MatchString(l) {
			return rawError{message: strings.TrimSpace(text[:at]), stack: strings.TrimRight(text[at:], "\n")}
		}
		at += len(l)
	}
	return rawError{message: strings.TrimSpace(text)}
}

func explainRust(e rawError) rawError {
	text := cmp.Or(e.stack, e.message)
	at := panicked.FindStringSubmatchIndex(text)
	if at == nil {
		return e
	}
	e.file, e.line = slashes(text[at[2]:at[3]]), leading(text[at[4]:at[5]])
	if rest := strings.TrimSpace(rustNote.ReplaceAllString(text[at[1]:], "")); rest != "" {
		e.message = rest
	}
	return e
}

func (r *Report) calledAt(e rawError, spec string) (string, int) {
	switch r.Framework {
	case model.StackJava:
		for l := range strings.Lines(e.stack) {
			if m := javaCall.FindStringSubmatch(l); m != nil && strings.HasPrefix(m[1], topClass(spec)) {
				return m[2], leading(m[3])
			}
		}
		return "", 0
	case model.StackDotnet:
		if m := dotnetCall.FindStringSubmatch(e.stack); m != nil {
			return m[1], leading(m[2])
		}
		return "", 0
	}
	for _, text := range []string{e.stack, e.message} {
		first := []string(nil)
		for _, m := range anyPlace.FindAllStringSubmatch(text, 50) {
			if file := slashes(m[1]); strings.HasSuffix(file, spec) || strings.HasSuffix(spec, "/"+path.Base(file)) || spec == path.Base(file) {
				return spec, leading(m[2])
			}
			if first == nil && !strings.Contains(m[1], "node_modules") && !strings.Contains(m[1], "site-packages") {
				first = m
			}
		}
		if first != nil {
			return first[1], leading(first[2])
		}
	}
	return "", 0
}

func topClass(class string) string {
	top, _, _ := strings.Cut(class, "$")
	return top
}
