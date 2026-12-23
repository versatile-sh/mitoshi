// Package logs stores completed jobs' raw logs in the blob store and cuts the lines worth searching into an index.
package logs

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// Mode says which completed jobs have their log stored and indexed.
type Mode string

// Modes of platform.logs.index.
const (
	ModeFailed Mode = "failed"
	ModeAll    Mode = "all"
	ModeOff    Mode = "off"
)

// ParseMode reads a platform.logs.index value; empty selects ModeFailed.
func ParseMode(s string) (Mode, error) {
	switch m := Mode(s); m {
	case "":
		return ModeFailed, nil
	case ModeFailed, ModeAll, ModeOff:
		return m, nil
	}
	return "", fmt.Errorf("logs: index must be failed, all or off, got %q", s)
}

const (
	maxLineBytes    = 2048
	maxIndexedLines = 20000
)

// Line is one indexed line of a job log.
type Line struct {
	Seq   int
	T     time.Time
	Step  string
	Level string
	Text  string
}

// LevelOf classifies a log line as error, warn or info.
func LevelOf(text string) string {
	l := strings.ToLower(strings.TrimSpace(text))
	switch {
	case strings.HasPrefix(l, "##[error]"), strings.HasPrefix(l, "::error"), strings.HasPrefix(l, "error"),
		strings.HasPrefix(l, "fatal"), strings.HasPrefix(l, "panic:"), strings.HasPrefix(l, "--- fail"),
		strings.HasPrefix(l, "fail\t"), strings.HasPrefix(l, "fail "), strings.HasPrefix(l, "npm err!"):
		return model.LevelError
	case strings.HasPrefix(l, "##[warning]"), strings.HasPrefix(l, "::warning"), strings.HasPrefix(l, "warn"),
		strings.HasPrefix(l, "npm warn"):
		return model.LevelWarn
	}
	return model.LevelInfo
}

func cutTime(raw string) (time.Time, string) {
	i := strings.IndexByte(raw, ' ')
	if i < 20 || i > 34 || raw[i-1] != 'Z' {
		return time.Time{}, raw
	}
	t, err := time.Parse(time.RFC3339Nano, raw[:i])
	if err != nil {
		return time.Time{}, raw
	}
	return t, raw[i+1:]
}

// LineTime reads the RFC 3339 timestamp GitHub prefixes to a raw log line and returns fallback when there is none.
func LineTime(raw string, fallback time.Time) time.Time {
	if t, _ := cutTime(raw); !t.IsZero() {
		return t
	}
	return fallback
}

// Wants reports whether a completed job's log is stored under mode: failed jobs under ModeFailed, every completed job under ModeAll.
func (m Mode) Wants(j model.Job) bool {
	if j.Status != model.StatusCompleted {
		return false
	}
	switch m {
	case ModeAll:
		return true
	case ModeFailed:
		switch j.Conclusion {
		case model.ConclusionFailure, model.ConclusionTimedOut, model.ConclusionCancelled:
			return true
		}
	}
	return false
}

func clip(s string) string {
	if len(s) <= maxLineBytes {
		return s
	}
	s = s[:maxLineBytes]
	for !utf8.ValidString(s) && len(s) > 0 {
		s = s[:len(s)-1]
	}
	return s
}

func jobTime(run model.Run, job model.Job) time.Time {
	switch {
	case job.CompletedAt != nil:
		return job.CompletedAt.UTC()
	case job.StartedAt != nil:
		return job.StartedAt.UTC()
	case !job.CreatedAt.IsZero():
		return job.CreatedAt.UTC()
	}
	return run.CreatedAt.UTC()
}

type lineKey struct {
	step string
	text string
}

// Cut returns the lines of a job log to index: every step name with output and every error or warning line, plus the diagnosed failure blocks; under ModeAll every line, the error lines first when the cap is hit.
func Cut(run model.Run, job model.Job, jl model.JobLog, mode Mode) []Line {
	if mode == ModeOff {
		return nil
	}
	fallback := jobTime(run, job)
	var cands []Line
	seen := map[lineKey]bool{}
	add := func(step string, t time.Time, text string) {
		text = clip(strings.TrimSpace(text))
		if text == "" || strings.ContainsRune(text, 0) {
			return
		}
		k := lineKey{step, text}
		if mode != ModeAll && seen[k] {
			return
		}
		seen[k] = true
		cands = append(cands, Line{T: t.UTC(), Step: step, Level: LevelOf(text), Text: text})
	}
	for _, seg := range diag.Split(jl.Text, jl.SkippedLines, job.Steps) {
		if seg.Name != "" {
			add(seg.Name, fallback, seg.Name)
		}
		for i, raw := range seg.Raw {
			text := seg.Lines[i]
			if mode == ModeAll || LevelOf(text) != model.LevelInfo {
				add(seg.Name, LineTime(raw, fallback), text)
			}
		}
	}
	if mode == ModeAll {
		return finish(cands)
	}
	for _, f := range diag.Diagnose(diag.Input{Job: job, Log: jl}) {
		step := stepName(job, f.StepNumber)
		add(step, fallback, f.Title)
		for _, l := range f.Excerpt {
			add(step, fallback, l)
		}
	}
	return finish(cands)
}

func stepName(job model.Job, n int) string {
	for _, s := range job.Steps {
		if s.Number == n {
			return s.Name
		}
	}
	return ""
}

func finish(cands []Line) []Line {
	if len(cands) > maxIndexedLines {
		keep := make([]bool, len(cands))
		n := 0
		for i, l := range cands {
			if l.Level != model.LevelInfo && n < maxIndexedLines {
				keep[i] = true
				n++
			}
		}
		for i := len(cands) - 1; i >= 0 && n < maxIndexedLines; i-- {
			if !keep[i] {
				keep[i] = true
				n++
			}
		}
		out := make([]Line, 0, n)
		for i, l := range cands {
			if keep[i] {
				out = append(out, l)
			}
		}
		cands = out
	}
	for i := range cands {
		cands[i].Seq = i
	}
	return cands
}
