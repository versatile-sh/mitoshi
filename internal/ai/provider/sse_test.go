package provider

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestSSEReader(t *testing.T) {
	in := ": comment\r\nevent: a\r\ndata: one\r\ndata: two\r\n\r\ndata: [DONE]\n\n\n\nevent: tail\ndata: last"
	r := NewSSEReader(strings.NewReader(in))
	want := []SSEEvent{{"a", "one\ntwo"}, {"", "[DONE]"}, {"tail", "last"}}
	for i, w := range want {
		got, err := r.Next()
		if err != nil || got != w {
			t.Fatalf("event %d = %+v, %v; want %+v", i, got, err, w)
		}
	}
	if _, err := r.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("end err = %v, want EOF", err)
	}
}
