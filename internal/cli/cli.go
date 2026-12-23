// Package cli gives every command of mitoshi the same help and the same answer to a mistake.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	helpWidth  = 80
	textColumn = 26
	maxTypos   = 2
)

var (
	unread     = regexp.MustCompile(`^invalid (?:boolean )?value (".*") for (?:flag )?-([^ :]+): parse error$`)
	settings   = regexp.MustCompile(`\.(ya?ml|json)$`)
	repository = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)
	address    = regexp.MustCompile(`^https?://|^[\w-]+(\.[\w-]+)+(:\d+)?/?$|^localhost:\d+/?$`)
	here       = regexp.MustCompile(`^(localhost|127(\.\d+){3}|\[::1\])(:\d+)?/?$`)
	switches   = map[string]string{"true": "true", "yes": "true", "on": "true", "false": "false", "no": "false", "off": "false"}
)

// Command is the flags and the help of one command.
type Command struct {
	*flag.FlagSet
	words, about string
	examples     [][2]string
	first        []string
	leading      bool
	stray        func(word string) string
}

// New returns the command name: words shows its arguments beside the flags, and about says in one sentence what it does.
func New(name, words, about string) *Command {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	return &Command{FlagSet: fs, words: words, about: about}
}

// Example puts a command as people type it at the top of the help, and what it does.
func (c *Command) Example(command, does string) *Command {
	c.examples = append(c.examples, [2]string{command, does})
	return c
}

// First puts these flags before all others in the help.
func (c *Command) First(names ...string) *Command {
	c.first = names
	return c
}

// Leading ends the flags at the first word, for a command whose words are another program and its flags.
func (c *Command) Leading() *Command {
	c.leading = true
	return c
}

// Stray sets what a command that takes no words answers to one; "" leaves the answer to the flags of the command.
func (c *Command) Stray(answer func(word string) string) *Command {
	c.stray = answer
	return c
}

// Read parses args and returns the words that are not flags. When ok is false the command ends with code: somebody asked for the help, or the call is wrong.
func (c *Command) Read(args []string, stdout, stderr io.Writer) (words []string, code int, ok bool) {
	if len(args) > 0 && args[0] == Completing {
		c.complete(stdout, args[1:])
		return nil, 0, false
	}
	for {
		if err := c.Parse(args); errors.Is(err, flag.ErrHelp) {
			c.help(stdout)
			return nil, 0, false
		} else if err != nil {
			return nil, c.Misuse(stderr, c.explain(err)), false
		}
		if c.leading || c.NArg() == 0 {
			break
		}
		if at := len(args) - c.NArg(); at > 0 {
			if wrong := c.apart(args[at-1], args[at]); wrong != "" {
				return nil, c.Misuse(stderr, wrong), false
			}
		}
		words = append(words, c.Arg(0))
		args = c.Args()[1:]
	}
	own := strings.Fields(c.Name())[1:]
	if n := len(own); c.words == "" && len(words) > n && slices.Equal(words[:n], own) {
		return nil, c.Misuse(stderr, c.misplaced(words[n])), false
	}
	return append(words, c.Args()...), 0, true
}

func (c *Command) apart(before, word string) string {
	f := c.Lookup(strings.TrimLeft(before, "-"))
	want, known := switches[strings.ToLower(word)]
	if f == nil || !known || before[0] != '-' {
		return ""
	}
	if b, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !b.IsBoolFlag() {
		return ""
	}
	return fmt.Sprintf("the value of --%s goes behind an equals sign: --%[1]s=%s", f.Name, want)
}

func (c *Command) misplaced(word string) string {
	if c.stray != nil {
		if answer := c.stray(word); answer != "" {
			return answer
		}
	}
	for _, fit := range []struct {
		flag  string
		looks *regexp.Regexp
	}{{"config", settings}, {"repo", repository}, {"server", address}} {
		if c.Lookup(fit.flag) == nil || !fit.looks.MatchString(word) {
			continue
		}
		if fit.flag == "server" {
			word = Address(word)
		}
		return fmt.Sprintf("write the flag in front of it: --%s %s", fit.flag, word)
	}
	return fmt.Sprintf("it takes only flags, and %q is none.", word)
}

// Address returns the address of a server with its scheme: http on this machine, else https.
func Address(word string) string {
	switch {
	case strings.Contains(word, "://"):
		return word
	case here.MatchString(word):
		return "http://" + word
	}
	return "https://" + word
}

// Missing says which of flags a call leaves out, and "" when it has them all; "a|b" asks for one of the two.
func (c *Command) Missing(flags ...string) string {
	var asks []string
	last := " and "
	for _, ask := range flags {
		var forms []string
		given := false
		for name := range strings.SplitSeq(ask, "|") {
			value := c.Lookup(name).Value.String()
			given = given || value != "" && value != "false"
			forms = append(forms, c.form(name))
		}
		if given {
			continue
		}
		if len(forms) > 1 {
			last = ", and "
		}
		asks = append(asks, strings.Join(forms, " or "))
	}
	if n := len(asks); n > 1 {
		asks = []string{strings.Join(asks[:n-1], ", ") + last + asks[n-1]}
	}
	if len(asks) == 0 {
		return ""
	}
	return "it needs " + asks[0] + "."
}

