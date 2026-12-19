package httpx

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// SSEWriter streams server-sent events to one HTTP response.
type SSEWriter struct {
	w  http.ResponseWriter
	rc *http.ResponseController
}

// NewSSE clears the write deadline, sets the event-stream headers and writes status 200.
func NewSSE(w http.ResponseWriter) *SSEWriter {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	return &SSEWriter{w: w, rc: rc}
}

// Send writes data as one JSON event, preceded by an id line when id is positive, and flushes it.
func (e *SSEWriter) Send(event string, id int, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if id > 0 {
		if _, err := fmt.Fprintf(e.w, "id: %d\n", id); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(e.w, "event: %s\ndata: %s\n\n", event, b); err != nil {
		return err
	}
	return e.rc.Flush()
}

// Ping writes an SSE comment as a keep-alive and flushes it.
func (e *SSEWriter) Ping() error {
	if _, err := fmt.Fprint(e.w, ": ping\n\n"); err != nil {
		return err
	}
	return e.rc.Flush()
}
