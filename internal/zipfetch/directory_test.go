package zipfetch

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"runtime"
	"slices"
	"testing"
)

type claimed struct {
	entries, stated uint64
	header          []byte
	pad             int64
}

func (c claimed) archive() pattern {
	size := uint64(len(c.header)) * c.entries
	var tail []byte
	put := func(v ...any) {
		for _, x := range v {
			tail, _ = binary.Append(tail, binary.LittleEndian, x)
		}
	}
	start := uint64(c.pad)
	put([]byte("PK\x06\x06"), uint64(44), uint16(45), uint16(45), uint32(0), uint32(0), c.stated, c.stated, size, start)
	put([]byte("PK\x06\x07"), uint32(0), start+size, uint32(1))
	put([]byte("PK\x05\x06"), uint16(0), uint16(0), uint16(0xffff), uint16(0xffff), uint32(0xffffffff), uint32(0xffffffff), uint16(0))
	return pattern{pad: c.pad, unit: c.header, body: int64(size), tail: tail}
}

type pattern struct {
	pad  int64
	unit []byte
	body int64
	tail []byte
}

func (p pattern) Size() int64 { return p.pad + p.body + int64(len(p.tail)) }

func (pattern) Close() error { return nil }

func (p pattern) ReadAt(b []byte, off int64) (int, error) {
	n := 0
	for ; n < len(b); n++ {
		switch at := off + int64(n); {
		case at >= p.Size():
			return n, io.EOF
		case at < p.pad:
			b[n] = 0
		case at < p.pad+p.body:
			b[n] = p.unit[(at-p.pad)%int64(len(p.unit))]
		default:
			b[n] = p.tail[at-p.pad-p.body]
		}
	}
	return n, nil
}

func directoryHeader(name string, extra int) []byte {
	h := make([]byte, 46+len(name)+extra)
	copy(h, "PK\x01\x02")
	binary.LittleEndian.PutUint16(h[28:], uint16(len(name)))
	binary.LittleEndian.PutUint16(h[30:], uint16(extra))
	copy(h[46:], name)
	return h
}

func allocated(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func TestAnOversizedDirectoryIsRefusedBeforeItIsBuilt(t *testing.T) {
	const budget = 32 << 20
	for name, c := range map[string]claimed{
		"two million entries":         {entries: 2_000_000, stated: 2_000_000, header: directoryHeader("a", 0)},
		"a count that hides them":     {entries: 65536*20 + 1, stated: 1, header: directoryHeader("a", 0)},
		"few entries with huge names": {entries: 6000, stated: 6000, header: directoryHeader("a", 65000)},
		"a count without any entry":   {stated: 1 << 25, pad: 1 << 30, header: directoryHeader("a", 0)},
		"an impossible count":         {stated: 1 << 60, pad: 1 << 20, header: directoryHeader("a", 0)},
	} {
		var err error
		used := allocated(func() { _, err = NewIndex(c.archive()) })
		if !errors.Is(err, ErrTooManyEntries) || used > budget {
			t.Errorf("%s: %d MB allocated, err = %v", name, used>>20, err)
		}
	}
}

func TestTheLargestDirectoryAllowedIsStillRead(t *testing.T) {
	c := claimed{entries: MaxEntries, stated: MaxEntries, header: directoryHeader("a", 100)}
	var x *Index
	var err error
	used := allocated(func() { x, err = NewIndex(c.archive()) })
	if err != nil || len(x.Entries) != 1 || x.Skipped != 0 || used > 32<<20 {
		t.Fatalf("%d MB allocated, err = %v", used>>20, err)
	}
}

func TestArchivesOfOtherWritersOpenTheSameWay(t *testing.T) {
	t.Parallel()
	raw := build(t, entry{name: "a.txt", body: []byte("hello")}, entry{name: "dir/b.txt", body: bytes.Repeat([]byte("b"), 5000)})
	commented := func() []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		if err := zw.SetComment(string(bytes.Repeat([]byte("note "), 12000))); err != nil {
			t.Fatal(err)
		}
		w, err := zw.Create("a.txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("hello")); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	for name, in := range map[string][]byte{
		"plain": raw, "bytes before the archive": append([]byte("#!/bin/sh\nexit\n"), raw...), "a long comment": commented(),
	} {
		x, err := NewIndex(Bytes(in))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		rc, err := x.Open("a.txt", 100)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, err := io.ReadAll(rc); err != nil || string(got) != "hello" {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	for name, in := range map[string][]byte{"empty": nil, "no directory": []byte("PK\x03\x04 nothing"), "cut": raw[:len(raw)-30], "short tail": raw[:len(raw)-5]} {
		if _, err := NewIndex(Bytes(in)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	x, err := NewIndex(Bytes([]byte("PK\x05\x06" + string(make([]byte, 18)))))
	if err != nil || len(x.Entries) != 0 {
		t.Errorf("an archive without entries: %v", err)
	}
	miscounted := slices.Clone(raw)
	miscounted[len(miscounted)-12]++
	if _, err := NewIndex(Bytes(miscounted)); !errors.Is(err, zip.ErrFormat) {
		t.Errorf("a wrong count: %v", err)
	}
}
