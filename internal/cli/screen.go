package cli

import (
	"io"
	"os"
	"strings"

	xterm "github.com/charmbracelet/x/term"
)

const (
	minWidth = 40
	maxWidth = 100
)

// Screen is where a command prints: Terminal is false for a file and a pipe, and Color is false when the reader does not want colors.
type Screen struct {
	Terminal bool
	Color    bool
	Width    int
}

// ScreenOf tells where w goes; a file and a pipe are 80 columns wide and without color.
func ScreenOf(w io.Writer, getenv func(string) string) Screen {
	f, ok := w.(*os.File)
	if !ok || !xterm.IsTerminal(f.Fd()) {
		return Screen{Width: helpWidth}
	}
	s := Screen{Terminal: true, Width: helpWidth, Color: getenv("NO_COLOR") == "" && !strings.EqualFold(getenv("TERM"), "dumb")}
	if width, _, err := xterm.GetSize(f.Fd()); err == nil && width > 0 {
		s.Width = min(max(width, minWidth), maxWidth)
	}
	return s
}
