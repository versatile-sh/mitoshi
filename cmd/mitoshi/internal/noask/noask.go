// Package noask keeps the terminal library from asking the terminal for its colours at the start of a command that draws nothing.
// A terminal that gives no answer would hold each of them for five seconds. It imports only os, so that Go starts it first.
package noask

import "os"

const name = "TERM"

var restore = quiet(os.Args)

// Over gives the terminal its name back: main calls it before anything else.
func Over() { restore() }

func quiet(args []string) func() {
	term, set := os.LookupEnv(name)
	if !set || len(args) > 1 && args[1] == "tui" {
		return func() {}
	}
	_ = os.Setenv(name, "dumb")
	return func() { _ = os.Setenv(name, term) }
}
