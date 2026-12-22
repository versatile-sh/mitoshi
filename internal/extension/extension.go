// Package extension finds the extensions in a folder, checks each one, and keeps the ones that work in force while the server runs.
// An extension is a folder with an extension.yaml. It adds detectors, test readers, sinks, panels, prices and links, as data or as programs of its own.
package extension

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// The kinds of what an extension adds.
const (
	KindDetector = "detector"
	KindReader   = "test-reader"
	KindSink     = "sink"
	KindPanel    = "panel"
	KindPrices   = "prices"
	KindLink     = "link"
)

// Kinds lists every kind, in the order the interface shows them.
var Kinds = []string{KindDetector, KindReader, KindSink, KindPanel, KindPrices, KindLink}

// The states of an extension: refused is what the policy of the operator does not allow, and off what a person switched off.
const (
	StateOK      = "ok"
	StateBroken  = "broken"
	StateRefused = "refused"
	StateOff     = "off"
)

// EnvPrefix starts the name of every variable that an extension may read.
const EnvPrefix = "MITOSHI_EXT_"

var errGone = errors.New("this version of the extension was replaced")

// Policy says where the extensions are and what the operator lets them do. Off names the ones that a person switched off.
type Policy struct {
	Dir        string
	Secrets    string
	Programs   bool
	Pins       map[string]string
	PinnedOnly bool
	Off        []string
}

func (p Policy) refuses(name string, v *version) string {
	pin := p.Pins[name]
	switch {
	case v.programs && !p.Programs:
		return "it brings programs, and this server does not run the programs of extensions; set extensions.programs to allow them"
	case pin != "" && pin != v.digest:
		return "its digest is not the one that extensions.pins holds"
	case pin == "" && p.PinnedOnly:
		return "extensions.pins does not hold its digest, and this server runs only what is pinned"
	}
	return ""
}

// Problem is one thing that is wrong with an extension; File is empty and Line zero when it is not at one place.
type Problem struct {
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

// Error returns the problem after its place.
func (p Problem) Error() string {
	at := p.File
	if at != "" && p.Line > 0 {
		at += ":" + itoa(p.Line)
	}
	if at == "" {
		return p.Message
	}
	return at + ": " + p.Message
}

// Part is one thing that an extension adds.
type Part struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Title   string `json:"title,omitempty"`
	Program bool   `json:"program,omitempty"`
}

// Running names the version that works while the one on the disk does not.
type Running struct {
	Version string `json:"version"`
	Digest  string `json:"digest"`
}

// Status is one extension of the folder: what it is, whether it works, and what it did since the server started.
type Status struct {
	Name        string    `json:"name"`
	Version     string    `json:"version,omitempty"`
	Description string    `json:"description,omitempty"`
	State       string    `json:"state"`
	Digest      string    `json:"digest,omitempty"`
	LoadedAt    time.Time `json:"loaded_at,omitzero"`
	Adds        []Part    `json:"adds"`
	Programs    bool      `json:"programs"`
	Problems    []Problem `json:"problems"`
	Running     *Running  `json:"running,omitempty"`
	Did         Did       `json:"did"`
}

// The things that happen to an extension.
const (
	EventLoaded  = "loaded"
	EventChanged = "changed"
	EventRemoved = "removed"
	EventBroken  = "broken"
	EventRefused = "refused"
	EventOff     = "off"
)

// Event is one change of an extension, for the log and the audit; Was is the digest that was in force before.
type Event struct {
	What    string
	Name    string
	Version string
	Digest  string
	Was     string
	Problem string
}

// Panel is a panel of an extension: the name of the extension, and what its manifest says.
type Panel struct {
	Extension string
	config.ManifestPanel
}

// Name returns the name of the panel, which no panel of another extension has.
func (p Panel) Name() string { return p.Extension + ":" + p.ID }

// Link is a link of an extension, with places such as {run_id} in its address.
type Link struct {
	ID        string   `json:"id"`
	Extension string   `json:"extension"`
	Title     string   `json:"title"`
	On        []string `json:"on"`
	URL       string   `json:"url"`
}

// Set is what the extensions in force add. It never changes: a look at the folder that finds something else makes another one.
type Set struct {
	Extra     config.Extra
	Detectors []Detector
	Panels    []Panel
	Links     []Link

	readers []*reader
	digest  string
	id      string
}

// Detector is a detector of an extension under the ID its findings carry: a rule as data, or the name of a program.
type Detector struct {
	Extension string
	ID        string
	Rule      *detect.RuleSpec
	Program   string
}

// Panel returns the panel that is called id, as in "my-extension:failures", when it stands on the page called on.
func (s *Set) Panel(id, on string) (Panel, bool) {
	i := slices.IndexFunc(s.Panels, func(p Panel) bool { return p.Name() == id && slices.Contains(p.On, on) })
	if i < 0 {
		return Panel{}, false
	}
	return s.Panels[i], true
}

// Digest tells one set of test readers from the next; it is empty when there is none.
func (s *Set) Digest() string { return s.digest }

// Wants reports whether a reader takes the file called name of the artifact called artifact.
func (s *Set) Wants(artifact, name string) bool { return s.reader(artifact, name) != nil }

func (s *Set) reader(artifact, name string) *reader {
	i := slices.IndexFunc(s.readers, func(r *reader) bool {
		return (len(r.artifacts) == 0 || matches(r.artifacts, artifact)) && matches(r.files, name)
	})
	if i < 0 {
		return nil
	}
	return s.readers[i]
}

// Read returns the test results that the reader of the file finds in it.
func (s *Set) Read(ctx context.Context, f model.ReportFile) ([]model.TestCase, error) {
	r := s.reader(f.Artifact, f.Name)
	if r == nil {
		return nil, nil
	}
	return r.read(ctx, f)
}

func digestText(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:])
}
