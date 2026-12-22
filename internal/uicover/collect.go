package uicover

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/a11y"
	"github.com/versatile-sh/mitoshi/internal/bounded"
	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const (
	sniffBytes   = 4 << 10
	maxFiles     = 5000
	maxFileBytes = 512 << 20
	maxResult    = 32 << 20
	maxEvent     = 16 << 20
	maxNamed     = 50000
	maxDepth     = 40
	maxChecks    = 20000
	maxNodes     = 100000
)

var _ e2ereport.Guest = (*Collector)(nil)

// Artifact is what one uploaded artifact held about the interface.
type Artifact struct {
	Name     string               `json:"-"`
	Coverage *model.UICoverage    `json:"coverage,omitempty"`
	Checks   []a11y.Check         `json:"checks,omitempty"`
	Notes    []model.CoverageNote `json:"notes,omitempty"`
}

// Collector finds interface files and accessibility results in what another reader opens.
type Collector struct {
	b      *Builder
	checks []a11y.Check
	values int64
	files  int
	nodes  int
}

// NewCollector returns an empty Collector.
func NewCollector() *Collector { return &Collector{b: NewBuilder()} }

// Artifact returns what was found.
func (c *Collector) Artifact(name string) *Artifact {
	return &Artifact{Name: name, Coverage: c.b.Part(), Checks: c.checks, Notes: c.b.Notes}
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

// Archive reads the files of a zip that may be ours, and the JSON that the tests of a Playwright blob report attached.
func (c *Collector) Archive(x *zipfetch.Index, left *int64) {
	if _, ok := x.Lookup(e2ereport.BlobEntry); ok {
		c.blob(x, left)
		return
	}
	for _, e := range x.Entries {
		switch strings.ToLower(path.Ext(e.Name)) {
		case ".json", ".jsonl", ".ndjson":
			if c.files++; c.files > maxFiles {
				c.b.note(model.SkipTruncated, 1)
				continue
			}
			c.entry(x, e.Name, left, nil)
		}
	}
}

func (c *Collector) entry(x *zipfetch.Index, name string, left *int64, test *model.UITest) {
	rc, err := x.Open(name, maxFileBytes)
	if err != nil {
		c.b.note(model.SkipFailed, 1)
		return
	}
	defer func() { _ = rc.Close() }()
	c.open(rc, left, test)
}

// File reads one file that was uploaded as it is.
func (c *Collector) File(r io.Reader, _ string, left *int64) { c.open(r, left, nil) }

func (c *Collector) open(r io.Reader, left *int64, test *model.UITest) {
	br := bufio.NewReaderSize(counted{r, left}, sniffBytes)
	head, err := br.Peek(sniffBytes)
	if err != nil && !errors.Is(err, io.EOF) {
		c.b.note(e2ereport.Reason(err), 1)
		return
	}
	switch {
	case bytes.Contains(head, []byte(`"mitoshi.interface/`)):
		err = c.b.Read(br)
	case a11y.Sniff(head):
		c.result(io.LimitReader(br, maxResult), test)
		return
	default:
		return
	}
	if err != nil {
		c.b.note(e2ereport.Reason(err), 1)
	}
}

func (c *Collector) result(r io.Reader, test *model.UITest) {
	checks, cut, err := a11y.Decode(r, &c.values)
	switch {
	case errors.Is(err, a11y.ErrNotAResult):
		return
	case err != nil:
		c.b.note(e2ereport.Reason(err), 1)
		return
	case cut:
		c.b.note(model.SkipTruncated, 1)
	}
	for _, check := range checks {
		for _, f := range check.Found {
			c.nodes += len(f.Nodes)
		}
		if len(c.checks) >= maxChecks || c.nodes > maxNodes {
			c.b.note(model.SkipTruncated, 1)
			continue
		}
		check.Host, check.View, check.Test = hostOf(check.URL), Address(check.URL), test
		c.checks = append(c.checks, check)
	}
}

type blobAttachment struct {
	Name        string `json:"name"`
	ContentType string `json:"contentType"`
	Path        string `json:"path"`
	Body        []byte `json:"base64"`
}

func (a blobAttachment) isJSON() bool {
	return strings.Contains(a.ContentType, "json") || strings.EqualFold(path.Ext(a.Path), ".json") || strings.EqualFold(path.Ext(a.Name), ".json")
}

type blobEntry struct {
	TestID   string `json:"testId"`
	Title    string `json:"title"`
	Location struct {
		File string `json:"file"`
	} `json:"location"`
	Entries []blobEntry `json:"entries"`
}

type blobEvent struct {
	Params struct {
		Config struct {
			RootDir string `json:"rootDir"`
		} `json:"config"`
		Project struct {
			Name   string      `json:"name"`
			Suites []blobEntry `json:"suites"`
		} `json:"project"`
		TestID string `json:"testId"`
		Test   struct {
			TestID string `json:"testId"`
		} `json:"test"`
		Result struct {
			Attachments []blobAttachment `json:"attachments"`
		} `json:"result"`
		Attachments []blobAttachment `json:"attachments"`
	} `json:"params"`
}

type blobTests struct {
	root  string
	named map[string]model.UITest
}

func (t *blobTests) walk(project, file string, titles []string, list []blobEntry) {
	for _, e := range list {
		if len(titles) >= maxDepth || len(t.named) >= maxNamed {
			return
		}
		path := append(slices.Clone(titles), e.Title)
		if e.TestID != "" {
			t.named[e.TestID] = e2ereport.NamedIn(t.root, project, file, path)
			continue
		}
		t.walk(project, file, path, e.Entries)
	}
}

var blobMethods = []string{"onConfigure", "onProject", "onAttach", "onTestEnd"}

func methodOf(raw []byte) string {
	for _, m := range blobMethods {
		if bytes.HasPrefix(raw, []byte(`{"method":"`+m+`"`)) {
			return m
		}
	}
	return ""
}

func (c *Collector) blob(x *zipfetch.Index, left *int64) {
	rc, err := x.Open(e2ereport.BlobEntry, maxFileBytes)
	if err != nil {
		c.b.note(e2ereport.Reason(err), 1)
		return
	}
	defer func() { _ = rc.Close() }()
	tests, in := blobTests{named: map[string]model.UITest{}}, newLineReader(counted{rc, left}, maxEvent)
	for err == nil {
		var raw []byte
		var long bool
		raw, long, err = in.next()
		if long {
			c.b.note(model.SkipTooLarge, 1)
		}
		method := methodOf(raw)
		if method == "" || ((method == "onAttach" || method == "onTestEnd") && !bytes.Contains(raw, []byte("json"))) {
			continue
		}
		var e blobEvent
		if json.Unmarshal(raw, &e, jsontext.AllowInvalidUTF8(true), jsontext.AllowDuplicateNames(true)) != nil {
			continue
		}
		c.event(x, method, &e, &tests, left)
	}
	if !errors.Is(err, io.EOF) {
		c.b.note(e2ereport.Reason(err), 1)
	}
}

func (c *Collector) event(x *zipfetch.Index, method string, e *blobEvent, tests *blobTests, left *int64) {
	p := &e.Params
	switch method {
	case "onConfigure":
		tests.root = p.Config.RootDir
	case "onProject":
		for _, file := range p.Project.Suites {
			name := file.Location.File
			if name == "" {
				name = file.Title
			}
			tests.walk(p.Project.Name, name, nil, file.Entries)
		}
	default:
		id, list := p.TestID, p.Attachments
		if method == "onTestEnd" {
			id, list = p.Test.TestID, p.Result.Attachments
		}
		var test *model.UITest
		if t, ok := tests.named[id]; ok {
			test = &t
		}
		for _, a := range list {
			if a.isJSON() {
				c.attachment(x, a, test, left)
			}
		}
	}
}

func (c *Collector) attachment(x *zipfetch.Index, a blobAttachment, test *model.UITest, left *int64) {
	if c.files++; c.files > maxFiles {
		c.b.note(model.SkipTruncated, 1)
		return
	}
	switch {
	case len(a.Body) > 0:
		c.open(bytes.NewReader(a.Body), left, test)
	case zipfetch.SafeName(a.Path):
		if _, ok := x.Lookup(a.Path); ok {
			c.entry(x, a.Path, left, test)
		}
	}
}
