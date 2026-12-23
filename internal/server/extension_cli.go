package server

import (
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/extension"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxShown     = 20
	formatText   = "text"
	formatJSON   = "json"
	extensionAsk = "say what to do: new <kind> <name>, check <folder> or list."
)

var extensionFlags = map[string][]string{"new": {"program", "dir"}, "check": {"sample", "format"}, "list": {"dir", "config", "format"}}

// MainExtension runs mitoshi extension: it writes an extension to start from, checks one and says what it would do, or lists the ones of a folder.
func MainExtension(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	c := cli.New("extension", "new <kind> <name> | check <folder> | list",
		"Writes an extension to start from, checks one and says what it would do, or lists the ones that serve loads. The kinds are "+strings.Join(extension.Kinds, ", ")+".").
		Example("mitoshi extension new link coverage-report", "write one that puts a link on a page").
		Example("mitoshi extension check coverage-report", "find its mistakes and see what it would do")
	program := c.Bool("program", false, "new: write a program instead of data; for a detector or a test-reader")
	dir := c.String("dir", "", "new: the `folder` to write it in, else the one you are in; list: the folder to read, else the one of serve")
	sample := c.String("sample", "", "check: a report `file` for its test readers, else the files in its folder samples")
	file := c.String("config", "", "list: the configuration `file` that says where the extensions are")
	format := c.String("format", formatText, "check, list: text or json")
	words, code, ok := c.Read(args, stdout, stderr)
	if !ok {
		return code
	}
	if len(words) == 0 {
		return c.Misuse(stderr, extensionAsk)
	}
	verb, words := words[0], words[1:]
	allowed, known := extensionFlags[verb]
	if !known {
		return c.Misuse(stderr, fmt.Sprintf("there is no mitoshi extension %s; %s", verb, extensionAsk))
	}
	wrong := ""
	c.Visit(func(f *flag.Flag) {
		if !slices.Contains(allowed, f.Name) {
			wrong = f.Name
		}
	})
	want := map[string]int{"new": 2, "check": 1}[verb]
	switch {
	case wrong != "":
		return c.Misuse(stderr, fmt.Sprintf("mitoshi extension %s has no flag --%s.", verb, wrong))
	case len(words) != want:
		return c.Misuse(stderr, "it is mitoshi extension "+map[string]string{"new": "new <kind> <name>.", "check": "check <folder>.", "list": "list, without another word."}[verb])
	case *format != formatText && *format != formatJSON:
		return c.Misuse(stderr, fmt.Sprintf("--format is text or json, not %q.", *format))
	}
	a := extensionArgs{dir: *dir, sample: *sample, file: *file}
	if verb == "new" {
		t, err := extension.TemplateOf(words[0], words[1], *program)
		if err != nil {
			return c.Misuse(stderr, cli.Sentence(err))
		}
		a.template = t
	}
	x := extensionTool{out: stdout, asJSON: *format == formatJSON, getenv: os.Getenv}
	return x.run(ctx, stderr, verb, words, a)
}

type extensionArgs struct {
	template          extension.Template
	dir, sample, file string
}

func (x extensionTool) run(ctx context.Context, stderr io.Writer, verb string, words []string, a extensionArgs) int {
	var err error
	switch verb {
	case "new":
		err = x.create(a.template, words[1], a.dir)
	case "check":
		return x.check(ctx, words[0], a.sample)
	default:
		err = x.list(ctx, a.file, a.dir)
	}
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	return 0
}

type extensionTool struct {
	out    io.Writer
	asJSON bool
	getenv config.Env
}

func (x extensionTool) say(format string, args ...any) {
	_, _ = fmt.Fprintf(x.out, format+"\n", args...)
}

