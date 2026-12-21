package e2ereport

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const (
	maxNestedZips = 64
	maxNestedSize = 1 << 30
	maxReports    = 2000
	maxUnpacked   = 4 << 30
	sniffBytes    = 4 << 10
)

// Entry is one file of an artifact that a report may name as an attachment.
type Entry struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Artifact is what one uploaded artifact held: its reports, and its other files when they can be served.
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
}

func (a *Artifact) note(reason string) {
	a.Notes = append(a.Notes, model.CoverageNote{Reason: reason, Count: 1})
}

// Reason names the coverage reason of a read error.
func Reason(err error) string {
	switch {
	case errors.Is(err, ErrTooLarge), errors.Is(err, zipfetch.ErrTooLarge):
		return model.SkipTooLarge
	case errors.Is(err, zipfetch.ErrTooManyEntries):
		return model.SkipTooManyEntries
	case errors.Is(err, ErrNotAReport):
		return model.SkipUnknownFormat
	}
	return model.SkipFailed
}

type collector struct {
	out  *Artifact
	left int64
}

// Collect finds and decodes every browser test report of one artifact, which may be a zip archive or a single file uploaded as it is.
// Problems with single files become notes; an error means the artifact itself could not be read.
func Collect(f zipfetch.File, out *Artifact) error {
	head := make([]byte, 4)
	n, err := f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	c := collector{out: out, left: maxUnpacked}
	if !zipfetch.IsZip(head[:n]) {
		c.file(io.NewSectionReader(f, 0, f.Size()), strings.ToLower(path.Ext(out.Name)), "")
		return nil
	}
	x, err := zipfetch.NewIndex(f)
	if err != nil {
		return err
	}
	if _, ok := x.Lookup(BlobEntry); ok {
		c.blob(x, "")
		return nil
	}
	nested, reports := 0, 0
	for _, e := range x.Entries {
		name, ext := strings.ToLower(e.Name), strings.ToLower(path.Ext(e.Name))
		size := int64(min(e.UncompressedSize64, 1<<62))
		switch {
		case ext == ".zip" && c.mayBeBlob(name):
			if nested++; nested > maxNestedZips {
				c.out.note(model.SkipTruncated)
				continue
			}
			c.nested(x, e.Name, size)
			continue
		case ext == ".json" || ext == ".xml":
			if reports++; reports > maxReports {
				c.out.note(model.SkipTruncated)
				continue
			}
			rc, err := x.Open(e.Name, max(c.left, 0))
			if err != nil {
				c.out.note(model.SkipFailed)
				continue
			}
			c.file(rc, ext, path.Dir(e.Name))
			_ = rc.Close()
		}
		out.Files = append(out.Files, Entry{Name: e.Name, Size: size})
	}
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
		return 0, ErrTooLarge
	}
	n, err := c.Reader.Read(p)
	*c.left -= int64(n)
	return n, err
}

func (c *collector) nested(x *zipfetch.Index, name string, size int64) {
	if size > maxNestedSize || size > c.left {
		c.out.note(model.SkipTooLarge)
		return
	}
	rc, err := x.Open(name, maxNestedSize)
	if err != nil {
		c.out.note(Reason(err))
		return
	}
	defer func() { _ = rc.Close() }()
	f, err := zipfetch.Spool(counted{rc, &c.left}, maxNestedSize)
	if err != nil {
		c.out.note(Reason(err))
		return
	}
	defer func() { _ = f.Close() }()
	inner, err := zipfetch.NewIndex(f)
	if err != nil {
		c.out.note(Reason(err))
		return
	}
	if _, ok := inner.Lookup(BlobEntry); ok {
		c.blob(inner, name)
	}
}

func (c *collector) blob(x *zipfetch.Index, outer string) {
	rc, err := x.Open(BlobEntry, maxRaw)
	if err != nil {
		c.out.note(Reason(err))
		return
	}
	defer func() { _ = rc.Close() }()
	r, err := DecodeBlob(counted{rc, &c.left})
	if err != nil {
		c.out.note(Reason(err))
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
	c.add(r)
}

func (c *collector) add(r *Report) {
	c.out.Notes = append(c.out.Notes, r.Notes...)
	r.Notes = nil
	if len(r.Tests) > 0 || r.Status != "" || r.GlobalErrors > 0 || r.Shard > 0 || len(r.SpecMedia) > 0 {
		c.out.Reports = append(c.out.Reports, r)
	}
}

var playwrightHead = regexp.MustCompile(`^\s*\{\s*"config"\s*:\s*\{`)

// file decodes one loose file of the folder dir when its first bytes look like a report of a browser test tool, else ignores it.
func (c *collector) file(r io.Reader, ext, dir string) {
	br := bufio.NewReaderSize(counted{r, &c.left}, sniffBytes)
	head, err := br.Peek(sniffBytes)
	if err != nil && !errors.Is(err, io.EOF) {
		c.out.note(Reason(err))
		return
	}
	head = bytes.TrimPrefix(head, []byte("\xef\xbb\xbf"))
	var got *Report
	switch {
	case bytes.HasPrefix(bytes.TrimSpace(head), []byte("<")):
		got, err = DecodeJUnit(br)
		if err != nil {
			return
		}
	case ext == ".xml":
		return
	case bytes.Contains(head, []byte(`"mitoshi.cypress/`)):
		got, err = DecodeCypress(br)
	case vtcHead.Match(head):
		got, err = DecodeVTC(br, dir)
	case playwrightHead.Match(head):
		got, err = DecodePlaywrightJSON(br)
	case bytes.HasPrefix(head, []byte(`{"method":"onBlobReportMetadata"`)):
		got, err = DecodeBlob(br)
	default:
		return
	}
	if errors.Is(err, ErrNotAReport) {
		return
	}
	if err != nil {
		c.out.note(Reason(err))
		return
	}
	c.add(got)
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

// Encode serialises an artifact with the media locations its public types leave out.
func (a *Artifact) Encode() ([]byte, error) {
	a.Locs = nil
	for _, r := range a.Reports {
		eachMedia(r, func(m *model.E2EMedia) { a.Locs = append(a.Locs, m.Loc) })
	}
	raw, err := json.Marshal(a)
	a.Locs = nil
	return raw, err
}

// DecodeArtifact reverses Encode.
func DecodeArtifact(raw []byte) (*Artifact, error) {
	var a Artifact
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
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
		return nil, errors.New("e2ereport: media locations do not match")
	}
	a.Locs = nil
	return &a, nil
}
