package extension

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/junit"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/program"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	maxReport       = 16 << 20
	maxResults      = 20_000
	maxResultOutput = 4 << 20
	maxResultLine   = 64 << 10
	maxResultText   = 512
	maxMessage      = 2000
	maxSeconds      = 7 * 24 * 3600
	readerBudget    = 10 * time.Second

	reportNameEnv = "MITOSHI_REPORT_NAME"
	between       = " › "
)

type outcome struct {
	status model.TestStatus
	flaky  bool
}

var outcomes = map[string]outcome{
	"passed": {status: model.TestPassed}, "failed": {status: model.TestFailed}, "error": {status: model.TestError},
	"skipped": {status: model.TestSkipped}, "flaky": {status: model.TestPassed, flaky: true},
}

type condition struct {
	at    route
	words []string
}

type mapping struct {
	format string
	tests  route
	where  []condition
	fields map[string]route
	from   route
	words  map[string]outcome
}

func newMapping(r config.ManifestReader) (*mapping, error) {
	m := &mapping{format: r.Format, fields: map[string]route{}, words: map[string]outcome{}}
	var err error
	if m.tests, err = parseRoute(r.Tests); err != nil {
		return nil, fmt.Errorf("tests: %w", err)
	}
	if m.from, err = parseRoute(r.From); err != nil {
		return nil, fmt.Errorf("status.from: %w", err)
	}
	for _, key := range slices.Sorted(maps.Keys(r.Fields)) {
		if m.fields[key], err = parseRoute(r.Fields[key]); err != nil {
			return nil, fmt.Errorf("fields.%s: %w", key, err)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(r.Where)) {
		at, err := parseRoute(key)
		if err != nil {
			return nil, fmt.Errorf("where: %w", err)
		}
		m.where = append(m.where, condition{at, r.Where[key]})
	}
	for _, key := range slices.Sorted(maps.Keys(r.Words)) {
		for _, w := range r.Words[key] {
			w = strings.ToLower(strings.TrimSpace(w))
			if _, ok := m.words[w]; ok {
				return nil, fmt.Errorf("status: the word %q is listed twice", w)
			}
			m.words[w] = outcomes[key]
		}
	}
	return m, nil
}

// Notes says what a reader left out of a report: results without a name, and results whose status word it does not know.
type Notes struct {
	Nameless int      `json:"nameless,omitempty"`
	Unknown  int      `json:"unknown,omitempty"`
	Words    []string `json:"words,omitempty"`
	Noise    int      `json:"noise,omitempty"`
}

func (n *Notes) word(w string) {
	n.Unknown++
	if w = textx.Clip(w, 60); len(n.Words) < 5 && !slices.Contains(n.Words, w) {
		n.Words = append(n.Words, w)
	}
}

func (m *mapping) read(content []byte) ([]model.TestCase, Notes, error) {
	content = bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))
	s, out, notes := &search{tree: newTree()}, []model.TestCase{}, Notes{}
	var err error
	switch m.format {
	case "xml":
		if err = s.xml(bytes.NewReader(content)); err == nil {
			out, err = m.results(s, out, &notes)
		}
	case "json":
		if err = s.json(decoder(content)); err == nil {
			out, err = m.results(s, out, &notes)
		}
	default:
		lines := 0
		err = eachLine(content, func(line []byte) error {
			s.reset()
			switch err := s.json(decoder(line)); {
			case errors.Is(err, errReportSize):
				return err
			case err != nil:
				notes.Noise++
				return nil
			}
			lines++
			var err error
			out, err = m.results(s, out, &notes)
			return err
		})
		if err == nil && lines == 0 {
			err = errors.New("no line of the report is JSON")
		}
	}
	if err != nil {
		return nil, notes, readable(m.format, err)
	}
	return junit.Merge(out), notes, nil
}

func (m *mapping) results(s *search, out []model.TestCase, notes *Notes) ([]model.TestCase, error) {
	var tests []int32
	take := func(at int32, _ string) bool {
		tests = append(tests, at)
		return true
	}
	if m.format == "xml" {
		s.find(rootNode, m.tests, take)
	} else {
		s.each(rootNode, m.tests, take)
	}
	slices.Sort(tests)
	for _, at := range slices.Compact(tests) {
		c, ok := m.result(s, at, notes)
		if ok && len(out) == maxResults {
			return nil, errReportSize
		}
		if ok {
			out = append(out, c)
		}
	}
	if s.over {
		return nil, errReportSize
	}
	return out, nil
}

