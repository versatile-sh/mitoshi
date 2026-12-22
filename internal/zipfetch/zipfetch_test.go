package zipfetch

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"runtime"
	"testing"
)

type entry struct {
	name string
	body []byte
	edit func(*zip.FileHeader)
}

func build(t testing.TB, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.edit != nil {
			e.edit(h)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func remoteOf(raw []byte, calls *int) *Remote {
	return NewRemote(context.Background(), int64(len(raw)), func(_ context.Context, from, to int64) ([]byte, error) {
		*calls++
		if from < 0 || to >= int64(len(raw)) || from > to {
			return nil, errors.New("range out of bounds")
		}
		return bytes.Clone(raw[from : to+1]), nil
	})
}

func TestRemoteReadsTheSameBytesWithFewRequests(t *testing.T) {
	t.Parallel()
	body := make([]byte, 9<<20)
	r := rand.New(rand.NewPCG(1, 2))
	for i := range body {
		body[i] = byte(r.Uint32())
	}
	raw := build(t, entry{name: "small.txt", body: []byte("hello")}, entry{name: "dir/big.bin", body: body})
	calls := 0
	x, err := NewIndex(remoteOf(raw, &calls))
	if err != nil {
		t.Fatal(err)
	}
	if calls > 3 {
		t.Errorf("reading the index cost %d requests", calls)
	}
	rc, err := x.Open("dir/big.bin", 10<<20)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(rc)
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("read %d bytes, err %v", len(got), err)
	}
	if calls > 12 {
		t.Errorf("a 9 MiB member cost %d requests in total", calls)
	}
}

func TestRemoteFailsOnAShortAnswer(t *testing.T) {
	t.Parallel()
	r := NewRemote(context.Background(), 100, func(context.Context, int64, int64) ([]byte, error) { return []byte("x"), nil })
	if _, err := r.ReadAt(make([]byte, 10), 0); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v", err)
	}
}

func TestIndexLeavesHostileEntriesOut(t *testing.T) {
	t.Parallel()
	link := func(h *zip.FileHeader) { h.SetMode(os.ModeSymlink | 0o777) }
	crypt := func(h *zip.FileHeader) { h.Flags |= encryptedFlag }
	raw := build(t,
		entry{name: "ok/a.png", body: []byte("a")},
		entry{name: "../up.png"}, entry{name: "/abs.png"}, entry{name: `win\b.png`}, entry{name: "c:/d.png"}, entry{name: "a/./b.png"},
		entry{name: "nul\x00.png"}, entry{name: "link", edit: link}, entry{name: "locked", edit: crypt},
		entry{name: "twice", body: []byte("1")}, entry{name: "twice", body: []byte("2")},
	)
	n := 0
	x, err := NewIndex(remoteOf(raw, &n))
	if err != nil {
		t.Fatal(err)
	}
	if len(x.Entries) != 1 || x.Entries[0].Name != "ok/a.png" || x.Skipped != 10 {
		t.Fatalf("entries %d skipped %d", len(x.Entries), x.Skipped)
	}
	if _, err := x.Open("../up.png", 10); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v", err)
	}
}

func TestEqualRepeatsOfANameAreKeptOnce(t *testing.T) {
	t.Parallel()
	image, crypt := []byte("the same image"), func(h *zip.FileHeader) { h.Flags |= encryptedFlag }
	raw := build(t,
		entry{name: "expected.png", body: image}, entry{name: "one.txt", body: []byte("1")}, entry{name: "expected.png", body: image}, entry{name: "expected.png", body: image},
		entry{name: "size.png", body: []byte("a")}, entry{name: "size.png", body: []byte("ab")},
		entry{name: "bytes.png", body: []byte("ab")}, entry{name: "bytes.png", body: []byte("ba")}, entry{name: "bytes.png", body: []byte("ab")},
		entry{name: "method.png", body: nil}, entry{name: "method.png", edit: func(h *zip.FileHeader) { h.Method = zip.Store }},
		entry{name: "locked.png"}, entry{name: "locked.png", edit: crypt},
	)
	n := 0
	x, err := NewIndex(remoteOf(raw, &n))
	if err != nil {
		t.Fatal(err)
	}
	if len(x.Entries) != 2 || x.Entries[0].Name != "expected.png" || x.Entries[1].Name != "one.txt" || x.Skipped != 9 {
		t.Fatalf("%d entries, %d skipped", len(x.Entries), x.Skipped)
	}
	rc, err := x.Open("expected.png", 100)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(rc); err != nil || !bytes.Equal(got, image) {
		t.Errorf("got %q, %v", got, err)
	}
	for _, name := range []string{"size.png", "bytes.png", "method.png", "locked.png"} {
		if _, err := x.Open(name, 100); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestOpenCountsUnpackedBytesInsteadOfTrustingTheHeader(t *testing.T) {
	t.Parallel()
	raw := build(t, entry{name: "bomb", body: make([]byte, 4<<20)})
	n := 0
	x, err := NewIndex(remoteOf(raw, &n))
	if err != nil {
		t.Fatal(err)
	}
	for limit, want := range map[int64]error{4 << 20: nil, 4<<20 - 1: ErrTooLarge, 10: ErrTooLarge} {
		rc, err := x.Open("bomb", limit)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.Copy(io.Discard, rc)
		if !errors.Is(err, want) || got > limit {
			t.Errorf("limit %d: read %d, err %v", limit, got, err)
		}
	}
}

func TestSpoolIsBoundedAndRemovesItsFile(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	if _, err := Spool(bytes.NewReader(make([]byte, 11)), 10); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
	f, err := Spool(bytes.NewReader([]byte("0123456789")), 10)
	if err != nil || f.Size() != 10 {
		t.Fatalf("size, err = %v", err)
	}
	empty := func(when string) {
		t.Helper()
		if left, err := os.ReadDir(os.Getenv("TMPDIR")); err != nil || len(left) != 0 {
			t.Errorf("%s: files left: %v %v", when, left, err)
		}
	}
	if runtime.GOOS != "windows" {
		empty("a killed process")
	}
	got := make([]byte, 10)
	if _, err := f.ReadAt(got, 0); err != nil || string(got) != "0123456789" {
		t.Errorf("read %q, %v", got, err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	empty("closed")
}

func FuzzIndex(f *testing.F) {
	f.Add(build(f, entry{name: "a", body: []byte("a")}))
	f.Add([]byte("PK\x05\x06"))
	f.Fuzz(func(_ *testing.T, raw []byte) {
		n := 0
		x, err := NewIndex(remoteOf(raw, &n))
		if err != nil {
			return
		}
		for _, e := range x.Entries {
			if rc, err := x.Open(e.Name, 1<<16); err == nil {
				_, _ = io.Copy(io.Discard, rc)
				_ = rc.Close()
			}
		}
	})
}
