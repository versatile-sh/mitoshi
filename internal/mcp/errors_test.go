package mcp

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestPublicMessageHidesBackendDetail(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"validation": {badArgs("limit must be between 1 and %d", 5), "limit must be between 1 and 5"},
		"wrapped":    {fmt.Errorf("url_a: %w", badArgs("bad")), "bad"},
		"choices":    {fmt.Errorf("url_a: %w", Choices("no such job", []string{"a"})), "no such job"},
		"github":     {fmt.Errorf("run: %w", github.Explain(&github.APIError{Status: 410, Message: "Gone"})), "GitHub has deleted it (Gone). It keeps logs and artifacts for a limited time."},
		"internal":   {errors.New("pq: password authentication failed for user x"), "the backend could not complete the request"},
		"deadline":   {context.DeadlineExceeded, "the request timed out"},
		"log gone":   {model.ErrLogGone, model.ErrLogGone.Error()},
	} {
		if got := publicMessage("t", tc.err); got != tc.want {
			t.Errorf("%s: got %q want %q", name, got, tc.want)
		}
	}
}

func TestReadLineSkipsOversizedMessage(t *testing.T) {
	t.Parallel()
	in := strings.Repeat("x", maxLineBytes+10) + "\n{\"ok\":1}\n"
	r := bufio.NewReaderSize(strings.NewReader(in), 64<<10)
	if _, err := readLine(r); !errors.Is(err, errLineTooLong) {
		t.Fatalf("oversized line: err = %v", err)
	}
	line, _ := readLine(r)
	if string(line) != `{"ok":1}` {
		t.Errorf("next line = %q", line)
	}
}

func TestTrackerCloseTwiceAndRuneSafeClip(t *testing.T) {
	t.Parallel()
	tr := newTracker(time.Now, nopReporter{})
	tr.initialized(strings.Repeat("é", maxFieldLen), "1", "p")
	if !utf8.ValidString(tr.snapshot().ClientName) {
		t.Errorf("client name cut mid-rune")
	}
	tr.close()
	tr.close()
}

type nopReporter struct{}

func (nopReporter) Report(context.Context, Session) {}
