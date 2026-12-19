package textx

import (
	"testing"
	"unicode/utf8"
)

func TestClipKeepsValidUTF8(t *testing.T) {
	t.Parallel()
	for n := 0; n <= 8; n++ {
		got := Clip("aé€😀b", n)
		if !utf8.ValidString(got) || len(got) > n {
			t.Errorf("Clip(n=%d) = %q", n, got)
		}
	}
	if got := Clip("abc", 10); got != "abc" {
		t.Errorf("short string changed: %q", got)
	}
}
