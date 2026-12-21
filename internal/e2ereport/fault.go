package e2ereport

import (
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxFault  = maxMessage + maxStack
	buildMark = "\nThe error was:\n"
)

func isCall(line string) bool {
	rest := strings.TrimLeft(line, " \t")
	return len(rest) < len(line) && strings.HasPrefix(rest, "at ")
}

func splitFault(text string) rawError {
	text = strings.ReplaceAll(diag.StripANSI(text), "\r\n", "\n")
	at := 0
	for l := range strings.Lines(text) {
		if isCall(l) {
			break
		}
		at += len(l)
	}
	if strings.TrimSpace(text[:at]) == "" {
		return rawError{message: text}
	}
	return rawError{message: strings.TrimRight(text[:at], "\n"), stack: text[at:]}
}

func saysNoReason(line string) bool {
	return line == "" || line == "Error: Webpack Compilation Error" || strings.HasPrefix(line, "./") || strings.HasPrefix(line, "../") ||
		(strings.HasPrefix(line, "Module build failed (from ") && strings.HasSuffix(line, "):"))
}

func buildFault(text, spec string) rawError {
	e := splitFault(text)
	at := strings.Index(e.message, buildMark)
	if at < 0 {
		return e
	}
	at += len(buildMark)
	for l := range strings.Lines(e.message[at:]) {
		if !saysNoReason(strings.TrimSpace(l)) {
			break
		}
		at += len(l)
	}
	if at == len(e.message) {
		return e
	}
	head, reason := e.message[:at], e.message[at:]
	first, _, _ := strings.Cut(reason, "\n")
	if from, to := pathTo(spec, slashes(first)); to > 0 {
		e.file, e.line = spec, leading(first[strings.LastIndexByte(first, '(')+1:])
		if isAbsolute(slashes(first[from:to])) {
			reason = strings.ReplaceAll(reason, first[from:to], spec)
		}
	}
	e.message, e.stack = reason, head+e.stack
	return e
}

func slashes(s string) string { return strings.ReplaceAll(s, `\`, "/") }

func isAbsolute(p string) bool { return strings.HasPrefix(p, "/") || strings.Index(p, ":/") == 1 }

func pathTo(spec, text string) (from, to int) {
	at := strings.Index(text, "/"+spec)
	if at < 0 || spec == "" {
		return 0, 0
	}
	to = at + 1 + len(spec)
	if to < len(text) && !strings.ContainsRune(" :('\"`", rune(text[to])) {
		return 0, 0
	}
	return strings.LastIndexAny(text[:at], " \t('\"`") + 1, to
}

func leading(s string) int {
	digits := s[:len(s)-len(strings.TrimLeft(s, "0123456789"))]
	n, err := strconv.ParseInt(digits, 10, 32)
	if err != nil {
		return 0
	}
	return int(n)
}

func locate(errs []model.E2EError, spec string) {
	for i := range errs {
		e := &errs[i]
		if e.File != "" {
			continue
		}
		for l := range strings.Lines(e.Stack) {
			if at := lineIn(slashes(l), spec); at > 0 {
				e.File, e.Line = spec, at
				break
			}
		}
	}
}

func lineIn(call, spec string) int {
	at := strings.LastIndex(call, spec+":")
	if spec == "" || at < 1 || !strings.ContainsRune("/( ", rune(call[at-1])) || !isCall(call) || strings.Contains(call, "/__cypress/") {
		return 0
	}
	return leading(call[at+len(spec)+1:])
}
