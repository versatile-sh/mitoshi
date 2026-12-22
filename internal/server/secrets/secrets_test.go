package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	next := path + ".next"
	if err := os.WriteFile(next, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}
}

func TestFixedAndNil(t *testing.T) {
	t.Parallel()
	var none *Value
	none.OnError(func(error) {})
	if none.Get() != "" || none.FromFile() || none.Lines() != nil {
		t.Fatal("a nil value is empty")
	}
	if v := Fixed("abc"); v.Get() != "abc" || v.FromFile() {
		t.Fatalf("fixed = %q", v.Get())
	}
}

func TestFileFollowsItsChanges(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "secret")
	write(t, path, "first\n")
	v, err := File(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1700000000, 0)
	v.now = func() time.Time { return now }
	v.looked = now
	if v.Get() != "first" || !v.FromFile() {
		t.Fatalf("first = %q", v.Get())
	}
	write(t, path, "second\r\n")
	if v.Get() != "first" {
		t.Fatal("the file is looked at once in an interval")
	}
	now = now.Add(defaultEvery)
	if got := v.Get(); got != "second" {
		t.Fatalf("after the change = %q", got)
	}
	write(t, path, "one\n\n two \nthree")
	now = now.Add(defaultEvery)
	if got := strings.Join(v.Lines(), ","); got != "one,two,three" {
		t.Fatalf("lines = %q", got)
	}
}

func TestFileKeepsTheLastGoodText(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "secret")
	write(t, path, "long-enough")
	short := errors.New("too short")
	v, err := File(path, func(s string) error {
		if len(s) < 8 {
			return short
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1700000000, 0)
	v.now, v.looked = func() time.Time { return now }, now
	var heard []string
	v.OnError(func(err error) { heard = append(heard, err.Error()) })
	for _, step := range []func(){
		func() { write(t, path, "tiny") },
		func() { write(t, path, "") },
		func() {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		},
		func() { write(t, path, strings.Repeat("x", maxBytes+1)) },
	} {
		step()
		for range 3 {
			now = now.Add(defaultEvery)
			if got := v.Get(); got != "long-enough" {
				t.Fatalf("a file that cannot be used replaced the secret: %d bytes", len(got))
			}
		}
	}
	if len(heard) != 4 {
		t.Fatalf("each cause is told once: %q", heard)
	}
	for _, h := range heard {
		if strings.Contains(h, "tiny") || strings.Contains(h, "long-enough") {
			t.Fatalf("the error holds the text: %q", h)
		}
	}
	write(t, path, "good-again")
	now = now.Add(defaultEvery)
	if v.Get() != "good-again" {
		t.Fatal("a repaired file must be read")
	}
}

func TestFileRefusesAtStart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty")
	write(t, empty, "\n")
	for name, path := range map[string]string{"missing": filepath.Join(dir, "none"), "empty": empty, "folder": dir} {
		if _, err := File(path, nil); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
