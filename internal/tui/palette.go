package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const (
	colInk    = "#0e1116"
	colPaper  = "#f5f5f2"
	colAccent = "#c6f432"
	colDim    = "#7d8696"
	colFaint  = "#4a5262"
	colRed    = "#ff6b6b"
	colAmber  = "#f5b942"
	colGreen  = "#5ad17a"
	colBlue   = "#6cb6ff"
	colViolet = "#b38cff"
	colTeal   = "#4fd1c5"
	colPink   = "#f08fc0"
)

var kindColors = map[string]string{
	"setup":    colDim,
	"checkout": colFaint,
	"cache":    colViolet,
	"install":  colBlue,
	"build":    colAmber,
	"test":     colGreen,
	"lint":     colTeal,
	"upload":   colPink,
	"other":    colDim,
}

var severityColors = map[string]string{
	"critical": colRed,
	"high":     colRed,
	"medium":   colAmber,
	"low":      colBlue,
	"info":     colDim,
}

var failureColors = map[string]string{
	"test":       colRed,
	"lint":       colTeal,
	"build":      colAmber,
	"timeout":    colAmber,
	"infra":      colViolet,
	"dependency": colBlue,
	"permission": colPink,
}

type theme struct{ color bool }

func newTheme(getenv func(string) string) theme {
	if getenv("NO_COLOR") != "" || strings.EqualFold(getenv("TERM"), "dumb") {
		return theme{}
	}
	return theme{color: true}
}

func (t theme) fg(hex, s string) string {
	if !t.color || s == "" {
		return s
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Render(s)
}

func (t theme) bold(s string) string {
	if !t.color || s == "" {
		return s
	}
	return lipgloss.NewStyle().Bold(true).Render(s)
}

func (t theme) accent(s string) string { return t.bold(t.fg(colAccent, s)) }

func (t theme) dim(s string) string { return t.fg(colDim, s) }

func (t theme) selected(s string) string {
	if !t.color || s == "" {
		return s
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(colInk)).Background(lipgloss.Color(colAccent)).Render(s)
}

func (t theme) paper(s string) string { return t.fg(colPaper, s) }

func kindColor(kind string) string {
	if c, ok := kindColors[kind]; ok {
		return c
	}
	return colDim
}

func severityColor(sev string) string {
	if c, ok := severityColors[sev]; ok {
		return c
	}
	return colDim
}

func failureColor(kind string) string {
	if c, ok := failureColors[kind]; ok {
		return c
	}
	return colDim
}

func brand(t theme) string { return t.accent("▌mitoshi") }
