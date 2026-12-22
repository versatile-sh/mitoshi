package e2ereport

import (
	"bufio"
	"bytes"
	"cmp"
	"errors"
	"io"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/bounded"
	"github.com/versatile-sh/mitoshi/internal/junit"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const (
	maxNestedZips = 64
	maxNestedSize = 1 << 30
	maxReports    = 5000
	maxUnpacked   = 4 << 30
	maxLog        = 512 << 20
	sniffBytes    = 16 << 10
)

var reportFiles = map[string]bool{".json": true, ".xml": true, ".trx": true, ".jsonl": true, ".ndjson": true, ".tap": true}

// Entry is one file of an artifact that a report may name as an attachment.
type Entry struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Artifact is what one uploaded artifact held: its reports, and its other files when they can be served.
// Attempt is the attempt of the run that uploaded it, zero when not known, and Earlier says that a later one is being read.
type Artifact struct {
	ID        int64                `json:"id"`
	Name      string               `json:"name"`
	Size      int64                `json:"size"`
	CreatedAt *time.Time           `json:"created_at,omitempty"`
	ExpiresAt *time.Time           `json:"expires_at,omitempty"`
	Reports   []*Report            `json:"reports,omitempty"`
	Files     []Entry              `json:"files,omitempty"`
	Notes     []model.CoverageNote `json:"notes,omitempty"`

	Locs []model.E2EMediaLoc `json:"locs,omitempty"`

	Attempt int  `json:"-"`
	Earlier bool `json:"-"`

	Guest Guest `json:"-"`
}

func (a *Artifact) note(reason string, n int) {
	for i := range a.Notes {
		if a.Notes[i].Reason == reason {
			a.Notes[i].Count += n
			return
		}
	}
	a.Notes = append(a.Notes, model.CoverageNote{Reason: reason, Count: n})
}

// Reason names the coverage reason of a read error.
func Reason(err error) string {
	switch {
	case errors.Is(err, bounded.ErrTooLarge), errors.Is(err, zipfetch.ErrTooLarge):
		return model.SkipTooLarge
	case errors.Is(err, zipfetch.ErrTooManyEntries):
		return model.SkipTooManyEntries
	case errors.Is(err, ErrNotAReport):
		return model.SkipUnknownFormat
	}
	return model.SkipFailed
}

type collector struct {
	out     *Artifact
	left    int64
	room    *room
	records map[string]splitRecord
	empty   []string
}

func newCollector(out *Artifact) *collector {
	return &collector{out: out, left: maxUnpacked, room: newRoom(), records: map[string]splitRecord{}}
}

// Collect finds and decodes every test report of one artifact, which may be a zip archive or a single file uploaded as it is.
// Problems with single files become notes; an error means the artifact itself could not be read.
func Collect(f zipfetch.File, out *Artifact) error {
	return newCollector(out).read(f)
}

func (c *collector) read(f zipfetch.File) error {
	head := make([]byte, 4)
	n, err := f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if !zipfetch.IsZip(head[:n]) {
		if c.out.Guest != nil {
			c.out.Guest.File(io.NewSectionReader(f, 0, f.Size()), c.out.Name, &c.left)
		}
		c.file(io.NewSectionReader(f, 0, f.Size()), "")
		return nil
	}
	x, err := zipfetch.NewIndex(f)
	if err != nil {
		return err
	}
	c.archive(x)
	if _, ok := x.Lookup(BlobEntry); ok {
		c.blob(x, "")
		return nil
	}
	nested, reports := 0, 0
	for _, e := range x.Entries {
		name, ext := strings.ToLower(e.Name), strings.ToLower(path.Ext(e.Name))
		size := int64(min(e.UncompressedSize64, 1<<62))
		switch {
		case isRecording(name):
		case ext == ".zip" && c.mayBeBlob(name):
			if nested++; nested > maxNestedZips {
				c.out.note(model.SkipTruncated, 1)
				continue
			}
			c.nested(x, e.Name, size)
			continue
		case reportFiles[ext]:
			if reports++; reports > maxReports {
				c.out.note(model.SkipTruncated, 1)
				continue
			}
			rc, err := x.Open(e.Name, max(c.left, 0))
			if err != nil {
				c.out.note(model.SkipFailed, 1)
				continue
			}
			c.file(rc, e.Name)
			_ = rc.Close()
		}
		if !c.room.take(sizeFile+len(e.Name), forErrors) {
			c.out.note(model.SkipTruncated, 1)
			continue
		}
		c.out.Files = append(c.out.Files, Entry{Name: e.Name, Size: size})
	}
	c.readRecords()
	c.out.fold()
	return nil
}

func (c *collector) mayBeBlob(name string) bool {
	return strings.HasPrefix(path.Base(name), "report") || strings.Contains(name, "blob") || strings.Contains(strings.ToLower(c.out.Name), "blob")
}

type counted struct {
	io.Reader
	left *int64
}

func (c counted) Read(p []byte) (int, error) {
	if *c.left <= 0 {
		return 0, bounded.ErrTooLarge
	}
	n, err := c.Reader.Read(p)
	*c.left -= int64(n)
	return n, err
}

func (c *collector) nested(x *zipfetch.Index, name string, size int64) {
	if size > maxNestedSize || size > c.left {
		c.out.note(model.SkipTooLarge, 1)
		return
	}
	rc, err := x.Open(name, maxNestedSize)
	if err != nil {
		c.out.note(Reason(err), 1)
		return
	}
	defer func() { _ = rc.Close() }()
	f, err := zipfetch.Spool(counted{rc, &c.left}, maxNestedSize)
	if err != nil {
		c.out.note(Reason(err), 1)
		return
	}
	defer func() { _ = f.Close() }()
	inner, err := zipfetch.NewIndex(f)
	if err != nil {
		c.out.note(Reason(err), 1)
		return
	}
	c.archive(inner)
	if _, ok := inner.Lookup(BlobEntry); ok {
		c.blob(inner, name)
	}
}

func (c *collector) blob(x *zipfetch.Index, outer string) {
	rc, err := x.Open(BlobEntry, maxLog)
	if err != nil {
		c.out.note(Reason(err), 1)
		return
	}
	defer func() { _ = rc.Close() }()
	used := c.room.kept
	r, err := decodeBlob(counted{rc, &c.left}, c.room)
	if err != nil {
		c.room.kept = used
		c.out.note(Reason(err), 1)
		return
	}
	eachMedia(r, func(m *model.E2EMedia) {
		if m.Reason != "" {
			return
		}
		e, ok := x.Lookup(m.Loc.Entry)
		if !ok {
			m.Reason, m.Loc = model.E2EMediaMissing, model.E2EMediaLoc{}
			return
		}
		m.SizeBytes, m.Available = int64(min(e.UncompressedSize64, 1<<62)), true
		m.Loc.ArtifactID, m.Loc.ArtifactSize = c.out.ID, c.out.Size
		if outer != "" {
			m.Loc.Entry, m.Loc.Inner = outer, e.Name
		}
	})
	c.add(r, outer)
}

func (c *collector) add(r *Report, entry string) {
	r.Part = partOf(r, entry)
	for _, n := range r.Notes {
		c.out.note(n.Reason, n.Count)
	}
	r.Notes = nil
	if len(r.Tests) > 0 || r.Status != "" || r.GlobalErrors > 0 || r.Shard > 0 || len(r.SpecMedia) > 0 {
		c.out.Reports = append(c.out.Reports, r)
	}
}

var playwrightHead = regexp.MustCompile(`^\s*\{\s*"config"\s*:\s*\{`)

func (c *collector) file(r io.Reader, entry string) {
	ext, dir := strings.ToLower(path.Ext(cmp.Or(entry, c.out.Name))), path.Dir(entry)
	br := bufio.NewReaderSize(counted{r, &c.left}, sniffBytes)
	head, err := br.Peek(sniffBytes)
	if err != nil && !errors.Is(err, io.EOF) {
		c.out.note(Reason(err), 1)
		return
	}
	head = bytes.TrimPrefix(head, []byte("\xef\xbb\xbf"))
	var got *Report
	used := c.room.kept
	switch {
	case isTRX(head):
		got, err = decodeTRX(br, c.room)
	case bytes.HasPrefix(bytes.TrimSpace(head), []byte("<")):
		got, err = decodeJUnitFile(br, c.room, entry)
	case ext == ".xml", ext == ".trx":
		return
	case bytes.Contains(head, []byte(`"mitoshi.cypress/`)):
		got, err = decodeCypress(br, c.room)
	case vtcHead.Match(head):
		got, err = decodeVTC(br, c.room, dir)
	case playwrightHead.Match(head):
		got, err = decodePlaywrightJSON(br, c.room)
	case path.Base(entry) == recordFile:
		c.record(br, dir)
		return
	case noSuites.Match(head):
		c.empty = append(c.empty, entry)
		return
	case bytes.HasPrefix(head, []byte(`{"method":"onBlobReportMetadata"`)):
		got, err = decodeBlob(br, c.room)
	case goHead.Match(head):
		got, err = decodeGo(br, c.room)
	case jestHead.Match(head):
		got, err = decodeJest(br, c.room)
	default:
		format := junit.Detect(head)
		if format != junit.FormatTAP && format != junit.FormatLibtest {
			return
		}
		got, err = decodeLines(br, c.room, format)
	}
	if err != nil {
		c.room.kept = used
		if !errors.Is(err, ErrNotAReport) {
			c.out.note(Reason(err), 1)
		}
		return
	}
	c.add(got, entry)
}

func eachMedia(r *Report, visit func(*model.E2EMedia)) {
	for i := range r.Tests {
		for j := range r.Tests[i].Attempts {
			media := r.Tests[i].Attempts[j].Media
			for k := range media {
				visit(&media[k])
			}
		}
	}
	for _, key := range sortedKeys(r.SpecMedia) {
		for k := range r.SpecMedia[key] {
			visit(&r.SpecMedia[key][k])
		}
	}
}

// Pack lists the media locations, which the JSON of the public types leaves out, so that Unpack restores them after a round trip.
func (a *Artifact) Pack() {
	a.Locs = nil
	for _, r := range a.Reports {
		eachMedia(r, func(m *model.E2EMedia) { a.Locs = append(a.Locs, m.Loc) })
	}
}

// Unpack reverses Pack.
func (a *Artifact) Unpack() error {
	i := 0
	for _, r := range a.Reports {
		eachMedia(r, func(m *model.E2EMedia) {
			if i < len(a.Locs) {
				m.Loc = a.Locs[i]
			}
			i++
		})
	}
	if i != len(a.Locs) {
		return errors.New("e2ereport: media locations do not match")
	}
	a.Locs = nil
	return nil
}
