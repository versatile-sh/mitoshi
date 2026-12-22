package secrets

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func texts(keys [][]byte) string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = string(k)
	}
	return strings.Join(out, "|")
}

func TestRingReadsOneKeyInALine(t *testing.T) {
	t.Parallel()
	a, b := strings.Repeat("a", MinKey), strings.Repeat("b", MinKey)
	raw := strings.Repeat("\x01\n", MinKey)
	tests := []struct{ name, text, want string }{
		{"one key", a, a},
		{"two keys", a + "\n" + b, a + "|" + b + "|" + a + "\n" + b},
		{"spaces around", " " + a + " ", a + "| " + a + " "},
		{"a short line makes the text one key", a + "\nshort", a + "\nshort"},
		{"raw bytes with line ends", raw, raw},
	}
	for _, tc := range tests {
		if got := texts(NewRing(Fixed(tc.text)).Keys()); got != tc.want {
			t.Errorf("%s: keys = %q", tc.name, got)
		}
	}
	if got := texts(NewRing(Fixed(a), b).Keys()); got != a+"|"+b {
		t.Errorf("previous = %q", got)
	}
}

func TestRingWithoutAKeyIsNeverEmpty(t *testing.T) {
	t.Parallel()
	var none *Ring
	for name, r := range map[string]*Ring{"nil": none, "empty": NewRing(Fixed("")), "no value": NewRing(nil)} {
		keys := r.Keys()
		if len(keys) != 1 || len(keys[0]) != MinKey || strings.Trim(string(keys[0]), "\x00") == "" {
			t.Errorf("%s: a ring must never sign with an empty key", name)
		}
	}
}

func TestRingFollowsTheFile(t *testing.T) {
	t.Parallel()
	a, b := strings.Repeat("a", MinKey), strings.Repeat("b", MinKey)
	path := filepath.Join(t.TempDir(), "session.key")
	write(t, path, a+"\n")
	v, err := File(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1700000000, 0)
	v.now, v.looked = func() time.Time { return now }, now
	r := NewRing(v)
	if got := string(r.Keys()[0]); got != a {
		t.Fatalf("first = %q", got)
	}
	write(t, path, b+"\n"+a+"\n")
	now = now.Add(defaultEvery)
	keys := r.Keys()
	if string(keys[0]) != b || string(keys[1]) != a {
		t.Fatalf("after the rotation = %q", texts(keys))
	}
}
