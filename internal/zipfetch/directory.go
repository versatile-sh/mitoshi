package zipfetch

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
)

const (
	maxDirectory = 8 << 20

	headerLen    = 46
	endLen       = 22
	locatorLen   = 20
	end64Len     = 56
	maxTail      = 65<<10 + endLen
	headerSig    = "PK\x01\x02"
	endSig       = "PK\x05\x06"
	locatorSig   = "PK\x06\x07"
	end64Sig     = "PK\x06\x06"
	headerNames  = 28
	endRecords   = 10
	end64Records = 32
)

type directory struct {
	records, size, offset uint64
}

type trimmed struct {
	File
	base, cut int64
	end       []byte
}

func (t trimmed) Size() int64 { return t.cut + int64(len(t.end)) }

func (t trimmed) ReadAt(p []byte, off int64) (int, error) {
	n := 0
	if off < t.cut {
		want := int(min(int64(len(p)), t.cut-off))
		got, err := t.File.ReadAt(p[:want], t.base+off)
		if got < want {
			return got, err
		}
		n = got
	}
	if n < len(p) {
		n += copy(p[n:], t.end[min(off+int64(n)-t.cut, int64(len(t.end))):])
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func trimDirectory(f File) (trimmed, error) {
	d, base, err := findDirectory(f)
	if err != nil {
		return trimmed{}, err
	}
	if d.records > MaxEntries {
		return trimmed{}, ErrTooManyEntries
	}
	at := base + int64(d.offset)
	records, size, err := walkDirectory(io.NewSectionReader(f, at, f.Size()-at))
	if err != nil {
		return trimmed{}, err
	}
	if uint64(records) != d.records || d.offset >= math.MaxUint32 {
		return trimmed{}, zip.ErrFormat
	}
	end := binary.LittleEndian.AppendUint32([]byte(endSig), 0)
	end = binary.LittleEndian.AppendUint16(end, uint16(records))
	end = binary.LittleEndian.AppendUint16(end, uint16(records))
	end = binary.LittleEndian.AppendUint32(end, uint32(size))
	end = binary.LittleEndian.AppendUint32(end, uint32(d.offset))
	return trimmed{File: f, base: base, cut: int64(d.offset) + size, end: append(end, 0, 0)}, nil
}

func walkDirectory(r io.Reader) (records int, size int64, err error) {
	br := bufio.NewReaderSize(r, 32<<10)
	for {
		h, err := br.Peek(headerLen)
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, 0, err
		}
		if len(h) < headerLen || string(h[:4]) != headerSig {
			return records, size, nil
		}
		n := headerLen
		for i := range 3 {
			n += int(binary.LittleEndian.Uint16(h[headerNames+2*i:]))
		}
		if records++; records > MaxEntries || size+int64(n) > maxDirectory {
			return 0, 0, ErrTooManyEntries
		}
		size += int64(n)
		if _, err := br.Discard(n); err != nil {
			return 0, 0, zip.ErrFormat
		}
	}
}

func readFull(f File, at int64, n int) ([]byte, error) {
	if at < 0 || at > f.Size()-int64(n) {
		return nil, zip.ErrFormat
	}
	b := make([]byte, n)
	if got, err := f.ReadAt(b, at); got < n {
		return nil, err
	}
	return b, nil
}

func findDirectory(f File) (directory, int64, error) {
	tail, err := readFull(f, max(0, f.Size()-maxTail), int(min(f.Size(), maxTail)))
	if err != nil {
		return directory{}, 0, err
	}
	i := bytes.LastIndex(tail[:max(0, len(tail)-endLen+len(endSig))], []byte(endSig))
	if i < 0 || i+endLen+int(binary.LittleEndian.Uint16(tail[i+endLen-2:])) > len(tail) {
		return directory{}, 0, zip.ErrFormat
	}
	e := tail[i+endRecords:]
	d := directory{uint64(binary.LittleEndian.Uint16(e)), uint64(binary.LittleEndian.Uint32(e[2:])), uint64(binary.LittleEndian.Uint32(e[6:]))}
	end := f.Size() - int64(len(tail)-i)
	if d.records == math.MaxUint16 || d.size == math.MaxUint32 || d.offset == math.MaxUint32 {
		if d, end, err = find64(f, d, end); err != nil {
			return directory{}, 0, err
		}
	}
	if d.size > uint64(end) || d.offset > uint64(end) {
		return directory{}, 0, zip.ErrFormat
	}
	base := end - int64(d.size) - int64(d.offset)
	if base < 0 {
		return directory{}, 0, zip.ErrFormat
	}
	if base > 0 {
		if h, err := readFull(f, int64(d.offset), len(headerSig)); err == nil && string(h) == headerSig {
			base = 0
		}
	}
	return d, base, nil
}

func find64(f File, d directory, end int64) (directory, int64, error) {
	loc, err := readFull(f, end-locatorLen, locatorLen)
	if err != nil || string(loc[:4]) != locatorSig {
		return d, end, nil
	}
	at := binary.LittleEndian.Uint64(loc[8:])
	if at > uint64(end) {
		return d, 0, zip.ErrFormat
	}
	r, err := readFull(f, int64(at), end64Len)
	if err != nil {
		return d, 0, err
	}
	if string(r[:4]) != end64Sig {
		return d, 0, zip.ErrFormat
	}
	r = r[end64Records:]
	return directory{binary.LittleEndian.Uint64(r), binary.LittleEndian.Uint64(r[8:]), binary.LittleEndian.Uint64(r[16:])}, int64(at), nil
}
