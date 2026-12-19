package provider

import (
	"bufio"
	"io"
	"strings"
)

const sseLineCap = 4 << 20

// SSEEvent is one server-sent event.
type SSEEvent struct {
	Name string
	Data string
}

// SSEReader reads server-sent events from a stream.
type SSEReader struct {
	sc *bufio.Scanner
}


// NewSSEReader wraps r; a single line may be up to 4 MiB.
func NewSSEReader(r io.Reader) *SSEReader {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), sseLineCap)
	return &SSEReader{sc: sc}
}

// Next returns the next event, io.EOF at the end of the stream; a final event without a blank line is still returned.
func (r *SSEReader) Next() (SSEEvent, error) {
	var ev SSEEvent
	var data []string
	have := false
	total := 0
	for r.sc.Scan() {
		line := strings.TrimSuffix(r.sc.Text(), "\r")
		if line == "" {
			if have {
				ev.Data = strings.Join(data, "\n")
				return ev, nil
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "event":
			ev.Name = value
			have = true
		case "data":
			total += len(value) + 1
			if total > sseLineCap {
				return SSEEvent{}, bufio.ErrTooLong
			}
			data = append(data, value)
			have = true
		}
	}
	if err := r.sc.Err(); err != nil {
		return SSEEvent{}, err
	}
	if have {
		ev.Data = strings.Join(data, "\n")
		return ev, nil
	}
	return SSEEvent{}, io.EOF
}
