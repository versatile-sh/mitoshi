package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAFileAndAPipeAreNoTerminal(t *testing.T) {
	t.Parallel()
	getenv := func(string) string { return "" }
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = r.Close(), w.Close() }()
	for name, s := range map[string]Screen{"a file": ScreenOf(f, getenv), "a pipe": ScreenOf(w, getenv), "a buffer": ScreenOf(&strings.Builder{}, getenv)} {
		if s != (Screen{Width: helpWidth}) {
			t.Errorf("%s: %+v", name, s)
		}
	}
}
