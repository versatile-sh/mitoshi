package zipfetch

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

func TestAStoredEntryIsReadInPlace(t *testing.T) {
	t.Parallel()
	keep := func(h *zip.FileHeader) { h.Method = zip.Store }
	inner := build(t, entry{name: "deep.txt", body: []byte("found")}, entry{name: "rest", body: bytes.Repeat([]byte("abcdefgh"), 1<<18), edit: keep})
	raw := build(t, entry{name: "inner.zip", body: inner, edit: keep}, entry{name: "packed.txt", body: []byte("packed")})
	calls := 0
	x, err := NewIndex(remoteOf(raw, &calls))
	if err != nil {
		t.Fatal(err)
	}
	f, ok := x.Stored("inner.zip")
	if !ok || f.Size() != int64(len(inner)) {
		t.Fatalf("stored = %v", ok)
	}
	sub, err := NewIndex(f)
	if err != nil {
		t.Fatal(err)
	}
	rc, err := sub.Open("deep.txt", 100)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(rc); err != nil || string(got) != "found" {
		t.Errorf("read %q, %v", got, err)
	}
	if calls > 4 {
		t.Errorf("%d reads for one small file of a %d byte archive", calls, len(raw))
	}
	for _, name := range []string{"packed.txt", "missing"} {
		if _, ok := x.Stored(name); ok {
			t.Errorf("%s is read in place", name)
		}
	}
}
