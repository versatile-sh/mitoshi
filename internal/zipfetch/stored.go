package zipfetch

import (
	"archive/zip"
	"io"
)

type stored struct{ *io.SectionReader }

func (stored) Close() error { return nil }

// Stored returns the entry called name as a file that is read in place, when the archive keeps it uncompressed. It lives as long as the archive.
func (x *Index) Stored(name string) (File, bool) {
	e, ok := x.byName[name]
	if !ok || e.Method != zip.Store || e.CompressedSize64 != e.UncompressedSize64 {
		return nil, false
	}
	raw, err := e.OpenRaw()
	if err != nil {
		return nil, false
	}
	section, ok := raw.(*io.SectionReader)
	if !ok {
		return nil, false
	}
	return stored{section}, true
}
