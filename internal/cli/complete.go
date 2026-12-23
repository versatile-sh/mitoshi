package cli

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Completing is the first argument that makes Read list what can come next, for the TAB key of a shell, and run nothing.
// The words typed so far follow it; the last one is the word being typed and may be empty.
const Completing = "--completing"

// Offer writes name and its text for the shell when somebody who typed word can mean it.
func Offer(w io.Writer, word, name, text string) {
	if strings.HasPrefix(name, word) {
		_, _ = fmt.Fprintf(w, "%s\t%s\n", name, text)
	}
}

func (c *Command) complete(w io.Writer, typed []string) {
	if len(typed) == 0 {
		return
	}
	last := len(typed) - 1
	word, words, open := typed[last], []string{}, (*flag.Flag)(nil)
	for _, t := range typed[:last] {
		switch name, _, given := strings.Cut(strings.TrimLeft(t, "-"), "="); {
		case open != nil && t == "=":
		case open != nil:
			open = nil
		case strings.HasPrefix(t, "-"):
			if f := c.Lookup(name); f != nil && !given && !isSwitch(f) {
				open = f
			}
		default:
			words = append(words, t)
		}
	}
	switch {
	case open != nil:
		if value, _ := describe(open); strings.Contains(value, "|") {
			for one := range strings.SplitSeq(value, "|") {
				Offer(w, strings.TrimPrefix(word, "="), one, "")
			}
		}
	case strings.HasPrefix(word, "-"):
		c.VisitAll(func(f *flag.Flag) {
			_, text := describe(f)
			Offer(w, "--"+strings.TrimLeft(word, "-"), "--"+f.Name, text)
		})
	default:
		for _, next := range c.next(words) {
			Offer(w, word, next, "")
		}
	}
}

func (c *Command) next(words []string) []string {
	var out []string
	_, own, _ := strings.Cut(c.Name(), " ")
	for way := range strings.SplitSeq(own+" "+c.words, " | ") {
		all, n := strings.Fields(way), len(words)
		if n < len(all) && slices.Equal(all[:n], words) && !strings.ContainsAny(all[n], "<[/") {
			out = append(out, all[n])
		}
	}
	return out
}

func isSwitch(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

func describe(f *flag.Flag) (value, text string) {
	value, text = flag.UnquoteUsage(f)
	if strings.HasPrefix(f.Usage, "`") {
		text = strings.TrimPrefix(text, value+": ")
	}
	return value, text
}
