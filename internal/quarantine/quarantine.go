// Package quarantine writes the quarantined tests of a repository for a person, a script or a test runner, and reads such a list back.
package quarantine

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const (
	maxListBytes = 8 << 20
	maxListed    = 10_000
	maxText      = 512
)

// ErrFormat reports a name that is no format.
var ErrFormat = errors.New("unknown format")

type list struct {
	Quarantined []model.QuarantineEntry `json:"quarantined"`
}

// Formats lists the names Write takes: the ones for a person or a script first, then the ones for a test runner.
func Formats() []string {
	out := []string{"table", "json", "csv"}
	for _, r := range runners {
		out = append(out, r.name)
	}
	return out
}

// Write prints the entries as format. The forms for a runner have only the entries that hold at now and belong to its stack, or whose stack is not
// known; leftOut counts the ones among them that cannot be written safely.
func Write(w io.Writer, format string, entries []model.QuarantineEntry, now time.Time) (leftOut int, err error) {
	entries = append([]model.QuarantineEntry{}, entries...)
	for i := range entries {
		entries[i].Expired = !entries[i].Active(now)
	}
	switch format {
	case "table":
		return 0, writeTable(w, entries)
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return 0, enc.Encode(list{entries})
	case "csv":
		return 0, writeCSV(w, entries)
	}
	i := slices.IndexFunc(runners, func(r runner) bool { return r.name == format })
	if i < 0 {
		return 0, fmt.Errorf("%w %q, it is one of %s", ErrFormat, format, strings.Join(Formats(), ", "))
	}
	var names []string
	for _, e := range model.ActiveQuarantine(entries, now) {
		if e.Stack != "" && !slices.Contains(runners[i].stacks, e.Stack) {
			continue
		}
		if !oneLine(e.Suite) || !oneLine(e.Name) || !oneLine(e.File) {
			leftOut++
			continue
		}
		if n := runners[i].test(e); n != "" && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	text := runners[i].whole(names)
	if text != "" {
		_, err = io.WriteString(w, text+"\n")
	}
	return leftOut, err
}

// Read takes what Write prints as json, which is also the answer of GET /api/flaky/quarantine.
func Read(r io.Reader) ([]model.QuarantineEntry, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxListBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxListBytes {
		return nil, fmt.Errorf("the list is over %d MiB", maxListBytes>>20)
	}
	var got list
	if err := json.Unmarshal(raw, &got); err != nil {
		return nil, errors.New("the list is not the JSON that mitoshi tests quarantine list --format json prints")
	}
	if len(got.Quarantined) > maxListed {
		return nil, fmt.Errorf("the list has more than %d tests", maxListed)
	}
	for _, e := range got.Quarantined {
		if e.Name == "" || !short(e.Name) || !short(e.Suite) || !short(e.File) || !short(e.Reason) || !short(e.Actor) {
			return nil, errors.New("the list has a test without a name, or a text that is too long")
		}
	}
	return got.Quarantined, nil
}

func short(s string) bool { return utf8.ValidString(s) && utf8.RuneCountInString(s) <= maxText }

func breaksLine(r rune) bool {
	return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || r == utf8.RuneError
}

func oneLine(s string) bool { return !strings.ContainsFunc(s, breaksLine) }

func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if breaksLine(r) || unicode.Is(unicode.Bidi_Control, r) {
			return ' '
		}
		return r
	}, s)
}

func ends(e model.QuarantineEntry) string {
	switch {
	case e.Until == nil:
		return "lifted"
	case e.Expired:
		return "ended " + e.Until.UTC().Format(time.DateOnly)
	}
	return e.Until.UTC().Format(time.DateOnly)
}

func writeTable(w io.Writer, entries []model.QuarantineEntry) error {
	if len(entries) == 0 {
		_, err := io.WriteString(w, "No test is in quarantine.\n")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "TEST\tIN\tUNTIL\tBY\tWHY")
	for _, e := range entries {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", plain(e.Name), plain(e.Suite), ends(e), plain(e.Actor), plain(e.Reason))
	}
	return tw.Flush()
}

func writeCSV(w io.Writer, entries []model.QuarantineEntry) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"repo", "suite", "name", "file", "stack", "reason", "actor", "at", "until", "expired"})
	for _, e := range entries {
		until := ""
		if e.Until != nil {
			until = e.Until.UTC().Format(time.RFC3339)
		}
		line := []string{e.Repo, e.Suite, e.Name, e.File, e.Stack, e.Reason, e.Actor, e.At.UTC().Format(time.RFC3339), until, fmt.Sprint(e.Expired)}
		for i := range line {
			line[i] = httpx.CSVCell(line[i])
		}
		_ = cw.Write(line)
	}
	cw.Flush()
	return cw.Error()
}