func (c *Command) form(name string) string {
	value, _ := describe(c.Lookup(name))
	if value == "" {
		return "--" + name
	}
	return "--" + name + " <" + value + ">"
}

// Misuse says what is wrong with the arguments and where the help is, and returns the exit code of a usage error.
func (c *Command) Misuse(stderr io.Writer, problem string) int {
	_, _ = fmt.Fprintf(stderr, "mitoshi %s: %s\nRun mitoshi %s --help to see how to use it.\n", c.Name(), problem, c.Name())
	return 2
}

func (c *Command) explain(err error) string {
	text := err.Error()
	if name, ok := strings.CutPrefix(text, "flag provided but not defined: -"); ok {
		var known []string
		c.VisitAll(func(f *flag.Flag) { known = append(known, f.Name) })
		if near := Closest(name, known); near != "" {
			return fmt.Sprintf("there is no flag --%s. Did you mean --%s?", name, near)
		}
		return fmt.Sprintf("there is no flag --%s.", name)
	}
	if name, ok := strings.CutPrefix(text, "flag needs an argument: -"); ok {
		return "a value is missing: " + c.form(name)
	}
	if m := unread.FindStringSubmatch(text); m != nil {
		return fmt.Sprintf("--%s takes %s, not %s.", m[2], takes(c.Lookup(m[2])), m[1])
	}
	return strings.NewReplacer("for flag -", "for --", "for -", "for --").Replace(text) + "."
}

func takes(f *flag.Flag) string {
	if value, ok := f.Value.(flag.Getter); ok {
		switch value.Get().(type) {
		case bool:
			return "true or false"
		case time.Duration:
			return "a time such as 15s, 10m or 2h"
		case float64:
			return "a number such as 0.5"
		}
	}
	return "a whole number"
}

func (c *Command) help(w io.Writer) {
	var first, others []*flag.Flag
	c.VisitAll(func(f *flag.Flag) {
		if !slices.Contains(c.first, f.Name) {
			others = append(others, f)
		}
	})
	for _, name := range c.first {
		first = append(first, c.Lookup(name))
	}
	usage := []string{"mitoshi", c.Name(), c.words}
	if len(first)+len(others) > 0 {
		usage = append(usage, "[flags]")
	}
	if c.leading {
		slices.Reverse(usage[2:])
	}
	_, _ = fmt.Fprintf(w, "usage: %s\n\n", strings.Join(strings.Fields(strings.Join(usage, " ")), " "))
	flow(w, "", 0, c.about)
	if len(c.examples) > 0 {
		_, _ = fmt.Fprint(w, "\nExamples:\n")
	}
	for _, e := range c.examples {
		Entry(w, e[0], e[1])
	}
	for i, group := range [][]*flag.Flag{first, others} {
		if len(group) == 0 {
			continue
		}
		title := "Flags"
		if i == 1 && len(first) > 0 {
			title = "Other flags"
		}
		_, _ = fmt.Fprintf(w, "\n%s:\n", title)
		for _, f := range group {
			value, text := describe(f)
			if d := f.DefValue; !slices.Contains([]string{"", "0", "0s", "false"}, d) {
				text += " (default " + d + ")"
			}
			Entry(w, strings.TrimSpace("--"+f.Name+" "+value), text)
		}
	}
}

// Entry writes one line of a list, a name and its text, and puts the rest of a long text under the text.
func Entry(w io.Writer, name, text string) {
	line := "  " + name
	if utf8.RuneCountInString(line) > textColumn-2 {
		_, _ = fmt.Fprintln(w, line)
		line = ""
	}
	flow(w, line, textColumn, text)
}

func flow(w io.Writer, line string, column int, text string) {
	start := true
	for _, word := range strings.Fields(text) {
		n := utf8.RuneCountInString(line)
		switch {
		case start:
			line += strings.Repeat(" ", column-n) + word
		case n+1+utf8.RuneCountInString(word) > helpWidth:
			_, _ = fmt.Fprintln(w, line)
			line = strings.Repeat(" ", column) + word
		default:
			line += " " + word
		}
		start = false
	}
	_, _ = fmt.Fprintln(w, line)
}

// Sentence returns the text of err with a period behind it, unless it ends with a question.
func Sentence(err error) string {
	if text := err.Error(); !strings.HasSuffix(text, "?") {
		return text + "."
	}
	return err.Error()
}

// Choice is the error for a value that a flag or an argument does not take; known are the values it takes.
func Choice(name, got string, known []string) error {
	last := len(known) - 1
	text := fmt.Sprintf("%s takes %s or %s, not %q", name, strings.Join(known[:last], ", "), known[last], got)
	if near := Closest(strings.ToLower(got), known); near != "" {
		text += "; did you mean " + near + "?"
	}
	return errors.New(text)
}

// Closest returns the known name that somebody most likely meant with word, or "" when none is near.
func Closest(word string, known []string) string {
	best, near := "", min(maxTypos, len(word)/2)+1
	for _, name := range known {
		if d := distance(word, name); d < near {
			best, near = name, d
		}
	}
	return best
}

func distance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		diagonal := row[0]
		row[0] = i + 1
		for j := range len(b) {
			cost := diagonal
			if a[i] != b[j] {
				cost++
			}
			diagonal = row[j+1]
			row[j+1] = min(cost, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}
