package junit

import (
	"bufio"
	"bytes"
	"errors"
	"io"
)

// Event is one thing a line parser saw: a test starting, or a finished test.
// Top marks a test at the first level; Container a finished test that only groups subtests and is no case; Planned adds to the expected test count.
type Event struct {
	Result
	Started   bool
	Top       bool
	Container bool
	Planned   int
}

// LineParser reads a line oriented report one line at a time, so a tail can follow a file that is still written.
// Flush returns the test still waiting for its diagnostic lines; what either returns is valid until the next call.
type LineParser interface {
	Feed(line []byte) []Event
	Flush() []Event
}

// NewLineParser returns the parser of a line oriented format, or nil for any other.
func NewLineParser(format string) LineParser {
	switch format {
	case FormatTAP:
		return newTAP()
	case FormatLibtest:
		return &libtest{}
	}
	return nil
}

func parseLines(r io.Reader, p LineParser) ([]Result, error) {
	lr := &io.LimitedReader{R: r, N: maxReportBytes + 1}
	sc := bufio.NewScanner(lr)
	sc.Buffer(make([]byte, 0, 64<<10), maxLine)
	col := newCollector()
	take := func(evs []Event) error {
		for _, e := range evs {
			if e.Started || e.Container || e.Case.Name == "" {
				continue
			}
			if err := col.add(Result{Case: e.Case, Output: e.Output}); err != nil {
				return err
			}
		}
		return nil
	}
	for sc.Scan() {
		if err := take(p.Feed(bytes.TrimRight(sc.Bytes(), "\r"))); err != nil {
			return nil, err
		}
	}
	if err := sc.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return nil, ErrTooLarge
		}
		return nil, err
	}
	if lr.N <= 0 {
		return nil, ErrTooLarge
	}
	if err := take(p.Flush()); err != nil {
		return nil, err
	}
	return col.results(), nil
}
