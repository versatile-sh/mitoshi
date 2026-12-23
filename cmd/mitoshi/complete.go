package main

import (
	"context"
	"embed"
	"io"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/cli"
)

const completeWord = "__complete"

//go:embed completion
var scripts embed.FS

func completion(_ context.Context, args []string, stdout, stderr io.Writer) int {
	c := cli.New("completion", "bash | zsh | fish", "Prints the script that lets the TAB key finish the commands, the flags and their values in your shell.").
		Example("source <(mitoshi completion bash)", "in this shell; put the line into ~/.bashrc to have it in every one").
		Example("source <(mitoshi completion zsh)", "the same for ~/.zshrc, after its line with compinit").
		Example("mitoshi completion fish > ~/.config/fish/completions/mitoshi.fish", "fish has it at once")
	words, code, ok := c.Read(args, stdout, stderr)
	if !ok {
		return code
	}
	script, err := scripts.ReadFile("completion/mitoshi." + strings.Join(words, " "))
	if len(words) != 1 || err != nil {
		return c.Misuse(stderr, "say for which shell: bash, zsh or fish.")
	}
	_, _ = stdout.Write(script)
	return 0
}

func complete(ctx context.Context, typed []string, stdout io.Writer) int {
	if len(typed) == 2 && typed[0] == "help" {
		typed = typed[1:]
	}
	for _, g := range groups() {
		for _, c := range g.commands {
			switch {
			case len(typed) == 1:
				cli.Offer(stdout, typed[0], c.name, c.summary)
			case len(typed) > 1 && c.name == typed[0]:
				return c.run(ctx, append([]string{cli.Completing}, typed[1:]...), stdout, io.Discard)
			}
		}
	}
	if len(typed) == 1 {
		cli.Offer(stdout, typed[0], "help", "the commands, or the flags of one")
		cli.Offer(stdout, typed[0], "version", "the version of this program")
	}
	return 0
}
