package e2ereport

import (
	"bufio"
	"bytes"
	"cmp"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/junit"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxReportLine = 1 << 20

var (
	tapKey    = regexp.MustCompile(`^(\w+):\s*(.*)$`)
	tapInner  = regexp.MustCompile(`^\s+(\w+):\s*(.*)$`)
	tapInFile = regexp.MustCompile(`\(in (?:test )?file (.+?), line (\d+)`)
	filePlace = regexp.MustCompile(`^(.+?):(\d+)(?::\d+)?$`)
)

func eachLine(r io.Reader, visit func(line []byte)) error {
	br, long := bufio.NewReaderSize(r, 64<<10), []byte(nil)
	skipping := false
	for {
		part, err := br.ReadSlice('\n')
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			if skipping = skipping || len(long)+len(part) > maxReportLine; !skipping {
				long = append(long, part...)
			}
			continue
		case err != nil && !errors.Is(err, io.EOF):
			return err
		case !skipping && len(long) > 0:
			visit(bytes.TrimRight(append(long, part...), "\r\n"))
		case !skipping && len(part) > 0:
			visit(bytes.TrimRight(part, "\r\n"))
		}
		if long, skipping = long[:0], false; err != nil {
			return nil
		}
	}
}

func decodeLines(r io.Reader, m *room, format string) (*Report, error) {
	br := bufio.NewReaderSize(io.LimitReader(r, maxLog), sniffBytes)
	head, _ := br.Peek(sniffBytes)
	out := &Report{Framework: model.StackRust, Source: model.E2ESourceLibtest}
	if format == junit.FormatTAP {
		out.Source = model.E2ESourceTAP
		switch {
		case bytes.Contains(head, []byte("duration_ms:")):
			out.Framework = model.StackNode
		case bytes.Contains(head, []byte("(in test file ")), bytes.Contains(head, []byte(".bats")):
			out.Framework = model.StackBats
		default:
			out.Framework = model.StackTAP
		}
	}
	u, p, tests := newUnit(out, m), junit.NewLineParser(format), 0
	u.apart = format == junit.FormatLibtest
	take := func(events []junit.Event) {
		for _, e := range events {
			if e.Started || e.Container || e.Case.Name == "" {
				continue
			}
			tests++
			u.add(out.lineCase(e))
		}
	}
	failed, ended := false, false
	err := eachLine(br, func(line []byte) {
		if format == junit.FormatLibtest && bytes.Contains(line, []byte(`"suite"`)) {
			failed = failed || bytes.Contains(line, []byte(`"failed"`)) && !bytes.Contains(line, []byte(`"ok"`))
			ended = !bytes.Contains(line, []byte(`"started"`))
		}
		take(p.Feed(line))
	})
	if err != nil {
		return nil, err
	}
	if take(p.Flush()); tests == 0 {
		return nil, ErrNotAReport
	}
	switch {
	case failed:
		out.Status = model.E2EAttemptFailed
	case ended:
		out.Status = model.E2EAttemptPassed
	}
	u.finish()
	return out, nil
}

func (r *Report) lineCase(e junit.Event) unitCase {
	c := unitCase{status: model.E2EAttemptPassed, spec: e.Case.Suite, titles: []string{e.Case.Name}}
	if e.Case.DurationS > 0 {
		c.took = ptr(millis(e.Case.DurationS * 1000))
	}
	switch {
	case e.Case.Failing():
		c.status = model.E2EAttemptFailed
		if c.faults = faults(rawError{stack: e.Text}); r.Source == model.E2ESourceTAP {
			c.faults = faults(tapFault(e.Text))
		}
	case e.Case.Status == model.TestSkipped:
		c.status = model.E2EAttemptSkipped
	}
	if r.Source != model.E2ESourceTAP {
		return c
	}
	c.spec = ""
	if len(e.Above) > 0 && (r.Framework == model.StackTAP || looksLikeFile(e.Above[0])) {
		c.spec, e.Above = e.Above[0], e.Above[1:]
	}
	if c.titles = append(append([]string{}, e.Above...), e.Case.Name); len(c.titles) == 1 && c.spec == "" && scriptFile.MatchString(e.Case.Name) {
		c.spec = e.Case.Name
		if c.status == model.E2EAttemptFailed {
			c.titles = []string{noSuiteRan}
		}
	}
	return c
}

func tapFault(text string) rawError {
	fields := yamlFields(text)
	e := rawError{message: cmp.Or(fields["error"], fields["message"], fields["error.message"]), stack: fields["stack"]}
	if kind := fields["error.name"]; kind != "" && e.message != "" && !strings.HasPrefix(e.message, kind) {
		e.message = kind + ": " + e.message
	}
	if e.stack != "" {
		e.stack = "    at " + strings.Join(strings.Split(strings.TrimSpace(e.stack), "\n"), "\n    at ")
	}
	if m := filePlace.FindStringSubmatch(cmp.Or(fields["location"], fields["at"])); m != nil && !strings.Contains(m[1], "node_modules/") {
		e.file, e.line = m[1], leading(m[2])
	}
	if m := tapInFile.FindStringSubmatch(text); m != nil && e.message == "" {
		e.file, e.line = m[1], leading(m[2])
		_, rest, _ := strings.Cut(text, "\n")
		e.message = strings.TrimSpace(rest)
	}
	if e.message == "" {
		e.message, e.stack = firstLine(text), text
	}
	return e
}

func yamlFields(text string) map[string]string {
	out := map[string]string{}
	key, above, block := "", "", []string(nil)
	end := func() {
		if key != "" && block != nil {
			out[key] = strings.TrimRight(strings.Join(block, "\n"), "\n ")
		}
		key, block = "", nil
	}
	for l := range strings.Lines(text) {
		l = strings.TrimRight(l, "\n")
		m := tapKey.FindStringSubmatch(l)
		if m == nil {
			if block != nil {
				block = append(block, strings.TrimPrefix(l, "  "))
			} else if m = tapInner.FindStringSubmatch(l); m != nil && above != "" {
				out[above+"."+m[1]] = unquote(m[2])
			}
			continue
		}
		end()
		if above = ""; m[2] == "" {
			above = m[1]
		}
		switch m[2] {
		case "|", "|-", "|+", ">", ">-":
			key, block = m[1], []string{}
		default:
			out[m[1]] = unquote(m[2])
		}
	}
	end()
	return out
}

func unquote(s string) string {
	switch {
	case len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'':
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	case len(s) >= 2 && s[0] == '"':
		if text, err := strconv.Unquote(s); err == nil {
			return text
		}
	}
	return s
}
