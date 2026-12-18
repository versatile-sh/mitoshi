package sampler

import (
	"bytes"
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

func jsonLine(s model.Sample) ([]byte, error) {
	var b bytes.Buffer
	err := json.NewEncoder(&b).Encode(&s)
	return b.Bytes(), err
}

type call struct {
	Method, Path string
	Body         []byte
}

type fakeSender struct {
	mu    sync.Mutex
	calls []call
	err   func(method, path string) error
	id    int64
}

func (f *fakeSender) Send(_ context.Context, method, path string, body, v any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, _ := json.Marshal(body)
	f.calls = append(f.calls, call{method, path, b})
	if f.err != nil {
		if err := f.err(method, path); err != nil {
			return err
		}
	}
	if v != nil {
		out, _ := json.Marshal(map[string]any{"id": f.id})
		return json.Unmarshal(out, v)
	}
	return nil
}

func (f *fakeSender) snapshot() []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]call(nil), f.calls...)
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *clock { return &clock{t: epoch} }

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func decodeInto(body string, v any) error {
	return json.Unmarshal([]byte(body), v)
}