func (x extensionTool) write(v any) {
	enc := json.NewEncoder(x.out)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func (x extensionTool) create(t extension.Template, name, dir string) error {
	home, err := t.Write(cmp.Or(dir, "."), name)
	if err != nil {
		return err
	}
	x.say("Wrote %s:", home)
	for _, f := range t.Files {
		x.say("  %s", f.Name)
	}
	x.say("\nmitoshi extension check %s says what it would do.", home)
	served, err := x.served("")
	switch abs, _ := filepath.Abs(home); {
	case err != nil || served == "":
	case filepath.Dir(abs) == served:
		x.say("It is where mitoshi serve looks, so a running one takes it up at once.")
	default:
		x.say("Move it to %s, and a running mitoshi serve takes it up at once.", served)
	}
	return nil
}

func (x extensionTool) served(file string) (string, error) {
	c, err := config.Open(file, ".", x.getenv)
	if err != nil {
		return "", err
	}
	return c.ExtensionDir(x.getenv, false), nil
}

func (x extensionTool) list(ctx context.Context, file, dir string) error {
	if dir == "" {
		served, err := x.served(file)
		if err != nil {
			return err
		}
		if served == "" {
			return fmt.Errorf("the configuration loads no extensions; name a folder with --dir")
		}
		dir = served
	}
	list, err := extension.List(ctx, dir, extension.CheckOptions{Getenv: x.getenv})
	if err != nil {
		return err
	}
	if x.asJSON {
		x.write(map[string]any{"dir": dir, "extensions": list})
		return nil
	}
	if len(list) == 0 {
		x.say("There is no extension in %s.\nmitoshi extension new detector my-checks writes one to start from.", dir)
		return nil
	}
	x.say("%s", dir)
	for _, r := range list {
		x.say("")
		x.head(r)
		x.problems(r)
	}
	return nil
}

func (x extensionTool) head(r extension.Report) {
	title := shown(r.Name)
	if r.Version != "" {
		title += " " + shown(r.Version)
	}
	if len(r.Problems) > 0 {
		title += ", broken"
	}
	x.say("%s", title)
	if r.Description != "" {
		x.say("  %s", shown(r.Description))
	}
	for _, p := range r.Adds {
		line := p.Kind + " " + p.ID
		if p.Kind == p.ID {
			line = p.Kind
		}
		if p.Program {
			line += ", a program"
		}
		if p.Title != "" {
			line += ": " + shown(p.Title)
		}
		x.say("  %s", line)
	}
	if r.Digest != "" {
		x.say("  %s", r.Digest)
	}
}

func (x extensionTool) problems(r extension.Report) {
	for _, p := range r.Problems {
		x.say("  %s", shown(p.Error()))
	}
}

func (x extensionTool) check(ctx context.Context, dir, sample string) int {
	r := extension.Check(ctx, dir, extension.CheckOptions{Report: sample, Getenv: x.getenv, Run: true})
	code := 0
	if len(r.Problems) > 0 {
		code = 1
	}
	if x.asJSON {
		x.write(r)
		return code
	}
	x.head(r)
	if len(r.Findings) > 0 {
		x.say("\nIn a run that is made up it finds:")
		for _, f := range r.Findings {
			x.say("  %-8s %s", f.Severity, shown(f.Title))
			if f.Happened != "" {
				x.say("  %-8s %s", "", shown(f.Happened))
			}
		}
	}
	for _, s := range r.Results {
		x.results(s)
	}
	for _, m := range r.Messages {
		x.say("\nFor a %s, sink %s would send a %s to %s:", strings.ReplaceAll(m.Event, "_", " "), m.Sink, m.Method, m.To)
		for _, h := range m.Headers {
			x.say("  %s", shown(h))
		}
		for line := range strings.Lines(m.Body) {
			x.say("  %s", shown(line))
		}
	}
	if len(r.Links) > 0 {
		x.say("\nIts links lead to:")
		for _, l := range r.Links {
			x.say("  %s, on a %s: %s", l.Link, strings.ReplaceAll(l.On, "_", " "), shown(l.URL))
		}
	}
	for _, p := range r.Panels {
		x.say("\nPanel %s draws, on %s: %s.", p.Panel, strings.Join(p.On, " and "), p.Draws)
	}
	if len(r.Prices) > 0 {
		x.say("\nA minute costs:")
		for _, p := range r.Prices {
			x.say("  $%g on %s", p.Minute, shown(p.Runner))
		}
	}
	if len(r.Notes) > 0 {
		x.say("\nTo know:")
		for _, n := range r.Notes {
			x.say("  %s", shown(n))
		}
	}
	if code != 0 {
		x.say("\nWhat is wrong:")
		x.problems(r)
		return code
	}
	x.say("\nNothing is wrong with it.")
	return code
}

func (x extensionTool) results(s extension.SampleResults) {
	x.say("\nReader %s reads %s in %s:", s.Reader, plural(len(s.Cases), "result"), shown(s.File))
	for _, c := range s.Cases[:min(len(s.Cases), maxShown)] {
		name := c.Name
		if c.Suite != "" {
			name = c.Suite + " › " + name
		}
		line := fmt.Sprintf("  %-8s %s", c.Status, shown(name))
		if c.DurationS > 0 {
			line += fmt.Sprintf(", %.3g s", c.DurationS)
		}
		if c.Message != "" && c.Status != model.TestPassed {
			first, _, _ := strings.Cut(c.Message, "\n")
			line += ": " + shown(first)
		}
		x.say("%s", line)
	}
	if more := len(s.Cases) - maxShown; more > 0 {
		x.say("  and %d more", more)
	}
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

func shown(s string) string {
	return strings.TrimRightFunc(strings.Map(func(r rune) rune {
		switch {
		case r == '\t', r == '\n':
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, s), unicode.IsSpace)
}
