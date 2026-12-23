package httpx

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"time"
)

const (
	// StreamPatience is how long a stream waits for a reader that takes nothing.
	StreamPatience = 15 * time.Second

	streamPart = 32 << 10
)

// SSEWriter streams server-sent events to one HTTP response; a reader that takes nothing for StreamPatience ends it, and one that is slow does not.
type SSEWriter struct {
	w  http.ResponseWriter
	rc *http.ResponseController
}

// NewSSE sets the event-stream headers and writes status 200.
func NewSSE(w http.ResponseWriter) *SSEWriter {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	e := &SSEWriter{w: w, rc: http.NewResponseController(w)}
	e.rest()
	w.WriteHeader(http.StatusOK)
	return e
}

// Send writes data as one JSON event and flushes it, after an id line when id is positive and an event line when event is named.
func (e *SSEWriter) Send(event string, id int64, data any) error {
	body, err := json.Marshal(data)
	if err != nil {
		return err
	}
	var head []byte
	if id > 0 {
		head = append(strconv.AppendInt([]byte("id: "), id, 10), '\n')
	}
	if event != "" {
		head = append(head, "event: "+event+"\n"...)
	}
	return e.write(append(head, "data: "...), body, []byte("\n\n"))
}

// Comment writes a line that readers skip and flushes it: it keeps the connection of a quiet stream open.
func (e *SSEWriter) Comment(text string) error { return e.write([]byte(": " + text + "\n\n")) }

func (e *SSEWriter) write(parts ...[]byte) error {
	for _, whole := range parts {
		for part := range slices.Chunk(whole, streamPart) {
			e.hurry()
			if _, err := e.w.Write(part); err != nil {
				return err
			}
		}
	}
	e.hurry()
	if err := e.rc.Flush(); err != nil {
		return err
	}
	e.rest()
	return nil
}

func (e *SSEWriter) hurry() { _ = e.rc.SetWriteDeadline(time.Now().Add(StreamPatience)) }

func (e *SSEWriter) rest() { _ = e.rc.SetWriteDeadline(time.Time{}) }