func decoder(b []byte) *jsontext.Decoder {
	return jsontext.NewDecoder(bytes.NewReader(b), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
}

func readable(format string, err error) error {
	var bad *jsontext.SyntacticError
	switch {
	case errors.Is(err, errReportSize):
		return err
	case errors.As(err, &bad):
		return fmt.Errorf("the report is not valid JSON at byte %d", bad.ByteOffset)
	}
	if format == "xml" {
		return errors.New("the report is not valid XML: " + textx.Clip(err.Error(), 200))
	}
	return errors.New(textx.Clip(err.Error(), 200))
}

func (m *mapping) result(s *search, at int32, notes *Notes) (model.TestCase, bool) {
	for _, c := range m.where {
		if s.find(at, c.at, func(_ int32, text string) bool {
			return !slices.ContainsFunc(c.words, func(w string) bool { return strings.EqualFold(w, strings.TrimSpace(text)) })
		}) {
			return model.TestCase{}, false
		}
	}
	name := m.text(s, at, "name", between, maxResultText)
	if name == "" {
		notes.Nameless++
		return model.TestCase{}, false
	}
	o, word, ok := m.outcome(s, at)
	if !ok {
		notes.word(word)
		return model.TestCase{}, false
	}
	c := model.TestCase{
		Name: name, Suite: m.text(s, at, "suite", between, maxResultText), File: m.text(s, at, "file", "", maxResultText), Project: m.text(s, at, "project", "", maxResultText),
		Status: o.status, Flaky: o.flaky,
	}
	for key, scale := range map[string]float64{"duration_s": 1, "duration_ms": 1e-3, "duration_ns": 1e-9} {
		if _, ok := m.fields[key]; ok {
			c.DurationS = seconds(m.text(s, at, key, "", 40), scale)
		}
	}
	if c.Failing() {
		c.Message = m.text(s, at, "message", "\n", maxMessage)
	}
	return c, true
}

func (m *mapping) outcome(s *search, at int32) (o outcome, word string, ok bool) {
	seen := false
	s.find(at, m.from, func(_ int32, text string) bool {
		text = strings.ToLower(strings.TrimSpace(text))
		if !seen {
			word, seen = text, true
		}
		o, ok = m.words[text]
		return !ok
	})
	if !seen {
		o, ok = m.words[""]
	}
	return o, word, ok
}

func (m *mapping) text(s *search, at int32, key, join string, limit int) string {
	p, ok := m.fields[key]
	if !ok {
		return ""
	}
	var b strings.Builder
	s.find(at, p, func(_ int32, text string) bool {
		if text = strings.TrimSpace(text); text == "" {
			return true
		}
		if b.Len() > 0 {
			b.WriteString(join)
		}
		b.WriteString(text)
		return join != "" && b.Len() < limit
	})
	return clean(b.String(), limit)
}

func clean(s string, limit int) string {
	return strings.Clone(strings.TrimSpace(textx.Clip(strings.ToValidUTF8(s, ""), limit)))
}

func seconds(text string, scale float64) float64 {
	text = strings.TrimSpace(text)
	v, err := strconv.ParseFloat(text, 64)
	if v *= scale; err != nil {
		d, derr := time.ParseDuration(strings.ReplaceAll(text, " ", ""))
		if derr != nil {
			return 0
		}
		v = d.Seconds()
	}
	if math.IsNaN(v) || v < 0 || v > maxSeconds {
		return 0
	}
	return v
}

type resultLine struct {
	Name      string  `json:"name"`
	Suite     string  `json:"suite"`
	File      string  `json:"file"`
	Project   string  `json:"project"`
	Status    string  `json:"status"`
	DurationS float64 `json:"duration_s"`
	Message   string  `json:"message"`
}

type readerProgram struct {
	home *copied
	path string
	args []string
	env  []string
}

func (p *readerProgram) read(ctx context.Context, name string, content []byte) ([]model.TestCase, error) {
	dir, done, ok := p.home.use()
	if !ok {
		return nil, errGone
	}
	defer done()
	env := append(slices.Clone(p.env), reportNameEnv+"="+strings.ReplaceAll(name, "\x00", ""))
	out, err := program.Run(ctx, program.Spec{Path: inside(dir, p.path), Args: p.args, Dir: dir, Env: env, Timeout: readerBudget, MaxOutput: maxResultOutput}, bytes.NewReader(content))
	if err != nil {
		return nil, err
	}
	return resultLines(out)
}

func resultLines(out []byte) ([]model.TestCase, error) {
	var cases []model.TestCase
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 4096), maxResultLine)
	n := 0
	for sc.Scan() {
		n++
		if len(bytes.TrimSpace(sc.Bytes())) == 0 {
			continue
		}
		var l resultLine
		if err := json.Unmarshal(sc.Bytes(), &l, json.RejectUnknownMembers(true), jsontext.AllowInvalidUTF8(true)); err != nil {
			return nil, fmt.Errorf("line %d of what it printed is not a result", n)
		}
		o, ok := outcomes[l.Status]
		switch {
		case strings.TrimSpace(l.Name) == "":
			return nil, fmt.Errorf("line %d of what it printed has no name", n)
		case !ok:
			return nil, fmt.Errorf("line %d of what it printed has the status %q, which must be passed, failed, error, skipped or flaky", n, textx.Clip(l.Status, 40))
		case len(cases) == maxResults:
			return nil, fmt.Errorf("it printed more than %d results", maxResults)
		}
		c := model.TestCase{
			Name: clean(l.Name, maxResultText), Suite: clean(l.Suite, maxResultText), File: clean(l.File, maxResultText), Project: clean(l.Project, maxResultText),
			Status: o.status, Flaky: o.flaky, DurationS: seconds(strconv.FormatFloat(l.DurationS, 'g', -1, 64), 1),
		}
		if c.Failing() {
			c.Message = clean(l.Message, maxMessage)
		}
		cases = append(cases, c)
	}
	if sc.Err() != nil {
		return nil, fmt.Errorf("line %d of what it printed is longer than %d KiB", n+1, maxResultLine>>10)
	}
	return junit.Merge(cases), nil
}

func matches(patterns []string, name string) bool {
	name = strings.ToLower(name)
	return slices.ContainsFunc(patterns, func(p string) bool {
		p = strings.ToLower(p)
		if strings.Contains(p, "/") {
			ok, _ := path.Match(p, name)
			return ok
		}
		ok, _ := path.Match(p, path.Base(name))
		return ok
	})
}

func checkPatterns(key string, patterns []string) error {
	for _, p := range patterns {
		if _, err := path.Match(p, "x"); err != nil || p == "" || len(p) > maxRoute {
			return fmt.Errorf("%s: %q is not a pattern such as *-results.json", key, p)
		}
	}
	return nil
}
